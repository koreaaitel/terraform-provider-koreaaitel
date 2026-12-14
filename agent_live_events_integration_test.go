package main

import (
	"slices"
	"strings"
	"testing"
)

func TestAgentLiveEventsAndConfiguration(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	requireEvents := func(want ...string) {
		t.Helper()
		api.mu.Lock()
		defer api.mu.Unlock()
		if api.liveEvents == nil || api.liveEvents.Events == nil ||
			!slices.Equal(slices.Sorted(slices.Values(api.liveEvents.Events)), slices.Sorted(slices.Values(want))) {
			t.Fatalf("API live events = %+v, want %v", api.liveEvents, want)
		}
	}

	configuration := `
  name = "고객지원"
  configuration = {
    language = "en"
    knowledge = { top_k = 3 }
  }
`
	events := `  live_events = { events = ["dtmf.received", "transcript.final"] }`
	tf.writeConfig(agentConfig(configuration + events))
	tf.applyPlan(map[string]string{agentAddress: "create"})
	requireEvents("dtmf.received", "transcript.final")
	want := strings.Replace(defaultTestAgentConfiguration, `"language": "ko"`, `"language": "en"`, 1)
	want = strings.Replace(want, `"topK": 5`, `"topK": 3`, 1)
	api.requireConfiguration(t, want, 1)
	tf.requirePlan(nil)

	tf.writeConfig(agentConfig(configuration + `  live_events = { events = ["transcript.final", "dtmf.received"] }`))
	tf.requirePlan(nil)
	tf.writeConfig(agentConfig(configuration))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	requireEvents("dtmf.received", "transcript.final")

	tf.writeConfig(agentConfig(configuration + `  live_events = { events = [] }`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	requireEvents()
	api.requireConfiguration(t, want, 1)
	tf.requirePlan(nil)
}

func TestAgentLiveEventsAndConfigurationValidation(t *testing.T) {
	_, tf := newAgentScenario(t, false)
	for _, test := range []struct {
		name       string
		config     string
		diagnostic string
	}{
		{"unknown event", `live_events = { events = ["transcript.unknown"] }`, "지원하지 않는 통화 중 이벤트입니다."},
		{"empty language", `configuration = { language = " " }`, "에이전트 언어가 비어 있습니다."},
		{"negative top_k", `configuration = { knowledge = { top_k = 0 } }`, "검색할 문서 조각 수가 올바르지 않습니다."},
		{"excessive top_k", `configuration = { knowledge = { top_k = 11 } }`, "검색할 문서 조각 수가 올바르지 않습니다."},
		{"empty knowledge", `configuration = { knowledge = {} }`, "지식 검색 설정이 비어 있습니다."},
	} {
		t.Run(test.name, func(t *testing.T) {
			tf.writeConfig(agentConfig("  name = \"고객지원\"\n  " + test.config + "\n"))
			out, err := tf.run("plan", "-input=false", "-no-color")
			tf.requireFailure(out, err, test.diagnostic)
		})
	}
}
