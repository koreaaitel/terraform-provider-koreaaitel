package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const (
	testAgentID  = "agent-support"
	agentAddress = "koreaaitel_agent.support"
	agentsPath   = "/v1/accounts/" + testAccountID + "/agents"
)

const agentPhoneConfig = `
resource "koreaaitel_phone_number" "main" {
  inbound_routing = {
    type   = "AGENT"
    target = koreaaitel_agent.support.agent_id
  }
}
`

func agentConfig(attributes string) string {
	return testProviderConfig + fmt.Sprintf("resource %q %q {\n%s\n}\n", "koreaaitel_agent", "support", attributes)
}

func TestAgentPhoneNumberLifecycle(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	tf.writeConfig(agentConfig(`
  name     = "  고객지원  "
  greeting = false
`) + agentPhoneConfig)
	tf.applyPlan(map[string]string{agentAddress: "create", phoneNumberAddress: "create"})
	api.requireAgent(t, testAgentRecord{
		AgentID: testAgentID, Name: "고객지원", Instructions: "기본 지침", Greeting: false,
	})
	api.numbers.requireRouting(t, numberA, "agent", "agentId", testAgentID)
	tf.requireRoutingState(phoneNumberAddress, "AGENT", testAgentID)
	tf.requirePlan(nil)

	// 콘솔 변경을 반영하되 Terraform에 선언한 지침만 갱신한다.
	api.mu.Lock()
	api.record.Greeting = true
	api.mu.Unlock()
	tf.writeConfig(agentConfig(`
  name         = "고객지원"
  instructions = "예약 요청을 확인하세요."
`) + agentPhoneConfig)
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireAgent(t, testAgentRecord{
		AgentID: testAgentID, Name: "고객지원", Instructions: "예약 요청을 확인하세요.", Greeting: true,
	})
	tf.requirePlan(nil)

	imported := tf.terraformHarness.workspace(t)
	imported.writeConfig(agentConfig(`  name = "고객지원"`))
	imported.mustRun("import", "-input=false", "-no-color", agentAddress, testAccountID+"/"+testAgentID)
	imported.requirePlan(nil)
	out, err := imported.destroy()
	imported.requireFailure(out, err, "이 에이전트에 연결된 번호가 있습니다")

	tf.writeConfig(testProviderConfig)
	tf.applyPlan(map[string]string{agentAddress: "delete", phoneNumberAddress: "delete"})
	api.numbers.requireReleased(t, numberA)
	api.requireAgent(t, testAgentRecord{})
	api.numbers.requireRequests(t, http.MethodPost, numberA, 1)
}

func TestAgentUnconfirmedCreationPreventsDuplicates(t *testing.T) {
	api, tf := newAgentScenario(t, true)
	tf.writeConfig(agentConfig(`  name = "고객지원"`) + agentPhoneConfig)
	out, err := tf.apply()
	tf.requireFailure(out, err, "착신 대상을 확인할 수 없습니다")
	if !strings.Contains(out, "에이전트 생성 확인 대기") {
		t.Fatalf("missing pending creation warning:\n%s", out)
	}
	out, err = tf.apply()
	tf.requireFailure(out, err, "에이전트 생성 결과를 확인해야 합니다")
	api.numbers.requireRequests(t, http.MethodPost, numberA, 0)
	api.mu.Lock()
	defer api.mu.Unlock()
	if api.creates != 1 || api.record.AgentID != testAgentID {
		t.Fatalf("expected a single API creation, got %d attempts and %q", api.creates, api.record.AgentID)
	}
}

type testAgentRecord struct {
	AgentID      string `json:"agentId"`
	Name         string `json:"name"`
	Instructions string `json:"instructions"`
	Greeting     bool   `json:"greeting"`
}

type agentAPIFixture struct {
	mu                 sync.Mutex
	numbers            *numberAPIFixture
	record             testAgentRecord
	creates            int
	loseCreateResponse bool
}

func newAgentScenario(t *testing.T, loseCreateResponse bool) (*agentAPIFixture, *terraformWorkspace) {
	t.Helper()
	api := &agentAPIFixture{numbers: newNumberAPIFixture(numberA), loseCreateResponse: loseCreateResponse}
	server := httptest.NewServer(http.HandlerFunc(api.serveHTTP))
	t.Cleanup(server.Close)
	return api, newTerraformHarness(t, server.URL).workspace(t)
}

func (f *agentAPIFixture) requireAgent(t *testing.T, want testAgentRecord) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.record != want {
		t.Fatalf("API agent = %+v, want %+v", f.record, want)
	}
}

func (f *agentAPIFixture) serveHTTP(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path != agentsPath && req.URL.Path != agentsPath+"/"+testAgentID {
		f.numbers.serveHTTP(w, req)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if req.Header.Get("Authorization") != "Bearer "+testAPIKey {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	creating := req.Method == http.MethodPost && req.URL.Path == agentsPath
	if !creating && f.record.AgentID == "" {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"code":"AGENT_NOT_FOUND"}`)
		return
	}
	switch req.Method {
	case http.MethodPost, http.MethodPatch:
		var changes struct {
			Name         *string `json:"name"`
			Instructions *string `json:"instructions"`
			Greeting     *bool   `json:"greeting"`
		}
		decoder := json.NewDecoder(req.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&changes) != nil || (creating && changes.Name == nil) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if creating {
			f.creates++
			f.record = testAgentRecord{AgentID: testAgentID, Instructions: "기본 지침", Greeting: true}
		}
		if changes.Name != nil {
			f.record.Name = strings.TrimSpace(*changes.Name)
		}
		if changes.Instructions != nil {
			f.record.Instructions = *changes.Instructions
		}
		if changes.Greeting != nil {
			f.record.Greeting = *changes.Greeting
		}
		if creating && f.loseCreateResponse {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if creating {
			w.WriteHeader(http.StatusCreated)
		}
	case http.MethodGet:
	case http.MethodDelete:
		f.numbers.mu.Lock()
		defer f.numbers.mu.Unlock()
		for _, route := range f.numbers.routing {
			if route["agentId"] == testAgentID {
				w.WriteHeader(http.StatusConflict)
				fmt.Fprint(w, `{"code":"AGENT_IN_USE"}`)
				return
			}
		}
		f.record = testAgentRecord{}
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	json.NewEncoder(w).Encode(f.record)
}
