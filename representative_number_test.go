package main

import (
	"fmt"
	"net/http"
	"testing"
)

const (
	representativeNumberAddress = "koreaaitel_phone_number.representative"
	representativeNumberA       = "15880001"
	representativeNumberB       = "18770002"
)

func TestPhoneNumberRepresentativeLifecycle(t *testing.T) {
	api, tf := newNumberScenario(t, numberA)
	api.setAutomaticPool(representativeRequest, representativeNumberA)
	tf.useExample("representative-number")
	tf.applyPlan(map[string]string{representativeNumberAddress: "create"})
	tf.requirePhoneNumber(representativeNumberAddress, representativeNumberA, "")
	api.requireNumber(t, representativeNumberA, "")
	api.requireRequests(t, http.MethodGet, "available", 0)

	// Both number types can be managed together without changing the assigned representative number.
	tf.writeConfig(representativeConfig(`friendly_name = "전국 고객센터"`) +
		`resource "koreaaitel_phone_number" "main" {}`)
	tf.applyPlan(map[string]string{phoneNumberAddress: "create", representativeNumberAddress: "update"})
	tf.requirePhoneNumber(representativeNumberAddress, representativeNumberA, "전국 고객센터")
	tf.requirePhoneNumber(phoneNumberAddress, numberA, "")
	api.requireNumber(t, representativeNumberA, "전국 고객센터")
	api.requireRequests(t, http.MethodPost, representativeRequest, 1)
	api.requireRequests(t, http.MethodPost, numberA, 1)
	tf.requirePlan(nil)

	tf.writeConfig(singleNumberConfig(""))
	tf.applyPlan(map[string]string{representativeNumberAddress: "delete"})
	api.requireReleased(t, representativeNumberA)
	api.requireNumber(t, numberA, "")
	api.requireRequests(t, http.MethodDelete, representativeNumberA, 1)
	api.requireRequests(t, http.MethodDelete, numberA, 0)
	tf.requirePhoneNumber(phoneNumberAddress, numberA, "")
	tf.requirePlan(nil)
}

func TestPhoneNumberRepresentativeAllocationRecovery(t *testing.T) {
	for _, scenario := range []struct {
		name     string
		response numberAPIResponse
	}{
		{"lost_success", numberAPIResponse{status: http.StatusBadGateway, issuedNumber: representativeNumberA}},
		{"unrecognized_response", numberAPIResponse{
			status:       http.StatusCreated,
			body:         fmt.Sprintf(`{"number":%q,"numberType":"did"}`, representativeNumberA),
			issuedNumber: representativeNumberA,
		}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			api, tf := newNumberScenario(t)
			api.setAutomaticPool(representativeRequest, representativeNumberA, representativeNumberB)
			tf.writeConfig(representativeConfig(`friendly_name = "고객센터"`))
			api.respond(http.MethodPost, representativeRequest, scenario.response)

			out, err := tf.apply()
			tf.requireWarning(out, err, "대표번호 발급 확인 대기")

			out, err = tf.apply()
			tf.requireFailure(out, err, "대표번호 발급 결과를 확인해야 합니다")
			out, err = tf.destroy()
			tf.requireFailure(out, err, "발급 확인 대기 중에는 번호를 반납할 수 없습니다")

			api.requireNumber(t, representativeNumberA, "")
			api.requireReleased(t, representativeNumberB)
			api.requireRequests(t, http.MethodPost, representativeRequest, 1)
			api.requireRequests(t, http.MethodDelete, representativeNumberA, 0)

			tf.mustRun("state", "rm", representativeNumberAddress)
			tf.mustRun("import", "-input=false", "-no-color", representativeNumberAddress, testAccountID+"/"+representativeNumberA)
			tf.requirePhoneNumber(representativeNumberAddress, representativeNumberA, "")
			tf.applyPlan(map[string]string{representativeNumberAddress: "update"})
			api.requireNumber(t, representativeNumberA, "고객센터")
			tf.requirePlan(nil)
			api.requireRequests(t, http.MethodPost, representativeRequest, 1)
		})
	}
}

func TestPhoneNumberRepresentativeDiagnostics(t *testing.T) {
	for _, scenario := range []struct {
		name, response, guidance string
		status                   int
	}{
		{"plan", "대표번호 부가서비스가 활성화되어 있지 않습니다 — 개인·비즈니스 플랜에서 발급할 수 있습니다", "콘솔에서 이용 중인 요금제와 예약된 변경 사항을 확인하세요", http.StatusPaymentRequired},
		{"pool", "대표번호 풀이 비어있습니다", "발급 가능한 대표번호가 없습니다", http.StatusConflict},
		{"business", "법인 인증 정보가 없습니다", "계정의 사업자 인증이 필요합니다", http.StatusConflict},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			api, tf := newNumberScenario(t)
			tf.writeConfig(representativeConfig(""))
			api.respond(http.MethodPost, representativeRequest, numberAPIResponse{
				status: scenario.status, body: fmt.Sprintf(`{"error":%q}`, scenario.response),
			})
			out, err := tf.apply()
			tf.requireFailure(out, err, scenario.guidance)
			tf.requirePlan(map[string]string{representativeNumberAddress: "create"})
			api.requireRequests(t, http.MethodPost, representativeRequest, 1)
		})
	}
}

func TestPhoneNumberRepresentativeImportRejectsOtherTypes(t *testing.T) {
	api, tf := newNumberScenario(t, numberA)
	api.setNumber(numberA, "")
	api.setNumber(representativeNumberA, "")
	tf.writeConfig(representativeConfig(""))

	out, err := tf.run("import", "-input=false", "-no-color", representativeNumberAddress, testAccountID+"/"+representativeNumberA)
	tf.requireFailure(out, err, "조회한 번호의 유형이 REPRESENTATIVE와 일치하지 않습니다")
	tf.requirePlan(map[string]string{representativeNumberAddress: "create"})
	api.requireRequests(t, http.MethodPost, representativeRequest, 0)
}

func representativeConfig(attributes string) string {
	return testProviderConfig + fmt.Sprintf(`
resource "koreaaitel_phone_number" "representative" {
  type = "REPRESENTATIVE"
  %s
}
`, attributes)
}

func TestPhoneNumberTypeChange(t *testing.T) {
	api, tf := newNumberScenario(t, numberA)
	api.setAutomaticPool(representativeRequest, representativeNumberA)
	tf.writeConfig(singleNumberConfig(`type = "MOBILE"`))
	out, err := tf.run("plan", "-input=false", "-no-color")
	tf.requireFailure(out, err, "번호 유형이 올바르지 않습니다")
	api.requireRequests(t, http.MethodPost, numberA, 0)
	api.requireRequests(t, http.MethodPost, representativeRequest, 0)

	tf.writeConfig(singleNumberConfig(`friendly_name = "기존 070"`))
	tf.applyPlan(map[string]string{phoneNumberAddress: "create"})
	tf.requirePhoneNumber(phoneNumberAddress, numberA, "기존 070")

	// Declaring the existing default explicitly is a no-op.
	tf.writeConfig(singleNumberConfig("type = \"DID\"\n  friendly_name = \"기존 070\""))
	tf.requirePlan(nil)

	tf.writeConfig(singleNumberConfig(`type = "REPRESENTATIVE"`))
	tf.applyPlan(map[string]string{phoneNumberAddress: "delete,create"})
	tf.requirePhoneNumber(phoneNumberAddress, representativeNumberA, "")
	tf.requirePlan(nil)
	api.requireReleased(t, numberA)
	api.requireNumber(t, representativeNumberA, "")
	api.requireRequests(t, http.MethodDelete, numberA, 1)
	api.requireRequests(t, http.MethodPost, representativeRequest, 1)
}
