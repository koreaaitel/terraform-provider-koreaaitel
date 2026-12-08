package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const phoneNumberAddress = "koreaaitel_phone_number.main"

func TestPhoneNumberDiagnostics(t *testing.T) {
	for _, scenario := range []struct {
		name, method, target, response, guidance string
	}{
		{"identity", http.MethodGet, "available", "본인확인을 마친 계정만 이용할 수 있습니다. 콘솔에서 휴대전화 본인확인을 완료해 주세요.", "계정의 본인확인이 필요합니다"},
		{"credentials", http.MethodGet, "available", "접근 권한 없음", "계정 ID와 API 키가 같은 계정의 값인지"},
		{"unknown", http.MethodGet, "available", "알 수 없는 내부 응답 " + testAPIKey, "콘솔에서 계정 상태와 API 키 권한을 확인하세요"},
		{"subscription", http.MethodPost, numberA, "활성 구독이 없습니다", "활성 구독이 없습니다"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			api, tf := newNumberScenario(t, numberA)
			tf.useExample("phone-number")
			api.respond(scenario.method, scenario.target, numberAPIResponse{
				status: http.StatusForbidden,
				body:   fmt.Sprintf(`{"error":%q}`, scenario.response),
			})
			out, err := tf.apply()
			tf.requireFailure(out, err, scenario.guidance)
			hasBillingLink := strings.Contains(out, "https://platform.koreaaitel.com/settings/billing")
			if strings.Contains(out, testAPIKey) || hasBillingLink != (scenario.name == "subscription") {
				t.Fatalf("unexpected diagnostic output:\n%s", out)
			}
			api.requireReleased(t, numberA)
		})
	}
}

func TestPhoneNumberAllocationRecovery(t *testing.T) {
	t.Run("lost_success_requires_import", func(t *testing.T) {
		api, tf := newNumberScenario(t, numberA, numberB)
		tf.useExample("phone-number")
		api.respond(http.MethodPost, numberA, numberAPIResponse{status: http.StatusBadGateway, issuedNumber: numberA})

		out, err := tf.apply()
		tf.requireWarning(out, err, "070 번호 발급 확인 대기")
		out, err = tf.destroy()
		tf.requireFailure(out, err, "발급 확인 대기 중에는 번호를 반납할 수 없습니다")
		out, err = tf.apply()
		tf.requireFailure(out, err, "번호가 이미 이 계정에 있습니다")

		tf.mustRun("state", "rm", phoneNumberAddress)
		tf.mustRun("import", "-input=false", "-no-color", phoneNumberAddress, testAccountID+"/"+numberA)
		tf.requirePhoneNumber(phoneNumberAddress, numberA, "")
		tf.mustRun("destroy", "-input=false", "-auto-approve", "-no-color")
		api.requireReleased(t, numberA)
		api.requireRequests(t, http.MethodPost, numberA, 1)
		api.requireRequests(t, http.MethodPost, numberB, 0)
		api.requireRequests(t, http.MethodDelete, numberA, 1)
	})

	t.Run("retry_reuses_candidate_with_settings", func(t *testing.T) {
		api, tf := newNumberScenario(t, numberA, numberB)
		tf.writeConfig(singleNumberConfig("friendly_name = \"재시도 번호\"\nreject_caller_id_restricted = true"))
		unavailable := numberAPIResponse{status: http.StatusBadGateway}
		api.respond(http.MethodPost, numberA, unavailable, unavailable)

		out, err := tf.apply()
		tf.requireWarning(out, err, "070 번호 발급 확인 대기")
		tf.mustRun("apply", "-input=false", "-auto-approve", "-no-color")
		tf.requirePhoneNumber(phoneNumberAddress, numberA, "재시도 번호")
		tf.requirePlan(nil)
		api.requireNumber(t, numberA, "재시도 번호")
		opts := testNumberOptions{RecordingEnabled: true, RejectCallerIDRestricted: true}
		api.requireOptions(t, numberA, opts)
		tf.requireNumberOptions(opts)
		api.requireRequests(t, http.MethodPost, numberA, 3)
		api.requireRequests(t, http.MethodPost, numberB, 0)
		api.requireRequests(t, http.MethodPut, numberA, 2)
	})

	t.Run("mismatched_response_requires_review", func(t *testing.T) {
		api, tf := newNumberScenario(t, numberA, numberB)
		tf.useExample("phone-number")
		api.respond(http.MethodPost, numberA, numberAPIResponse{
			status: http.StatusCreated, body: fmt.Sprintf(`{"number":%q}`, numberB), issuedNumber: numberB,
		})

		out, err := tf.apply()
		tf.requireWarning(out, err, "번호와 다른 결과를 보냈습니다")
		out, err = tf.apply()
		tf.requireFailure(out, err, "발급 응답이 요청과 일치하지 않았습니다")
		api.requireNumber(t, numberB, "")
		api.requireReleased(t, numberA)
		api.requireRequests(t, http.MethodPost, numberA, 1)
		api.requireRequests(t, http.MethodPost, numberB, 0)
	})
}

func TestPhoneNumberRelease(t *testing.T) {
	t.Run("rejected_release_keeps_state_for_retry", func(t *testing.T) {
		api, tf := newNumberScenario(t, numberA)
		tf.useExample("phone-number")
		tf.applyPlan(map[string]string{phoneNumberAddress: "create"})
		api.respond(http.MethodDelete, numberA, numberAPIResponse{
			status: http.StatusConflict, body: `{"error":"이 번호는 반납할 수 없습니다"}`,
		})

		out, err := tf.destroy()
		tf.requireFailure(out, err, "070 번호를 반납하지 못했습니다")
		tf.requirePhoneNumber(phoneNumberAddress, numberA, "")
		api.requireNumber(t, numberA, "")

		tf.mustRun("destroy", "-input=false", "-auto-approve", "-no-color")
		tf.requirePlan(map[string]string{phoneNumberAddress: "create"})
		api.requireReleased(t, numberA)
		api.requireRequests(t, http.MethodDelete, numberA, 2)
	})

	t.Run("removed_keeps_number", func(t *testing.T) {
		api, tf := newNumberScenario(t, numberA)
		tf.writeConfig(singleNumberConfig(`friendly_name = "고객센터"`))
		tf.applyPlan(map[string]string{phoneNumberAddress: "create"})
		tf.writeConfig(testProviderConfig + `
removed {
  from = koreaaitel_phone_number.main

  lifecycle {
    destroy = false
  }
}
`)
		tf.applyPlan(map[string]string{phoneNumberAddress: "forget"})
		api.requireNumber(t, numberA, "고객센터")
		api.requireRequests(t, http.MethodDelete, numberA, 0)
		out := tf.mustRun("state", "list")
		if strings.TrimSpace(out) != "" {
			t.Fatalf("expected the retained number to be removed from Terraform state: %s", out)
		}
		tf.requirePlan(nil)
	})

	t.Run("already_released_removes_state", func(t *testing.T) {
		api, tf := newNumberScenario(t, numberA)
		tf.useExample("phone-number")
		tf.applyPlan(map[string]string{phoneNumberAddress: "create"})
		api.removeNumber(numberA)

		out, err := tf.destroy("-refresh=false")
		if err != nil {
			t.Fatalf("destroy previously released number: %v\n%s", err, out)
		}
		tf.requirePlan(map[string]string{phoneNumberAddress: "create"})
		api.requireRequests(t, http.MethodDelete, numberA, 1)
	})
}

func TestPhoneNumberMultipleResources(t *testing.T) {
	const numberD = "07099990004"
	api, tf := newNumberScenario(t, numberA, numberB, numberC, numberD)
	tf.useExample("multiple-phone-numbers")
	// Simulate a stale candidate list even after another operation has claimed a number.
	api.setCandidates(numberA, numberB, numberC)
	const (
		billing = `koreaaitel_phone_number.lines["billing"]`
		ops     = `koreaaitel_phone_number.lines["ops"]`
		sales   = `koreaaitel_phone_number.lines["sales"]`
		support = `koreaaitel_phone_number.lines["support"]`
	)
	tf.applyPlan(map[string]string{billing: "create", sales: "create", support: "create"})
	var numbers map[string]string
	out := tf.mustRun("output", "-json", "phone_numbers")
	if err := json.Unmarshal([]byte(out), &numbers); err != nil || len(numbers) != 3 ||
		numbers["sales"] == "" || numbers["support"] == "" || numbers["billing"] == "" ||
		numbers["sales"] == numbers["support"] || numbers["sales"] == numbers["billing"] || numbers["support"] == numbers["billing"] {
		t.Fatalf("expected three distinct Terraform output numbers: %v\n%s", err, out)
	}

	// Apply a creation, alias update, and release together while preserving support.
	api.setNumber(numbers["support"], "콘솔 지원팀")
	api.setCandidates(numberD)
	tf.writeConfig(multipleNumberConfig(`{ ops = "운영팀", sales = "영업팀", support = null }`))
	tf.applyPlan(map[string]string{ops: "create", sales: "update", billing: "delete"})
	tf.requirePhoneNumber(ops, numberD, "운영팀")
	tf.requirePhoneNumber(sales, numbers["sales"], "영업팀")
	tf.requirePhoneNumber(support, numbers["support"], "콘솔 지원팀")
	api.requireReleased(t, numbers["billing"])
	api.requireNumber(t, numberD, "운영팀")
	api.requireNumber(t, numbers["sales"], "영업팀")
	api.requireNumber(t, numbers["support"], "콘솔 지원팀")
	api.requireRequests(t, http.MethodPut, numbers["sales"], 1)
	api.requireRequests(t, http.MethodPut, numbers["support"], 0)
	api.requireRequests(t, http.MethodDelete, numbers["billing"], 1)
	tf.requirePlan(nil)

	tf.writeConfig(multipleNumberConfig(`{}`))
	tf.applyPlan(map[string]string{ops: "delete", sales: "delete", support: "delete"})
	numbers["ops"] = numberD
	tf.requirePlan(nil)
	for _, number := range numbers {
		api.requireReleased(t, number)
		api.requireRequests(t, http.MethodDelete, number, 1)
	}
}

const testProviderConfig = `terraform {
  required_providers {
    koreaaitel = {
      source = "koreaaitel/koreaaitel"
    }
  }
}
`

func singleNumberConfig(attributes string) string {
	return testProviderConfig + fmt.Sprintf(`
resource "koreaaitel_phone_number" "main" {
  %s
}
`, attributes)
}

func multipleNumberConfig(lines string) string {
	return testProviderConfig + fmt.Sprintf(`
resource "koreaaitel_phone_number" "lines" {
  for_each      = %s
  friendly_name = each.value
}

output "phone_numbers" {
  value = { for name, line in koreaaitel_phone_number.lines : name => line.number }
}
`, lines)
}

func (w *terraformWorkspace) requirePhoneNumber(address, number, name string) {
	w.t.Helper()
	out := w.mustRun("show", "-json")
	var state struct {
		Values struct {
			Root struct {
				Resources []struct {
					Address string
					Values  struct {
						Number       string `json:"number"`
						FriendlyName string `json:"friendly_name"`
						Type         string `json:"type"`
					}
				}
			} `json:"root_module"`
		}
	}
	if err := json.Unmarshal([]byte(out), &state); err != nil {
		w.t.Fatalf("decode Terraform state: %v\n%s", err, out)
	}
	var wantType string
	switch {
	case strings.HasPrefix(number, "070"):
		wantType = "DID"
	case strings.HasPrefix(number, "050"):
		wantType = "SAFETY"
	case strings.HasPrefix(number, "080"):
		wantType = "TOLL_FREE"
	default:
		wantType = "REPRESENTATIVE"
	}
	for _, resource := range state.Values.Root.Resources {
		if resource.Address == address {
			if resource.Values.Number != number || resource.Values.FriendlyName != name || resource.Values.Type != wantType {
				w.t.Fatalf("state for %s = (%q, %q, %q), want (%q, %q, %q)",
					address, resource.Values.Number, resource.Values.FriendlyName, resource.Values.Type, number, name, wantType)
			}
			return
		}
	}
	w.t.Fatalf("state has no %s", address)
}
