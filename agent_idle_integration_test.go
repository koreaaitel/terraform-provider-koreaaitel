package main

import (
	"fmt"
	"maps"
	"testing"
)

func TestAgentIdleLifecycle(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	tf.writeConfig(agentConfig(`
  name = "고객지원"
  idle = {
    enabled    = true
    timeout    = 5.5
    prompt     = "제 목소리가 들리시나요?"
    max_nudges = 2
  }
`))
	tf.applyPlan(map[string]string{agentAddress: "create"})
	expected := map[string]any{"enabled": true, "timeout": 5.5, "prompt": "제 목소리가 들리시나요?", "maxNudges": float64(2)}
	api.requireIdle(t, expected, 1)
	tf.requirePlan(nil)

	tf.writeConfig(agentConfig(`name = "고객지원"
  idle = { max_nudges = 0, prompt = "" }`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	expected["maxNudges"] = float64(0)
	expected["prompt"] = ""
	api.requireIdle(t, expected, 2)
	tf.requirePlan(nil)

	tf.writeConfig(agentConfig(`name = "고객지원"
  idle = { enabled = false }`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	expected["enabled"] = false
	api.requireIdle(t, expected, 3)
	tf.requirePlan(nil)

	api.mu.Lock()
	api.idle["enabled"] = true
	api.mu.Unlock()
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireIdle(t, expected, 4)
	tf.requirePlan(nil)

	tf.writeConfig(agentConfig(`name = "고객지원"`))
	tf.applyPlan(map[string]string{agentAddress: "update"})
	api.requireIdle(t, expected, 4)
	tf.requirePlan(nil)
}

func TestAgentIdlePlanValidation(t *testing.T) {
	api, tf := newAgentScenario(t, false)
	for _, test := range []struct {
		settings string
		message  string
	}{
		{"", "무응답 처리 설정이 비어 있습니다."},
		{"timeout = 2", "무응답 대기 시간이 올바르지 않습니다."},
		{"max_nudges = 6", "최대 되묻기 횟수가 올바르지 않습니다."},
	} {
		tf.writeConfig(agentConfig(fmt.Sprintf("name = \"고객지원\"\nidle = { %s }", test.settings)))
		out, err := tf.run("plan", "-input=false", "-no-color")
		tf.requireFailure(out, err, test.message)
	}
	api.requireAgent(t, testAgentRecord{})
}

func (f *agentAPIFixture) requireIdle(t *testing.T, expected map[string]any, writes int) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if !maps.Equal(f.idle, expected) || f.idleWrites != writes {
		t.Fatalf("API idle = %v (%d writes), want %v (%d writes)", f.idle, f.idleWrites, expected, writes)
	}
}
