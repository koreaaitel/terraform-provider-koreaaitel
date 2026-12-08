package main

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestPhoneNumberOptions(t *testing.T) {
	api, tf := newNumberScenario(t, numberA)
	tf.writeConfig(singleNumberConfig(`
  friendly_name = "고객센터"
  inbound_routing = { type = "AGENT", target = "agent-one" }
  recording_enabled = false
  reject_caller_id_restricted = true
`))
	tf.applyPlan(map[string]string{phoneNumberAddress: "create"})
	configured := testNumberOptions{RecordingEnabled: false, RejectCallerIDRestricted: true}
	api.requireOptions(t, numberA, configured)
	tf.requireNumberOptions(configured)
	tf.requirePlan(nil)

	// 생략한 옵션은 콘솔에서 바꾼 뒤에도 Terraform이 덮어쓰지 않는다.
	api.setOptions(numberA, testNumberOptions{RecordingEnabled: true, RejectCallerIDRestricted: true})
	tf.writeConfig(singleNumberConfig("reject_caller_id_restricted = false"))
	tf.applyPlan(map[string]string{phoneNumberAddress: "update"})
	configured = testNumberOptions{RecordingEnabled: true, RejectCallerIDRestricted: false}
	api.requireOptions(t, numberA, configured)
	tf.requireNumberOptions(configured)

	// 명시한 옵션이 바뀌면 현재 번호에서 복구하고 나머지 설정을 유지한다.
	api.setOptions(numberA, testNumberOptions{RecordingEnabled: false, RejectCallerIDRestricted: true})
	tf.applyPlan(map[string]string{phoneNumberAddress: "update"})
	configured.RecordingEnabled = false
	api.requireOptions(t, numberA, configured)
	tf.requireNumberOptions(configured)
	api.requireRouting(t, numberA, "agent", "agentId", "agent-one")
	tf.requirePhoneNumber(phoneNumberAddress, numberA, "고객센터")
	tf.requirePlan(nil)
	api.requireRequests(t, http.MethodPost, numberA, 1)
	api.requireRequests(t, http.MethodPut, numberA, 5) // 착신, 별칭, 통화 설정 3회
	api.requireRequests(t, http.MethodDelete, numberA, 0)
}

func TestPhoneNumberOptionsRetriesAfterIssuance(t *testing.T) {
	api, tf := newNumberScenario(t, numberA, numberB)
	tf.writeConfig(singleNumberConfig("recording_enabled = false"))
	api.respond(http.MethodPut, numberA, numberAPIResponse{
		status: http.StatusForbidden, body: `{"code":"api_key_recording_settings_restricted"}`,
	})
	out, err := tf.apply()
	tf.requireWarning(out, err, "발신번호 범위를 지정한 API 키로는")
	api.requireOptions(t, numberA, testNumberOptions{RecordingEnabled: true})

	tf.applyPlan(map[string]string{phoneNumberAddress: "update"})
	api.requireOptions(t, numberA, testNumberOptions{})
	tf.requireNumberOptions(testNumberOptions{})
	tf.requirePlan(nil)
	api.requireRequests(t, http.MethodPost, numberA, 1)
	api.requireRequests(t, http.MethodPost, numberB, 0)
	api.requireRequests(t, http.MethodDelete, numberA, 0)
}

func (w *terraformWorkspace) requireNumberOptions(want testNumberOptions) {
	w.t.Helper()
	out := w.mustRun("show", "-json")
	var state struct {
		Values struct {
			Root struct {
				Resources []struct {
					Address string
					Values  struct {
						RecordingEnabled         *bool `json:"recording_enabled"`
						RejectCallerIDRestricted *bool `json:"reject_caller_id_restricted"`
					}
				}
			} `json:"root_module"`
		}
	}
	if err := json.Unmarshal([]byte(out), &state); err != nil {
		w.t.Fatalf("decode Terraform state: %v\n%s", err, out)
	}
	for _, r := range state.Values.Root.Resources {
		if r.Address == phoneNumberAddress {
			recording, reject := r.Values.RecordingEnabled, r.Values.RejectCallerIDRestricted
			if recording != nil && *recording == want.RecordingEnabled &&
				reject != nil && *reject == want.RejectCallerIDRestricted {
				return
			}
			break
		}
	}
	w.t.Fatalf("expected options %+v for %s:\n%s", want, phoneNumberAddress, out)
}
