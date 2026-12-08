package main

import (
	"encoding/json"
	"fmt"
	"io"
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
	representativeRequest = "representative"
	safetyRequest         = "safety050"
	tollFreeRequest       = "tollfree080"
)

var automaticNumberPaths = map[string]string{
	"/v1/accounts/" + testAccountID + "/representative-numbers": representativeRequest,
	"/v1/accounts/" + testAccountID + "/safety-numbers":         safetyRequest,
	"/v1/accounts/" + testAccountID + "/toll-free-numbers":      tollFreeRequest,
}

type numberAPIRequest struct {
	method string
	target string // 후보 목록, 자동 발급 번호 유형, 또는 번호
}

type numberAPIResponse struct {
	status int
	body   string
	// 발급은 처리됐지만 호출자가 받은 응답이 지연되거나 잘못된 경우를 재현한다.
	issuedNumber string
}

type testNumberOptions struct {
	RecordingEnabled         bool `json:"recordingEnabled"`
	RejectCallerIDRestricted bool `json:"rejectCallerIdRestricted"`
}

type numberAPIFixture struct {
	mu             sync.Mutex
	pool           []string
	numbers        map[string]string
	requests       map[numberAPIRequest]int
	responses      map[numberAPIRequest][]numberAPIResponse
	candidates     []string
	automaticPools map[string][]string
	routing        map[string]map[string]string
	options        map[string]testNumberOptions
}

func newNumberScenario(t *testing.T, pool ...string) (*numberAPIFixture, *terraformWorkspace) {
	t.Helper()
	fixture := newNumberAPIFixture(pool...)
	server := httptest.NewServer(http.HandlerFunc(fixture.serveHTTP))
	t.Cleanup(server.Close)
	return fixture, newTerraformHarness(t, server.URL).workspace(t)
}

func newNumberAPIFixture(pool ...string) *numberAPIFixture {
	return &numberAPIFixture{
		pool:           pool,
		numbers:        make(map[string]string),
		requests:       make(map[numberAPIRequest]int),
		responses:      make(map[numberAPIRequest][]numberAPIResponse),
		automaticPools: make(map[string][]string),
		routing:        make(map[string]map[string]string),
		options:        make(map[string]testNumberOptions),
	}
}

func (f *numberAPIFixture) setOptions(number string, options testNumberOptions) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.options[number] = options
}

func (f *numberAPIFixture) requireOptions(t *testing.T, number string, want testNumberOptions) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if got := f.numberOptions(number); got != want {
		t.Fatalf("API options for %s = %+v, want %+v", number, got, want)
	}
}

func (f *numberAPIFixture) numberOptions(number string) testNumberOptions {
	if options, ok := f.options[number]; ok {
		return options
	}
	return testNumberOptions{RecordingEnabled: true}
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

func (f *numberAPIFixture) setAutomaticPool(kind string, numbers ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.automaticPools[kind] = numbers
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

func (f *numberAPIFixture) setRouting(number, mode, key, target string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routing[number] = map[string]string{"routingType": mode, key: target}
}

func (f *numberAPIFixture) requireRouting(t *testing.T, number, mode, key, target string) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if route := f.routing[number]; route["routingType"] != mode || route[key] != target {
		t.Fatalf("API number %s routing = %v, want %s %s=%q", number, route, mode, key, target)
	}
}

func (f *numberAPIFixture) serveSafetyRouting(w http.ResponseWriter, req *http.Request, target string) {
	number := strings.TrimSuffix(target, "/forwarding")
	if _, exists := f.numbers[number]; !exists || !slices.Contains(f.automaticPools[safetyRequest], number) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if req.Method == http.MethodPut && target == number+"/forwarding" {
		var fields map[string]string
		if err := json.NewDecoder(req.Body).Decode(&fields); err != nil || len(fields) != 2 ||
			fields["forwardMode"] != "platform" || fields["forwardTo"] == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.routing[number] = map[string]string{"routingType": "forward", "forwardTo": fields["forwardTo"]}
		f.requests[numberAPIRequest{http.MethodPut, target}]++
	} else if req.Method != http.MethodGet || target != number {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	mode, targets := "carrier_direct", []string{}
	if to := f.routing[number]["forwardTo"]; to != "" {
		mode, targets = "platform", []string{to}
	}
	json.NewEncoder(w).Encode(map[string]any{"number": number, "forwardMode": mode, "forwardTargets": targets})
}

func (f *numberAPIFixture) serveHTTP(w http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if req.Header.Get("Authorization") != "Bearer "+testAPIKey {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if target, ok := strings.CutPrefix(req.URL.Path, "/v1/accounts/"+testAccountID+"/safety-numbers/"); ok {
		f.serveSafetyRouting(w, req, target)
		return
	}
	target := strings.TrimPrefix(req.URL.Path, numbersPath+"/")
	automaticType := ""
	if req.Method == http.MethodPost {
		automaticType = automaticNumberPaths[req.URL.Path]
	}
	if automaticType != "" {
		var validBody bool
		if automaticType == safetyRequest {
			var body map[string]json.RawMessage
			validBody = req.Header.Get("Content-Type") == "application/json" &&
				json.NewDecoder(req.Body).Decode(&body) == nil && body != nil && len(body) == 0
		} else {
			validBody = req.ContentLength == 0
		}
		if !validBody || req.Header.Get("Idempotency-Key") != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		target = automaticType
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

	if automaticType != "" {
		for _, number := range f.automaticPools[automaticType] {
			if _, issued := f.numbers[number]; !issued {
				target = number
				break
			}
		}
		if target == automaticType {
			if automaticType == representativeRequest {
				w.WriteHeader(http.StatusConflict)
				fmt.Fprint(w, `{"error":"대표번호 풀이 비어있습니다"}`)
			} else {
				w.WriteHeader(http.StatusServiceUnavailable)
				fmt.Fprint(w, `{"code":"pool_empty"}`)
			}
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
		if automaticType == safetyRequest {
			fmt.Fprintf(w, `{"number":%q,"forwardMode":"carrier_direct","forwardTargets":[],"carrierStatus":"pending"}`, target)
			return
		}
		if automaticType == tollFreeRequest {
			fmt.Fprintf(w, `{"number":%q,"routingType":"webhook","configured":false,"friendlyName":null}`, target)
			return
		}
	} else if !issued {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"error":"번호를 찾을 수 없습니다","code":"number_not_found"}`)
		return
	} else {
		switch req.Method {
		case http.MethodGet:
		case http.MethodPut:
			payload, err := io.ReadAll(req.Body)
			var options struct {
				RecordingEnabled         *bool `json:"recordingEnabled"`
				RejectCallerIDRestricted *bool `json:"rejectCallerIdRestricted"`
			}
			if err != nil || json.Unmarshal(payload, &options) != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if options.RecordingEnabled != nil || options.RejectCallerIDRestricted != nil {
				current := f.numberOptions(target)
				if options.RecordingEnabled != nil {
					current.RecordingEnabled = *options.RecordingEnabled
				}
				if options.RejectCallerIDRestricted != nil {
					current.RejectCallerIDRestricted = *options.RejectCallerIDRestricted
				}
				f.options[target] = current
				break
			}
			var body map[string]*string
			if json.Unmarshal(payload, &body) != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if name := body["friendlyName"]; len(body) == 1 && name != nil {
				alias = *name
				f.numbers[target] = alias
			} else {
				fields := map[string]string{
					"agent": "agentId", "callflow": "callFlowId", "forward": "forwardTo",
					"sip": "sipEndpointId", "softphone": "sipCredentialId", "webhook": "webhookUrl",
				}
				mode := body["routingType"]
				if len(body) != 2 || mode == nil || body[fields[*mode]] == nil || slices.Contains(f.automaticPools[safetyRequest], target) {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				field := fields[*mode]
				f.routing[target] = map[string]string{"routingType": *mode, field: *body[field]}
			}
		case http.MethodDelete:
			delete(f.numbers, target)
			delete(f.routing, target)
			delete(f.options, target)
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
	for kind, pool := range f.automaticPools {
		if slices.Contains(pool, target) {
			numberType = kind
			break
		}
	}
	options := f.numberOptions(target)
	response := map[string]any{
		"number": target, "friendlyName": name, "numberType": numberType,
		"recordingEnabled": options.RecordingEnabled, "rejectCallerIdRestricted": options.RejectCallerIDRestricted,
	}
	for k, v := range f.routing[target] {
		response[k] = v
	}
	json.NewEncoder(w).Encode(response)
}
