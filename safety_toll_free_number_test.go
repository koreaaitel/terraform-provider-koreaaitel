package main

import (
	"fmt"
	"net/http"
	"testing"
)

const (
	safetyNumberA   = "050499900001"
	tollFreeNumberA = "08099900001"
)

func TestPhoneNumberSafetyAndTollFreeLifecycle(t *testing.T) {
	const safetyAddress = "koreaaitel_phone_number.safety"
	const tollFreeAddress = "koreaaitel_phone_number.toll_free"

	api, tf := newNumberScenario(t)
	api.setAutomaticPool(safetyRequest, safetyNumberA)
	api.setAutomaticPool(tollFreeRequest, tollFreeNumberA)
	tf.useExample("safety-and-toll-free")
	tf.applyPlan(map[string]string{safetyAddress: "create", tollFreeAddress: "create"})
	tf.requirePhoneNumber(safetyAddress, safetyNumberA, "050 안심번호")
	tf.requirePhoneNumber(tollFreeAddress, tollFreeNumberA, "080 고객센터")
	api.requireNumber(t, safetyNumberA, "050 안심번호")
	api.requireNumber(t, tollFreeNumberA, "080 고객센터")
	api.requireRequests(t, http.MethodGet, "available", 0)
	api.requireRequests(t, http.MethodPost, safetyRequest, 1)
	api.requireRequests(t, http.MethodPost, tollFreeRequest, 1)
	tf.requirePlan(nil)

	t.Run("import", func(t *testing.T) {
		imported := tf.terraformHarness.workspace(t)
		imported.useExample("safety-and-toll-free")
		imported.mustRun("import", "-input=false", "-no-color", safetyAddress, testAccountID+"/"+safetyNumberA)
		imported.mustRun("import", "-input=false", "-no-color", tollFreeAddress, testAccountID+"/"+tollFreeNumberA)
		imported.requirePhoneNumber(safetyAddress, safetyNumberA, "050 안심번호")
		imported.requirePhoneNumber(tollFreeAddress, tollFreeNumberA, "080 고객센터")
		imported.requirePlan(nil)
	})

	tf.writeConfig(testProviderConfig + `
resource "koreaaitel_phone_number" "toll_free" {
  type          = "TOLL_FREE"
  friendly_name = ""
}
`)
	tf.applyPlan(map[string]string{safetyAddress: "delete", tollFreeAddress: "update"})
	api.requireReleased(t, safetyNumberA)
	api.requireNumber(t, tollFreeNumberA, "")
	tf.requirePhoneNumber(tollFreeAddress, tollFreeNumberA, "")
	api.requireRequests(t, http.MethodDelete, safetyNumberA, 1)
	api.requireRequests(t, http.MethodDelete, tollFreeNumberA, 0)
	tf.requirePlan(nil)

	tf.mustRun("destroy", "-input=false", "-auto-approve", "-no-color")
	api.requireReleased(t, tollFreeNumberA)
	api.requireRequests(t, http.MethodDelete, tollFreeNumberA, 1)
}

func TestPhoneNumberSafetyAndTollFreeRecovery(t *testing.T) {
	for _, scenario := range []struct {
		kind, target, label, number, alternate string
	}{
		{"SAFETY", safetyRequest, "050 안심번호", "05049900001", safetyNumberA},
		{"TOLL_FREE", tollFreeRequest, "080 수신자부담 번호", "0809990001", tollFreeNumberA},
	} {
		t.Run(scenario.kind, func(t *testing.T) {
			api, tf := newNumberScenario(t)
			api.setAutomaticPool(scenario.target, scenario.number, scenario.alternate)
			tf.writeConfig(singleNumberConfig(fmt.Sprintf("type = %q", scenario.kind)))
			api.respond(http.MethodPost, scenario.target,
				numberAPIResponse{status: http.StatusServiceUnavailable, body: `{"code":"pool_empty"}`},
				numberAPIResponse{status: http.StatusBadGateway, issuedNumber: scenario.number},
			)

			out, err := tf.apply()
			tf.requireFailure(out, err, "발급 가능한 번호가 없습니다")
			tf.requirePlan(map[string]string{phoneNumberAddress: "create"})

			out, err = tf.apply()
			tf.requireWarning(out, err, scenario.label+" 발급 확인 대기")
			out, err = tf.apply()
			tf.requireFailure(out, err, scenario.label+" 발급 결과를 확인해야 합니다")
			api.requireNumber(t, scenario.number, "")
			api.requireReleased(t, scenario.alternate)
			api.requireRequests(t, http.MethodPost, scenario.target, 2)

			tf.mustRun("state", "rm", phoneNumberAddress)
			tf.mustRun("import", "-input=false", "-no-color", phoneNumberAddress, testAccountID+"/"+scenario.number)
			tf.requirePhoneNumber(phoneNumberAddress, scenario.number, "")
			tf.requirePlan(nil)
		})
	}
}
