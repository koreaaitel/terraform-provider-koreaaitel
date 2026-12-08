package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

const (
	numberA = "07099990001"
	numberB = "07099990002"
	numberC = "07099990003"

	numbersPath           = "/v1/accounts/" + testAccountID + "/numbers"
	representativePath    = "/v1/accounts/" + testAccountID + "/representative-numbers"
	representativeRequest = "representative"
)

type numberAPIRequest struct {
	method string
	target string // "available" 또는 번호
}

type numberAPIResponse struct {
	status int
	body   string
	// 발급은 처리됐지만 호출자가 받은 응답이 지연되거나 잘못된 경우를 재현한다.
	issuedNumber string
}

type numberAPIFixture struct {
	mu              sync.Mutex
	pool            []string
	numbers         map[string]string
	requests        map[numberAPIRequest]int
	responses       map[numberAPIRequest][]numberAPIResponse
	candidates      []string
	representatives []string
}

func newNumberScenario(t *testing.T, pool ...string) (*numberAPIFixture, *terraformWorkspace) {
	t.Helper()
	fixture := &numberAPIFixture{
		pool:      pool,
		numbers:   make(map[string]string),
		requests:  make(map[numberAPIRequest]int),
		responses: make(map[numberAPIRequest][]numberAPIResponse),
	}
	server := httptest.NewServer(http.HandlerFunc(fixture.serveHTTP))
	t.Cleanup(server.Close)
	return fixture, newTerraformHarness(t, server.URL).workspace(t)
}

func (f *numberAPIFixture) respond(method, target string, responses ...numberAPIResponse) {
	f.mu.Lock()
	defer f.mu.Unlock()
	request := numberAPIRequest{method, target}
	f.responses[request] = append(f.responses[request], responses...)
}

func (f *numberAPIFixture) setCandidates(numbers ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.candidates = numbers
}

func (f *numberAPIFixture) setRepresentativePool(numbers ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.representatives = numbers
}

func (f *numberAPIFixture) setNumber(number, name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.numbers[number] = name
}

func (f *numberAPIFixture) removeNumber(number string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.numbers, number)
}

func (f *numberAPIFixture) requireNumber(t *testing.T, number, alias string) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if actual, ok := f.numbers[number]; !ok || actual != alias {
		t.Fatalf("API number %s alias = %q (exists: %t), want %q", number, actual, ok, alias)
	}
}

func (f *numberAPIFixture) requireReleased(t *testing.T, number string) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.numbers[number]; ok {
		t.Fatalf("API number %s is still assigned", number)
	}
}

func (f *numberAPIFixture) requireRequests(t *testing.T, method, target string, want int) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if count := f.requests[numberAPIRequest{method, target}]; count != want {
		t.Fatalf("API calls for %s %s = %d, want %d", method, target, count, want)
	}
}

func (f *numberAPIFixture) serveHTTP(w http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if req.Header.Get("Authorization") != "Bearer "+testAPIKey {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	target := strings.TrimPrefix(req.URL.Path, numbersPath+"/")
	if req.Method == http.MethodPost && req.URL.Path == representativePath {
		if req.ContentLength != 0 || req.Header.Get("Idempotency-Key") != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		target = representativeRequest
	} else if req.Method == http.MethodPost && req.URL.Path == numbersPath {
		var body struct {
			Number string `json:"number"`
		}
		decoder := json.NewDecoder(req.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil || body.Number == "" || req.Header.Get("Idempotency-Key") != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		target = body.Number
	} else if target == req.URL.Path {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	request := numberAPIRequest{req.Method, target}
	f.requests[request]++
	if queue := f.responses[request]; len(queue) > 0 {
		response := queue[0]
		f.responses[request] = queue[1:]
		if response.issuedNumber != "" {
			f.numbers[response.issuedNumber] = ""
		}
		w.WriteHeader(response.status)
		fmt.Fprint(w, response.body)
		return
	}

	if request == (numberAPIRequest{http.MethodGet, "available"}) {
		data := make([]map[string]string, 0, len(f.pool))
		for _, number := range f.pool {
			if _, issued := f.numbers[number]; !issued {
				data = append(data, map[string]string{"number": number})
			}
		}
		if f.candidates != nil {
			data = data[:0]
			for _, number := range f.candidates {
				data = append(data, map[string]string{"number": number})
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
		return
	}

	if request == (numberAPIRequest{http.MethodPost, representativeRequest}) {
		for _, number := range f.representatives {
			if _, issued := f.numbers[number]; !issued {
				target = number
				break
			}
		}
		if target == representativeRequest {
			w.WriteHeader(http.StatusConflict)
			fmt.Fprint(w, `{"error":"대표번호 풀이 비어있습니다"}`)
			return
		}
	}

	alias, issued := f.numbers[target]
	if req.Method == http.MethodPost {
		if issued {
			w.WriteHeader(http.StatusConflict)
			fmt.Fprint(w, `{"code":"NUMBER_UNAVAILABLE"}`)
			return
		}
		f.numbers[target] = ""
		w.WriteHeader(http.StatusCreated)
	} else if !issued {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"error":"번호를 찾을 수 없습니다","code":"number_not_found"}`)
		return
	} else {
		switch req.Method {
		case http.MethodGet:
		case http.MethodPut:
			var body struct {
				FriendlyName *string `json:"friendlyName"`
			}
			decoder := json.NewDecoder(req.Body)
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&body); err != nil || body.FriendlyName == nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			alias = *body.FriendlyName
			f.numbers[target] = alias
		case http.MethodDelete:
			delete(f.numbers, target)
			w.WriteHeader(http.StatusNoContent)
			return
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
	}
	var name *string
	if alias != "" {
		name = &alias
	}
	numberType := "did"
	if slices.Contains(f.representatives, target) {
		numberType = "representative"
	}
	json.NewEncoder(w).Encode(map[string]any{"number": target, "friendlyName": name, "numberType": numberType})
}
