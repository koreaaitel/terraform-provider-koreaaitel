package main

import (
	"encoding/json"
	"fmt"
	"testing"
)

type testAgentCallSettings struct {
	MaxDurationSeconds  json.RawMessage `json:"maxDurationSeconds,omitempty"`
	BeginMessageDelayMs *int            `json:"beginMessageDelayMs,omitempty"`
	OutboundPrewarm     *bool           `json:"outboundPrewarm,omitempty"`
}

func defaultTestAgentCallSettings() testAgentCallSettings {
	delay, prewarm := 0, true
	return testAgentCallSettings{json.RawMessage("null"), &delay, &prewarm}
}

func (f *agentAPIFixture) applyTestCallSettings(changes testAgentCallSettings) {
	if changes.MaxDurationSeconds == nil && changes.BeginMessageDelayMs == nil && changes.OutboundPrewarm == nil {
		return
	}
	f.callSettingsWrites++
	if changes.MaxDurationSeconds != nil {
		f.callSettings.MaxDurationSeconds = changes.MaxDurationSeconds
	}
	if changes.BeginMessageDelayMs != nil {
		f.callSettings.BeginMessageDelayMs = changes.BeginMessageDelayMs
	}
	if changes.OutboundPrewarm != nil {
		f.callSettings.OutboundPrewarm = changes.OutboundPrewarm
	}
}

func (f *agentAPIFixture) requireCallSettings(t *testing.T, duration string, delay int, prewarm bool, writes int) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	settings := f.callSettings
	if string(settings.MaxDurationSeconds) != duration || *settings.BeginMessageDelayMs != delay ||
		*settings.OutboundPrewarm != prewarm || f.callSettingsWrites != writes {
		t.Fatalf("API call settings = %s, %d, %t (%d writes), want %s, %d, %t (%d writes)",
			settings.MaxDurationSeconds, *settings.BeginMessageDelayMs, *settings.OutboundPrewarm, f.callSettingsWrites,
			duration, delay, prewarm, writes)
	}
}

func TestAgentCallSettings(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	tf.writeConfig(agentConfig(`
  name                   = "고객지원"
  max_duration_seconds   = 60
  begin_message_delay_ms = 2500
  outbound_prewarm       = false
`))
	tf.applyPlan(map[string]string{agentAddress: "create"})
	api.requireCallSettings(t, "60", 2500, false, 1)
	tf.requirePlan(nil)

	tf.writeConfig(agentConfig(`
  name                 = "고객지원"
  max_duration_seconds = 0
`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireCallSettings(t, "null", 2500, false, 2)
	tf.requirePlan(nil)

	tf.writeConfig(agentConfig(`
  name                   = "고객지원"
  begin_message_delay_ms = 0
  outbound_prewarm       = true
`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireCallSettings(t, "null", 0, true, 3)
	tf.requirePlan(nil)

	api.mu.Lock()
	*api.callSettings.OutboundPrewarm = false
	api.mu.Unlock()
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireCallSettings(t, "null", 0, true, 4)
	tf.requirePlan(nil)

	tf.writeConfig(agentConfig(`name = "고객지원"`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireCallSettings(t, "null", 0, true, 4)
	tf.requirePlan(nil)
}

func TestAgentCallSettingsPlanValidation(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	for _, test := range []struct {
		argument string
		message  string
	}{
		{"max_duration_seconds = 9", "최대 통화 시간이 올바르지 않습니다."},
		{"max_duration_seconds = 7201", "최대 통화 시간이 올바르지 않습니다."},
		{"begin_message_delay_ms = 5001", "첫 인사 대기 시간이 올바르지 않습니다."},
	} {
		tf.writeConfig(agentConfig(fmt.Sprintf("name = \"고객지원\"\n%s", test.argument)))
		out, err := tf.run("plan", "-input=false", "-no-color")
		tf.requireFailure(out, err, test.message)
	}
	api.requireAgent(t, testAgentRecord{})
}
