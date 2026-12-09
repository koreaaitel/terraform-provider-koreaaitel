package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

const agentTransferConfig = `
  name = "고객지원"
  transfer = {
    enabled = true
    targets = [
      { label = "상담팀", number = "010-1234-5678" },
      { label = "예약팀", number = "+82-10-9876-5432" },
    ]
    timeout = 15
    on_failure = { action = "return" }
  }
`

func TestAgentTransferPreservesUnmanagedSettings(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	tf.writeConfig(agentConfig(`name = "고객지원"`))
	tf.applyPlan(map[string]string{agentAddress: "create"})
	api.mu.Lock()
	api.transfer["enabled"] = true
	api.transfer["holdMedia"] = "ringback"
	api.transfer["targets"] = []any{map[string]any{
		"label": "상담팀", "number": "01012345678", "weeklySchedule": map[string]any{"timezone": "Asia/Seoul", "windows": []any{}},
	}}
	api.transfer["whisper"] = map[string]any{"enabled": true, "template": "{발신번호} 고객님 문의입니다."}
	api.transfer["onFailure"] = map[string]any{"enabled": true, "message": "연결 실패 안내", "action": "hangup"}
	api.mu.Unlock()
	original := api.testTransferJSON(t, 0)

	tf.writeConfig(agentConfig(`name = "상담"`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	if actual := api.testTransferJSON(t, 0); actual != original {
		t.Fatalf("omitting transfer changed it: %s", actual)
	}

	tf.writeConfig(agentConfig(`
  name     = "상담"
  transfer = { enabled = false }
`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	var expected map[string]any
	if err := json.Unmarshal([]byte(original), &expected); err != nil {
		t.Fatal(err)
	}
	expected["enabled"] = false
	assertTestTransfer(t, api, 1, expected)
	tf.requirePlan(nil)

	tf.writeConfig(agentConfig(agentTransferConfig))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	expected["enabled"] = true
	expected["timeout"] = 15
	expected["onFailure"].(map[string]any)["action"] = "return"
	expected["targets"] = append(expected["targets"].([]any), map[string]any{"label": "예약팀", "number": "01098765432"})
	assertTestTransfer(t, api, 2, expected)
	tf.requirePlan(nil)

	tf.writeConfig(agentConfig(`name = "고객지원"`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	assertTestTransfer(t, api, 2, expected)
	tf.requirePlan(nil)
}

func TestAgentTransferCreateRetry(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	api.mu.Lock()
	api.rejectTransfer = true
	api.mu.Unlock()
	tf.writeConfig(agentConfig(agentTransferConfig))
	out, err := tf.apply()
	tf.requireFailure(out, err, "상담원 전환을 적용하지 못했습니다.")
	api.requireAgent(t, testAgentRecord{})

	api.mu.Lock()
	api.rejectTransfer = false
	api.mu.Unlock()
	tf.applyPlan(map[string]string{agentAddress: "create"})
	tf.requirePlan(nil)
	expected := defaultTestAgentTransfer()
	expected["enabled"] = true
	expected["timeout"] = 15
	expected["onFailure"].(map[string]any)["action"] = "return"
	expected["targets"] = []any{
		map[string]any{"label": "상담팀", "number": "01012345678"},
		map[string]any{"label": "예약팀", "number": "01098765432"},
	}
	assertTestTransfer(t, api, 1, expected)
}

func defaultTestAgentTransfer() map[string]any {
	return map[string]any{
		"enabled": false, "targets": []any{}, "timeout": 30, "callerId": "account", "holdMedia": "moh",
		"whisper":    map[string]any{"enabled": false, "template": "기본 안내"},
		"onFailure":  map[string]any{"enabled": false, "message": "", "action": "hangup"},
		"activeFrom": nil, "activeUntil": nil,
	}
}

func assertTestTransfer(t *testing.T, api *agentAPIFixture, writes int, expected map[string]any) {
	t.Helper()
	want, err := json.Marshal(expected)
	if err != nil {
		t.Fatal(err)
	}
	if actual := api.testTransferJSON(t, writes); actual != string(want) {
		t.Fatalf("transfer = %s, want %s", actual, want)
	}
}

func (f *agentAPIFixture) testTransferJSON(t *testing.T, writes int) string {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.transferWrites != writes {
		t.Fatalf("transfer writes = %d, want %d", f.transferWrites, writes)
	}
	value, err := json.Marshal(f.transfer)
	if err != nil {
		t.Fatal(err)
	}
	return string(value)
}

func (f *agentAPIFixture) serveTransfer(w http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if req.Header.Get("Authorization") != "Bearer "+testAPIKey {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if f.record.AgentID == "" {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"code":"AGENT_NOT_FOUND"}`)
		return
	}
	switch req.Method {
	case http.MethodGet:
	case http.MethodPut:
		if f.rejectTransfer {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"code":"api_key_agent_transfer_restricted"}`)
			return
		}
		var transfer map[string]any
		if json.NewDecoder(req.Body).Decode(&transfer) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.transfer, f.transferWrites = transfer, f.transferWrites+1
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	json.NewEncoder(w).Encode(f.transfer)
}
