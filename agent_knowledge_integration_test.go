package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const defaultTestAgentConfiguration = `{
  "outputMode": "external_tts",
  "language": "ko",
  "knowledge": {"enabled": false, "topK": 5},
  "llm": {"provider": "openai-realtime", "model": "gpt-realtime-2.1-mini"},
  "tts": {"provider": "cartesia", "model": "sonic-3.5", "voice": "example-voice"}
}`

func agentKnowledgeConfig(enabled bool) string {
	return agentConfig(fmt.Sprintf(`
  name = "고객지원"
  configuration = {
    knowledge = { enabled = %t }
  }
`, enabled))
}

func TestAgentKnowledgeConfiguration(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	tf.writeConfig(agentKnowledgeConfig(true))
	tf.applyPlan(map[string]string{agentAddress: "create"})
	want := strings.Replace(defaultTestAgentConfiguration, `"enabled": false`, `"enabled": true`, 1)
	api.requireConfiguration(t, want, 1)
	tf.requirePlan(nil)

	// Console settings unrelated to the switch must survive a whole-configuration PATCH.
	configured := strings.Replace(want, `"topK": 5`, `"topK": 8`, 1)
	configured = strings.Replace(configured, `"language": "ko",`, `"language": "en", "stt": null,`, 1)
	api.mu.Lock()
	api.configuration = json.RawMessage(configured)
	api.mu.Unlock()
	tf.writeConfig(agentKnowledgeConfig(false))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	want = strings.Replace(configured, ` "stt": null,`, "", 1)
	want = strings.Replace(want, `"enabled": true`, `"enabled": false`, 1)
	api.requireConfiguration(t, want, 2)
	tf.requirePlan(nil)

	// Fix drift only while the switch is declared.
	api.mu.Lock()
	api.configuration = json.RawMessage(configured)
	api.mu.Unlock()
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireConfiguration(t, want, 3)
	tf.requirePlan(nil)

	voice := agentVoiceConfig("고객지원", "live", "", "gpt-live-1.1", "noeul")
	combined := strings.Replace(voice, "    llm = {", "    knowledge = { enabled = true }\n    llm = {", 1)
	tf.writeConfig(combined)
	tf.applyPlan(map[string]string{agentAddress: "update"})
	want = `{"outputMode":"live","language":"en","knowledge":{"enabled":true,"topK":8},"llm":{"provider":"openai-live","model":"gpt-live-1.1","voice":"noeul"}}`
	api.requireConfiguration(t, want, 4)
	tf.requirePlan(nil)

	tf.writeConfig(voice)
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireConfiguration(t, want, 4)
	tf.requirePlan(nil)
}

func TestAgentKnowledgeCreateRetry(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	api.mu.Lock()
	api.rejectConfiguration = true
	api.mu.Unlock()
	tf.writeConfig(agentKnowledgeConfig(true))
	out, err := tf.apply()
	tf.requireFailure(out, err, "에이전트 실행 설정을 적용하지 못했습니다.")
	api.requireAgent(t, testAgentRecord{})

	api.mu.Lock()
	api.rejectConfiguration = false
	api.mu.Unlock()
	tf.applyPlan(map[string]string{agentAddress: "create"})
	tf.requirePlan(nil)
}
