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
var apiResourceIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

type client struct {
	baseURL   string
	accountID string
	apiKey    string
	http      *http.Client
}

type phoneNumber struct {
	phoneNumberOptions
	Number          string   `json:"number"`
	FriendlyName    string   `json:"friendlyName,omitempty"`
	NumberType      string   `json:"numberType,omitempty"`
	RoutingType     string   `json:"routingType,omitempty"`
	AgentID         string   `json:"agentId,omitempty"`
	CallFlowID      string   `json:"callFlowId,omitempty"`
	ForwardTo       string   `json:"forwardTo,omitempty"`
	ForwardTargets  []string `json:"forwardTargets,omitempty"`
	SIPEndpointID   string   `json:"sipEndpointId,omitempty"`
	SIPCredentialID string   `json:"sipCredentialId,omitempty"`
	WebhookURL      string   `json:"webhookUrl,omitempty"`
}

type apiError struct {
	status int
	code   string
	issues []string
}

func (e *apiError) Error() string {
	switch strings.ToLower(e.code) {
	case "no_active_subscription", "no_subscription":
		return "한국AI통신 계정에 활성 구독이 없습니다.\n" +
			"아래 주소에서 체험을 시작하거나 요금제를 구독해 주세요.\n\n" +
			"https://platform.koreaaitel.com/settings/billing\n\n" +
			"활성화 후 terraform apply를 다시 실행하세요."
	case "api_key_scope_denied":
		return "이 API 키에는 요청한 작업의 권한이 없습니다. 콘솔에서 API 키 권한을 확인하세요."
	case "agent_in_use":
		return "이 에이전트에 연결된 번호가 있습니다. 해당 번호의 착신 대상을 먼저 변경하세요."
	case "api_key_agent_transfer_restricted":
		return "발신번호 범위를 지정한 API 키로는 상담원 전환 설정을 변경할 수 없습니다. 발신번호 범위를 지정하지 않은 API 키를 사용하세요."
	case "call_flow_in_use":
		return "이 콜 플로우를 사용하는 번호 또는 진행 중인 배치가 있습니다. 착신 대상을 변경하거나 배치가 완료된 뒤 삭제하세요."
	case "call_flow_invalid_graph":
		return strings.Join(append([]string{"콜 플로우 구성이 올바르지 않습니다."}, e.issues...), "\n")
	case "call_flow_graph_too_large":
		return "콜 플로우 그래프는 256KB 이하여야 합니다."
	case "api_key_recording_settings_restricted":
		return "발신번호 범위를 지정한 API 키로는 번호의 녹음 설정을 변경할 수 없습니다. 발신번호 범위를 지정하지 않은 API 키를 사용하세요."
	case "access_denied":
		return "이 계정의 전화번호 기능에 접근할 수 없습니다. 콘솔에서 계정 ID와 API 키가 같은 계정의 값인지, 키에 요청한 작업의 권한이 있는지 확인하세요."
	case "identity_verification_required":
		return "계정의 본인확인이 필요합니다. 한국AI통신 콘솔에서 본인확인을 완료하세요."
	case "business_verification_required":
		return "계정의 사업자 인증이 필요합니다. 한국AI통신 콘솔에서 사업자 인증을 완료하세요."
	case "representative_number_plan_required":
		return "이 계정에서 현재 대표번호를 발급할 수 없습니다. 콘솔에서 이용 중인 요금제와 예약된 변경 사항을 확인하세요."
	case "representative_number_pool_empty":
		return "발급 가능한 대표번호가 없습니다. 잠시 후 다시 실행하세요."
	case "plan_not_supported":
		return "현재 요금제로는 요청한 번호를 발급할 수 없습니다. 콘솔에서 요금제를 확인하세요."
	case "pool_empty":
		return "발급 가능한 번호가 없습니다. 잠시 후 다시 실행하세요."
	case "quota_exceeded", "limit_reached":
		return "계정의 번호 발급 한도에 도달했습니다. 한국AI통신 콘솔에서 제공 회선 수와 보유 번호를 확인하세요."
	}
	if e.code != "" {
		return fmt.Sprintf("한국AI통신 API가 HTTP %d (%s)를 반환했습니다.", e.status, e.code)
	}
	if e.status == http.StatusForbidden {
		return "한국AI통신 API가 요청을 거절했습니다(HTTP 403). 콘솔에서 계정 상태와 API 키 권한을 확인하세요."
	}
	return fmt.Sprintf("한국AI통신 API가 HTTP %d를 반환했습니다.", e.status)
}

func legacyAPIErrorCode(status int, rawMessage json.RawMessage) string {
	var message string
	if err := json.Unmarshal(rawMessage, &message); err != nil {
		return ""
	}
	message = strings.TrimSuffix(strings.TrimSpace(message), ".")
	switch {
	case status == http.StatusNotFound && message == "번호를 찾을 수 없습니다":
		return "number_not_found"
	case status == http.StatusForbidden && message == "활성 구독이 없습니다":
		return "no_active_subscription"
	case status == http.StatusForbidden && message == "접근 권한 없음":
		return "access_denied"
	case status == http.StatusForbidden && strings.HasPrefix(message, "본인확인을 마친 계정만 이용할 수 있습니다"):
		return "identity_verification_required"
	case status == http.StatusPaymentRequired && strings.HasPrefix(message, "대표번호 부가서비스가 활성화되어 있지 않습니다"):
		return "representative_number_plan_required"
	case status == http.StatusConflict && message == "대표번호 풀이 비어있습니다":
		return "representative_number_pool_empty"
	case status == http.StatusConflict && strings.Contains(message, "법인 인증 정보가 없습니다"):
		return "business_verification_required"
	case status == http.StatusUnprocessableEntity && strings.HasPrefix(message, "Phone number quota exceeded ("):
		return "quota_exceeded"
	}
	return ""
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

func (c *client) allocateAutomaticNumber(ctx context.Context, numberType phoneNumberType) (phoneNumber, error) {
	kind := phoneNumberKinds[numberType]
	var body io.Reader
	if numberType == safetyNumber {
		body = strings.NewReader("{}")
	}
	var number phoneNumber
	err := c.apiRequest(ctx, http.MethodPost, kind.issuePath, body, &number)
	if err == nil {
		// 050·080 전용 발급 응답은 numberType을 돌려주지 않는다.
		typeMatches := strings.EqualFold(number.NumberType, kind.apiType) ||
			(numberType != representativeNumber && number.NumberType == "")
		if typeMatches && numberType.matches(number.Number) {
			return number, nil
		}
		err = fmt.Errorf("API 응답에서 발급된 %s를 확인할 수 없습니다.", kind.label)
	}
	if isDefinitiveCreateRejection(err) || hasAPICode(err, http.StatusServiceUnavailable, "pool_empty") {
		return phoneNumber{}, err
	}
	// 서버가 고르는 번호는 같은 번호를 지정해 재요청할 수 없다.
	return phoneNumber{}, &unconfirmedIssue{pendingIssue: pendingIssue{VerifyOnly: true}, cause: err}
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
	if isDefinitiveCreateRejection(err) {
		return phoneNumber{}, err
	}
	return phoneNumber{}, &unconfirmedIssue{pendingIssue: pendingIssue{Number: desired}, cause: err}
}

func isDefinitiveCreateRejection(err error) bool {
	var failure *apiError
	return errors.As(err, &failure) && failure.status >= http.StatusBadRequest &&
		failure.status < http.StatusInternalServerError && failure.status != http.StatusRequestTimeout
}

func (c *client) retryNumber(ctx context.Context, pending pendingIssue) (phoneNumber, error) {
	if pending.VerifyOnly {
		return phoneNumber{}, errors.New("발급 응답이 요청과 일치하지 않았습니다. 콘솔에서 확인한 번호를 가져오세요.")
	}
	_, err := c.getNumber(ctx, pending.Number)
	if err == nil {
		return phoneNumber{}, fmt.Errorf("%s 번호가 이미 이 계정에 있습니다. 콘솔에서 이번 요청으로 발급된 번호인지 확인한 뒤 가져오세요.", pending.Number)
	}
	if !hasAPICode(err, http.StatusNotFound, "number_not_found") {
		return phoneNumber{}, err
	}
	// 발급 시도 후 결과가 불명확하면 후보를 바꾸지 않는다.
	return c.issueNumber(ctx, pending.Number)
}

func (c *client) getNumber(ctx context.Context, number string) (phoneNumber, error) {
	var record phoneNumber
	err := c.apiRequest(ctx, http.MethodGet, "/numbers/"+url.PathEscape(number), nil, &record)
	if err != nil {
		return phoneNumber{}, err
	}
	if record.Number != number {
		return phoneNumber{}, errors.New("API 응답의 번호가 조회한 번호와 다릅니다.")
	}
	return record, nil
}

func (c *client) updateFriendlyName(ctx context.Context, number, friendlyName string) error {
	payload, err := json.Marshal(struct {
		FriendlyName string `json:"friendlyName"`
	}{FriendlyName: friendlyName})
	if err != nil {
		return errors.New("번호 별칭 수정 요청을 만들 수 없습니다.")
	}
	var updated phoneNumber
	if err := c.apiRequest(ctx, http.MethodPut, "/numbers/"+url.PathEscape(number), bytes.NewReader(payload), &updated); err != nil {
		return err
	}
	if updated.Number != number || updated.FriendlyName != friendlyName {
		return errors.New("API 응답에서 요청한 번호와 별칭을 확인할 수 없습니다.")
	}
	return nil
}

func (c *client) releaseNumber(ctx context.Context, number string) error {
	err := c.apiRequest(ctx, http.MethodDelete, "/numbers/"+url.PathEscape(number), nil, nil)
	if hasAPICode(err, http.StatusNotFound, "number_not_found") {
		return nil
	}
	return err
}

func (c *client) apiRequest(ctx context.Context, method, path string, body io.Reader, result any) error {
	expectedStatus := http.StatusOK
	switch method {
	case http.MethodPost:
		expectedStatus = http.StatusCreated
	case http.MethodDelete:
		expectedStatus = http.StatusNoContent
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
			Code    string          `json:"code"`
			Message json.RawMessage `json:"error"`
			Issues  []struct {
				Path    string `json:"path"`
				Message string `json:"message"`
			} `json:"issues"`
		}
		if err := decoder.Decode(&failure); err != nil {
			return &apiError{status: resp.StatusCode}
		}
		code := failure.Code
		if !errorCodePattern.MatchString(code) || strings.Contains(code, c.apiKey) {
			code = ""
		}
		// 인증과 발급 과정의 기존 응답은 코드 없이 error 문자열만 보내기도 한다.
		if code == "" {
			code = legacyAPIErrorCode(resp.StatusCode, failure.Message)
		}
		apiFailure := &apiError{status: resp.StatusCode, code: code}
		if code == "call_flow_invalid_graph" {
			for _, issue := range failure.Issues[:min(len(failure.Issues), 5)] {
				if issue.Path != "" && issue.Message != "" {
					line := strings.Join(strings.Fields(issue.Path+" — "+issue.Message), " ")
					apiFailure.issues = append(apiFailure.issues, strings.ReplaceAll(line, c.apiKey, "[가림]"))
				}
			}
		}
		return apiFailure
	}
	if expectedStatus == http.StatusNoContent {
		return nil
	}
	if err := decoder.Decode(result); err != nil {
		return errors.New("한국AI통신 API 응답을 읽을 수 없습니다.")
	}
	return nil
}
