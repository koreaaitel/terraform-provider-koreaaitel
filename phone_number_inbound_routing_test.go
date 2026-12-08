package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestPhoneNumberInboundRouting(t *testing.T) {
	const (
		safetyAddress   = "koreaaitel_phone_number.safety"
		tollFreeAddress = "koreaaitel_phone_number.toll_free"
	)
	api, tf := newNumberScenario(t, numberA)
	api.setAutomaticPool(representativeRequest, representativeNumberA)
	api.setAutomaticPool(safetyRequest, safetyNumberA)
	api.setAutomaticPool(tollFreeRequest, tollFreeNumberA)
	config := testProviderConfig + `
resource "koreaaitel_phone_number" "main" {
  friendly_name = "고객센터"
  inbound_routing = { type = "AGENT", target = "agent-one" }
}

resource "koreaaitel_phone_number" "representative" {
  type = "REPRESENTATIVE"
  inbound_routing = { type = "FORWARD", target = koreaaitel_phone_number.main.number }
}

resource "koreaaitel_phone_number" "safety" {
  type = "SAFETY"
  inbound_routing = { type = "FORWARD", target = koreaaitel_phone_number.main.number }
}

resource "koreaaitel_phone_number" "toll_free" {
  type = "TOLL_FREE"
  inbound_routing = { type = "CALLFLOW", target = "flow-one" }
}
`
	tf.writeConfig(config)
	tf.applyPlan(map[string]string{
		phoneNumberAddress:          "create",
		representativeNumberAddress: "create",
		safetyAddress:               "create",
		tollFreeAddress:             "create",
	})
	api.requireRouting(t, numberA, "agent", "agentId", "agent-one")
	api.requireRouting(t, representativeNumberA, "forward", "forwardTo", numberA)
	api.requireRouting(t, safetyNumberA, "forward", "forwardTo", numberA)
	api.requireRequests(t, http.MethodPut, safetyNumberA+"/forwarding", 1)
	api.requireRouting(t, tollFreeNumberA, "callflow", "callFlowId", "flow-one")
	api.requireNumber(t, numberA, "고객센터")
	tf.requireRoutingState(phoneNumberAddress, "AGENT", "agent-one")
	tf.requireRoutingState(representativeNumberAddress, "FORWARD", numberA)
	tf.requireRoutingState(safetyAddress, "FORWARD", numberA)
	tf.requireRoutingState(tollFreeAddress, "CALLFLOW", "flow-one")
	tf.requirePlan(nil)

	api.setRouting(numberA, "agent", "agentId", "console-agent")
	tf.applyPlan(map[string]string{phoneNumberAddress: "update"})
	api.requireRouting(t, numberA, "agent", "agentId", "agent-one")
	tf.requirePlan(nil)

	tf.writeConfig(strings.Replace(config, "  inbound_routing = { type = \"AGENT\", target = \"agent-one\" }\n", "", 1))
	tf.requirePlan(nil)
	api.requireRouting(t, numberA, "agent", "agentId", "agent-one")
	api.requireRequests(t, http.MethodPost, numberA, 1)
	api.requireRequests(t, http.MethodDelete, numberA, 0)
}

func TestPhoneNumberInboundRoutingRecoversAfterIssuance(t *testing.T) {
	api, tf := newNumberScenario(t, numberA, numberB)
	tf.writeConfig(singleNumberConfig(`inbound_routing = { type = "AGENT", target = "agent-one" }`))
	api.respond(http.MethodPut, numberA, numberAPIResponse{status: http.StatusForbidden, body: `{"code":"api_key_scope_denied"}`})
	out, err := tf.apply()
	tf.requireWarning(out, err, "인바운드 착신 설정을 확인하지 못했습니다")
	api.requireNumber(t, numberA, "")
	tf.applyPlan(map[string]string{phoneNumberAddress: "update"})
	api.requireRouting(t, numberA, "agent", "agentId", "agent-one")
	api.requireRequests(t, http.MethodPost, numberA, 1)
	api.requireRequests(t, http.MethodPost, numberB, 0)
	tf.requirePlan(nil)
}

func TestPhoneNumberInboundRoutingRejectsRepresentativeAgent(t *testing.T) {
	api, tf := newNumberScenario(t)
	tf.writeConfig(singleNumberConfig("type = \"REPRESENTATIVE\"\n  inbound_routing = { type = \"AGENT\", target = \"agent-one\" }"))
	out, err := tf.run("plan", "-input=false", "-no-color")
	tf.requireFailure(out, err, "이 번호 유형은 FORWARD 착신을 사용합니다")
	api.requireRequests(t, http.MethodPost, representativeRequest, 0)
}

func TestPhoneNumberInboundRoutingRejectsTollFreeTarget(t *testing.T) {
	api, tf := newNumberScenario(t, numberA)
	tf.writeConfig(singleNumberConfig(fmt.Sprintf(`inbound_routing = { type = "FORWARD", target = %q }`, tollFreeNumberA)))
	out, err := tf.run("plan", "-input=false", "-no-color")
	tf.requireFailure(out, err, "착신 번호 형식이 올바르지 않습니다")
	api.requireRequests(t, http.MethodPost, numberA, 0)
}

func TestPhoneNumberDocumentedRoutingModes(t *testing.T) {
	const tollFreeAddress = "koreaaitel_phone_number.toll_free"

	api, tf := newNumberScenario(t, numberA, numberB)
	api.setAutomaticPool(tollFreeRequest, tollFreeNumberA)
	config := func(route string) string {
		return testProviderConfig + fmt.Sprintf(`
resource "koreaaitel_phone_number" "main" {
  friendly_name = "고객센터"
  %s
}

resource "koreaaitel_phone_number" "toll_free" {
  type = "TOLL_FREE"
  %s
}
`, route, route)
	}
	api.setNumber(numberB, "")
	tf.writeConfig(config(""))
	tf.applyPlan(map[string]string{phoneNumberAddress: "create", tollFreeAddress: "create"})
	for _, tc := range []struct{ mode, field, target string }{
		{"agent", "agentId", "agent-one"},
		{"callflow", "callFlowId", "flow-one"},
		{"forward", "forwardTo", numberB},
		{"sip", "sipEndpointId", "endpoint-one"},
		{"softphone", "sipCredentialId", "credential-one"},
		{"webhook", "webhookUrl", "https://example.com/voice"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			mode := strings.ToUpper(tc.mode)
			route := fmt.Sprintf("inbound_routing = { type = %q, target = %q }", mode, tc.target)
			tf.writeConfig(config(route))
			tf.applyPlan(map[string]string{phoneNumberAddress: "update", tollFreeAddress: "update"})
			api.requireRouting(t, numberA, tc.mode, tc.field, tc.target)
			api.requireRouting(t, tollFreeNumberA, tc.mode, tc.field, tc.target)
			tf.requireRoutingState(phoneNumberAddress, mode, tc.target)
			tf.requireRoutingState(tollFreeAddress, mode, tc.target)
			tf.requirePlan(nil)
		})
	}
	api.requireRequests(t, http.MethodPost, numberA, 1)
	api.requireRequests(t, http.MethodPost, tollFreeRequest, 1)
	api.requireRequests(t, http.MethodDelete, numberA, 0)
	api.requireRequests(t, http.MethodDelete, tollFreeNumberA, 0)

	t.Run("import", func(t *testing.T) {
		imported := tf.terraformHarness.workspace(t)
		imported.writeConfig(config(""))
		imported.mustRun("import", "-input=false", "-no-color", phoneNumberAddress, testAccountID+"/"+numberA)
		imported.mustRun("import", "-input=false", "-no-color", tollFreeAddress, testAccountID+"/"+tollFreeNumberA)
		imported.requireRoutingState(phoneNumberAddress, "WEBHOOK", "https://example.com/voice")
		imported.requireRoutingState(tollFreeAddress, "WEBHOOK", "https://example.com/voice")
		imported.requirePlan(nil)
	})
}

func (w *terraformWorkspace) requireRoutingState(address, mode, target string) {
	w.t.Helper()
	var state struct {
		Values struct {
			RootModule struct {
				Resources []struct {
					Address string
					Values  struct {
						Routing struct{ Type, Target string } `json:"inbound_routing"`
					}
				}
			} `json:"root_module"`
		}
	}
	out := w.mustRun("show", "-json")
	if err := json.Unmarshal([]byte(out), &state); err != nil {
		w.t.Fatalf("decode Terraform state: %v", err)
	}
	for _, resource := range state.Values.RootModule.Resources {
		if resource.Address == address {
			if route := resource.Values.Routing; route.Type != mode || route.Target != target {
				w.t.Fatalf("state for %s routing = %#v, want (%q, %q)", address, route, mode, target)
			}
			return
		}
	}
	w.t.Fatalf("state has no %s", address)
}
