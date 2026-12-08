package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var errorCodePattern = regexp.MustCompile(`^[A-Za-z0-9_]{1,80}$`)

type client struct {
	baseURL   string
	accountID string
	apiKey    string
	http      *http.Client
}

type phoneNumber struct {
	Number string `json:"number"`
}

type apiError struct {
	status int
	code   string
}

func (e *apiError) Error() string {
	if e.code != "" {
		return fmt.Sprintf("한국AI통신 API가 HTTP %d (%s)를 반환했습니다.", e.status, e.code)
	}
	return fmt.Sprintf("한국AI통신 API가 HTTP %d를 반환했습니다.", e.status)
}

func hasAPICode(err error, status int, code string) bool {
	var failure *apiError
	return errors.As(err, &failure) && failure.status == status && failure.code == code
}

type pendingIssue struct {
	Number     string `json:"number"`
	VerifyOnly bool   `json:"verify_only,omitempty"`
}

type unconfirmedIssue struct {
	pendingIssue
	cause error
}

func (e *unconfirmedIssue) Error() string { return e.cause.Error() }

func (c *client) allocateNumber(ctx context.Context) (phoneNumber, error) {
	const candidateSearches = 3
	rejected := make(map[string]bool)
	for range candidateSearches {
		var candidates struct {
			Data []phoneNumber `json:"data"`
		}
		if err := c.apiRequest(ctx, http.MethodGet, "/numbers/available?limit=20", nil, &candidates); err != nil {
			return phoneNumber{}, err
		}
		if len(candidates.Data) == 0 {
			break
		}
		for _, candidate := range candidates.Data {
			if !numberPattern.MatchString(candidate.Number) || rejected[candidate.Number] {
				continue
			}
			number, err := c.issueNumber(ctx, candidate.Number)
			if !hasAPICode(err, http.StatusConflict, "NUMBER_UNAVAILABLE") {
				return number, err
			}
			rejected[candidate.Number] = true
		}
	}
	return phoneNumber{}, errors.New("발급 가능한 070 번호가 없습니다. 잠시 후 다시 실행하세요.")
}

func (c *client) issueNumber(ctx context.Context, desired string) (phoneNumber, error) {
	payload, err := json.Marshal(phoneNumber{Number: desired})
	if err != nil {
		return phoneNumber{}, errors.New("번호 발급 요청을 만들 수 없습니다.")
	}
	var number phoneNumber
	err = c.apiRequest(ctx, http.MethodPost, "/numbers", bytes.NewReader(payload), &number)
	if err == nil {
		if number.Number == desired {
			return number, nil
		}
		return phoneNumber{}, &unconfirmedIssue{
			pendingIssue: pendingIssue{Number: desired, VerifyOnly: true},
			cause:        errors.New("API가 발급을 요청한 번호와 다른 결과를 보냈습니다. 콘솔에서 번호 발급 내역을 확인하세요."),
		}
	}
	var failure *apiError
	if errors.As(err, &failure) && failure.status >= http.StatusBadRequest &&
		failure.status < http.StatusInternalServerError && failure.status != http.StatusRequestTimeout {
		return phoneNumber{}, err
	}
	return phoneNumber{}, &unconfirmedIssue{pendingIssue: pendingIssue{Number: desired}, cause: err}
}

func (c *client) retryNumber(ctx context.Context, pending pendingIssue) (phoneNumber, error) {
	if pending.VerifyOnly {
		return phoneNumber{}, errors.New("발급 응답이 요청과 일치하지 않았습니다. 콘솔에서 확인한 번호를 가져오세요.")
	}
	err := c.checkNumber(ctx, pending.Number)
	if err == nil {
		return phoneNumber{}, fmt.Errorf("%s 번호가 이미 이 계정에 있습니다. 콘솔에서 이번 요청으로 발급된 번호인지 확인한 뒤 가져오세요.", pending.Number)
	}
	if !hasAPICode(err, http.StatusNotFound, "number_not_found") {
		return phoneNumber{}, err
	}
	// 발급 시도 후 결과가 불명확하면 후보를 바꾸지 않는다.
	return c.issueNumber(ctx, pending.Number)
}

func (c *client) checkNumber(ctx context.Context, number string) error {
	var record phoneNumber
	err := c.apiRequest(ctx, http.MethodGet, "/numbers/"+url.PathEscape(number), nil, &record)
	if err != nil {
		return err
	}
	if record.Number != number {
		return errors.New("API 응답의 번호가 조회한 번호와 다릅니다.")
	}
	return nil
}

func (c *client) apiRequest(ctx context.Context, method, path string, body io.Reader, result any) error {
	expectedStatus := http.StatusOK
	if method == http.MethodPost {
		expectedStatus = http.StatusCreated
	}
	endpoint := c.baseURL + "/v1/accounts/" + url.PathEscape(c.accountID) + path
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return errors.New("한국AI통신 API 요청을 만들 수 없습니다.")
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return errors.New("한국AI통신 API에 연결할 수 없습니다.")
	}
	defer resp.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode != expectedStatus {
		var failure struct {
			Code string `json:"code"`
		}
		if err := decoder.Decode(&failure); err != nil || !errorCodePattern.MatchString(failure.Code) || strings.Contains(failure.Code, c.apiKey) {
			failure.Code = ""
		}
		return &apiError{status: resp.StatusCode, code: failure.Code}
	}
	if err := decoder.Decode(result); err != nil {
		return errors.New("한국AI통신 API 응답을 읽을 수 없습니다.")
	}
	return nil
}
