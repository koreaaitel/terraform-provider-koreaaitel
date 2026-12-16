package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func agentVoiceConfig(name, mode, provider, model, voice string) string {
	providerLine := ""
	if provider != "" {
		providerLine = fmt.Sprintf("      provider = %q\n", provider)
	}
	return agentConfig(fmt.Sprintf(`
  name = %q
  configuration = {
    output_mode = %q
    llm = {
%s      model = %q
      voice = %q
    }
  }
`, name, mode, providerLine, model, voice))
}

func TestAgentVoiceConfiguration(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	tf.writeConfig(agentVoiceConfig("고객지원", "realtime_voice", "", "gpt-realtime-2.1-mini", "marin"))
	tf.applyPlan(map[string]string{agentAddress: "create"})
	api.requireConfiguration(t, `{"outputMode":"realtime_voice","llm":{"provider":"openai-realtime","model":"gpt-realtime-2.1-mini","voice":"marin"}}`, 1)
	tf.requirePlan(nil)

	// Earlier provider versions did not store the knowledge attribute in configuration.
	statePath := filepath.Join(tf.dir, "terraform.tfstate")
	savedState, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	previousState := strings.Replace(string(savedState), `"knowledge": null,`, "", 1)
	if previousState == string(savedState) {
		t.Fatal("expected a null knowledge attribute in the current state")
	}
	if err := os.WriteFile(statePath, []byte(previousState), 0600); err != nil {
		t.Fatal(err)
	}
	tf.requirePlan(nil)

	api.mu.Lock()
	api.configuration = json.RawMessage(`{"outputMode":"realtime_voice","language":"en","knowledge":{"enabled":true,"topK":7},"stt":null,"llm":{"provider":"openai-realtime","model":"gpt-realtime-2.1-mini","voice":"marin","turn_eagerness":"low"}}`)
	api.mu.Unlock()
	tf.writeConfig(agentVoiceConfig("고객지원", "live", "", "gpt-live-1.1", "noeul"))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireConfiguration(t, `{"outputMode":"live","language":"en","knowledge":{"enabled":true,"topK":7},"llm":{"provider":"openai-live","model":"gpt-live-1.1","voice":"noeul"}}`, 2)
	// The API adds defaults and returns unused slots as null on reads.
	api.mu.Lock()
	api.configuration = json.RawMessage(`{"outputMode":"live","language":"en","knowledge":{"enabled":true,"topK":7},"stt":null,"tts":null,"llm":{"provider":"openai-live","model":"gpt-live-1.1","voice":"noeul","backend_reasoning_effort":"medium"}}`)
	api.mu.Unlock()

	tf.writeConfig(agentVoiceConfig("상담", "live", "openai-live", "gpt-live-1.1", "noeul"))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireConfiguration(t, `{"outputMode":"live","language":"en","knowledge":{"enabled":true,"topK":7},"stt":null,"tts":null,"llm":{"provider":"openai-live","model":"gpt-live-1.1","voice":"noeul","backend_reasoning_effort":"medium"}}`, 2)

	tf.writeConfig(agentVoiceConfig("상담", "live", "", "gpt-live-1.1", "marin"))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	want := `{"outputMode":"live","language":"en","knowledge":{"enabled":true,"topK":7},"llm":{"provider":"openai-live","model":"gpt-live-1.1","voice":"marin","backend_reasoning_effort":"medium"}}`
	api.requireConfiguration(t, want, 3)
	tf.requirePlan(nil)

	tf.writeConfig(agentConfig(`name = "상담"`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireConfiguration(t, want, 3)
	tf.requirePlan(nil)

	// Starting to manage matching settings does not send a replacement to the API.
	tf.writeConfig(agentVoiceConfig("상담", "live", "", "gpt-live-1.1", "marin"))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireConfiguration(t, want, 3)
	tf.requirePlan(nil)

	// An agent using the retired model can be moved to the supported model in place.
	api.mu.Lock()
	api.configuration = json.RawMessage(strings.Replace(want, `"gpt-live-1.1"`, `"gpt-live-1"`, 1))
	api.mu.Unlock()
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireConfiguration(t, want, 4)
	tf.requirePlan(nil)
}

func TestAgentVoiceConfigurationPlanValidation(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	for _, tc := range []struct {
		name, mode, provider, model, voice, diagnostic string
	}{
		{"provider_mismatch", "live", "openai-realtime", "gpt-live-1.1", "noeul", "실행 모드와 모델 제공자가 일치하지 않습니다."},
		{"model_mismatch", "live", "", "gpt-realtime-2.1-mini", "noeul", "실행 모드에서 지원하지 않는 모델입니다."},
		{"realtime_voice_mismatch", "realtime_voice", "", "gpt-realtime-2.1-mini", "noeul", "모델에서 지원하지 않는 음성입니다."},
		{"live_voice_mismatch", "live", "", "gpt-live-1.1", "no-such-voice", "모델에서 지원하지 않는 음성입니다."},
		{"deprecated_live_model", "live", "", "gpt-live-1", "noeul", `"live"에서 지원하는 모델은 gpt-live-1.1입니다.`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tf.writeConfig(agentVoiceConfig("상담", tc.mode, tc.provider, tc.model, tc.voice))
			out, err := tf.run("plan", "-input=false", "-no-color")
			tf.requireFailure(out, err, tc.diagnostic)
		})
	}

	variableConfig := strings.Replace(agentVoiceConfig("상담", "live", "", "gpt-live-1.1", "no-such-voice"), `"no-such-voice"`, "var.voice", 1)
	tf.writeConfig(variableConfig + "\nvariable \"voice\" { type = string }\n")
	out, err := tf.run("plan", "-input=false", "-no-color", "-var=voice=no-such-voice")
	tf.requireFailure(out, err, "모델에서 지원하지 않는 음성입니다.")

	tf.writeConfig(agentVoiceConfig("상담", "live", "", "gpt-live-1.1", "brise"))
	tf.requirePlan(map[string]string{agentAddress: "create"})
	api.requireAgent(t, testAgentRecord{})
}

type testAgentRecord struct {
	AgentID      string `json:"agentId"`
	Name         string `json:"name"`
	Timezone     string `json:"-"`
	Instructions string `json:"instructions"`
	Greeting     bool   `json:"greeting"`
}

type testAgentLiveEvents struct {
	Events []string `json:"events"`
}

type agentAPIFixture struct {
	mu                  sync.Mutex
	numbers             *numberAPIFixture
	record              testAgentRecord
	creates             int
	loseCreateResponse  bool
	configuration       json.RawMessage
	configurationWrites int
	rejectConfiguration bool
	transfer            map[string]any
	transferWrites      int
	rejectTransfer      bool
	idle                map[string]any
	idleWrites          int
	liveEvents          *testAgentLiveEvents
	callSettings        testAgentCallSettings
	callSettingsWrites  int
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

func (f *agentAPIFixture) requireConfiguration(t *testing.T, want string, writes int) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	canonical := func(data []byte) string {
		t.Helper()
		var value any
		if err := json.Unmarshal(data, &value); err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return string(encoded)
	}
	if got := canonical(f.configuration); got != canonical([]byte(want)) || f.configurationWrites != writes {
		t.Fatalf("API configuration = %s (%d writes), want %s (%d writes)", got, f.configurationWrites, want, writes)
	}
}

func (f *agentAPIFixture) serveHTTP(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path == agentsPath+"/voices" {
		serveTestAgentVoices(w, req)
		return
	}
	if req.URL.Path == agentsPath+"/"+testAgentID+"/transfer" {
		f.serveTransfer(w, req)
		return
	}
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
			testAgentCallSettings
			Name          *string              `json:"name"`
			Timezone      json.RawMessage      `json:"timezone"`
			Instructions  *string              `json:"instructions"`
			Greeting      *bool                `json:"greeting"`
			Configuration json.RawMessage      `json:"configuration"`
			Idle          map[string]any       `json:"idle"`
			LiveEvents    *testAgentLiveEvents `json:"liveEvents"`
		}
		decoder := json.NewDecoder(req.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&changes) != nil || (creating && changes.Name == nil) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if changes.Configuration != nil && f.rejectConfiguration {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if creating {
			f.creates++
			f.record = testAgentRecord{AgentID: testAgentID, Instructions: "기본 지침", Greeting: true}
			f.configuration = json.RawMessage(defaultTestAgentConfiguration)
			f.transfer = defaultTestAgentTransfer()
			f.idle = map[string]any{"enabled": false, "timeout": float64(8), "prompt": "여보세요?", "maxNudges": float64(1)}
			f.callSettings = defaultTestAgentCallSettings()
		}
		if changes.Name != nil {
			f.record.Name = strings.TrimSpace(*changes.Name)
		}
		if changes.Instructions != nil {
			f.record.Instructions = *changes.Instructions
		}
		if changes.Timezone != nil {
			var zone *string
			if json.Unmarshal(changes.Timezone, &zone) != nil || (zone != nil && *zone == "") {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			f.record.Timezone = ""
			if zone != nil {
				f.record.Timezone = *zone
			}
		}
		if changes.Greeting != nil {
			f.record.Greeting = *changes.Greeting
		}
		if changes.Configuration != nil {
			f.configuration = changes.Configuration
			f.configurationWrites++
		}
		if changes.Idle != nil {
			for name, value := range changes.Idle {
				f.idle[name] = value
			}
			f.idleWrites++
		}
		if changes.LiveEvents != nil {
			f.liveEvents = changes.LiveEvents
		}
		f.applyTestCallSettings(changes.testAgentCallSettings)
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
		f.configuration = nil
		f.transfer = nil
		f.idle = nil
		f.liveEvents = nil
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var timezone *string
	if f.record.Timezone != "" {
		timezone = &f.record.Timezone
	}
	json.NewEncoder(w).Encode(struct {
		Timezone *string `json:"timezone"`
		testAgentRecord
		testAgentCallSettings
		Configuration json.RawMessage      `json:"configuration,omitempty"`
		Idle          map[string]any       `json:"idle,omitempty"`
		LiveEvents    *testAgentLiveEvents `json:"liveEvents,omitempty"`
	}{timezone, f.record, f.callSettings, f.configuration, f.idle, f.liveEvents})
}

func TestAgentTimezone(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	tf.writeConfig(agentConfig(`  name = "clock"
  timezone = "Invalid/Zone"`))
	out, err := tf.run("plan", "-input=false", "-no-color")
	tf.requireFailure(out, err, "시간대가 올바르지 않습니다.")
	for i, zone := range []string{"America/New_York", "UTC", ""} {
		tf.writeConfig(agentConfig("  name = \"clock\"\n  timezone = \"" + zone + "\"\n"))
		action := "update"
		if i == 0 {
			action = "create"
		}
		tf.applyPlan(map[string]string{agentAddress: action})
		api.requireAgent(t, testAgentRecord{AgentID: testAgentID, Name: "clock", Instructions: "기본 지침", Greeting: true, Timezone: zone})
		tf.requirePlan(nil)
	}
	api.mu.Lock()
	api.record.Timezone = "Asia/Seoul"
	api.mu.Unlock()
	tf.writeConfig(agentConfig(`  name = "clock"
  timezone = null`))
	tf.requirePlan(nil)
	tf.writeConfig(agentConfig("  name = \"clock\"\n"))
	tf.requirePlan(nil)
}
