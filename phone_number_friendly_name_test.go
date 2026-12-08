package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestPhoneNumberFriendlyName(t *testing.T) {
	t.Run("validation", func(t *testing.T) {
		api, tf := newNumberScenario(t, numberA)
		for _, scenario := range []struct{ name, input string }{
			{"more_than_50_characters", strings.Repeat("가", 51)},
			{"embedded_newline", "고객\n센터"},
			{"bidirectional_control", "고객\u202E센터"},
		} {
			t.Run(scenario.name, func(t *testing.T) {
				tf.writeConfig(singleNumberConfig(fmt.Sprintf("friendly_name = %q", scenario.input)))
				out, err := tf.run("plan", "-input=false", "-no-color")
				tf.requireFailure(out, err, "번호 별칭이 올바르지 않습니다")
			})
		}
		api.requireRequests(t, http.MethodGet, "available", 0)
		api.requireRequests(t, http.MethodPost, numberA, 0)
		tf.writeConfig(singleNumberConfig(fmt.Sprintf("friendly_name = %q", strings.Repeat("가", 50))))
		tf.requirePlan(map[string]string{phoneNumberAddress: "create"})
	})

	t.Run("create_rename_clear", func(t *testing.T) {
		api, tf := newNumberScenario(t, numberA)
		tf.writeConfig(singleNumberConfig(`friendly_name = "  고객센터  "`))
		tf.applyPlan(map[string]string{phoneNumberAddress: "create"})
		api.requireNumber(t, numberA, "고객센터")
		tf.requirePhoneNumber(phoneNumberAddress, numberA, "  고객센터  ")
		tf.requirePlan(nil)

		tf.writeConfig(singleNumberConfig(`friendly_name = "배송팀"`))
		tf.applyPlan(map[string]string{phoneNumberAddress: "update"})
		api.requireNumber(t, numberA, "배송팀")
		tf.requirePhoneNumber(phoneNumberAddress, numberA, "배송팀")

		tf.writeConfig(singleNumberConfig(`friendly_name = ""`))
		tf.applyPlan(map[string]string{phoneNumberAddress: "update"})
		api.requireNumber(t, numberA, "")
		tf.requirePhoneNumber(phoneNumberAddress, numberA, "")
		tf.requirePlan(nil)
		api.requireRequests(t, http.MethodPost, numberA, 1)
		api.requireRequests(t, http.MethodPut, numberA, 3)
		api.requireRequests(t, http.MethodDelete, numberA, 0)
	})

	t.Run("initial_alias_failure_retries_same_number", func(t *testing.T) {
		api, tf := newNumberScenario(t, numberA, numberB)
		tf.writeConfig(singleNumberConfig(`friendly_name = "고객센터"`))
		api.respond(http.MethodPut, numberA, deniedAliasUpdate)

		out, err := tf.apply()
		tf.requireWarning(out, err, "번호 별칭 적용을 확인하지 못했습니다")
		api.requireNumber(t, numberA, "")

		tf.applyPlan(map[string]string{phoneNumberAddress: "update"})
		api.requireNumber(t, numberA, "고객센터")
		tf.requirePhoneNumber(phoneNumberAddress, numberA, "고객센터")
		tf.requirePlan(nil)
		api.requireRequests(t, http.MethodPost, numberA, 1)
		api.requireRequests(t, http.MethodPost, numberB, 0)
		api.requireRequests(t, http.MethodPut, numberA, 2)
		api.requireRequests(t, http.MethodDelete, numberA, 0)
	})

	t.Run("update_failure_keeps_existing_alias", func(t *testing.T) {
		api, tf := newNumberScenario(t, numberA)
		tf.writeConfig(singleNumberConfig(`friendly_name = "고객센터"`))
		tf.applyPlan(map[string]string{phoneNumberAddress: "create"})
		tf.writeConfig(singleNumberConfig(`friendly_name = "배송팀"`))
		api.respond(http.MethodPut, numberA, deniedAliasUpdate)

		out, err := tf.apply()
		tf.requireFailure(out, err, "번호 별칭을 수정하지 못했습니다")
		api.requireNumber(t, numberA, "고객센터")
		tf.requirePhoneNumber(phoneNumberAddress, numberA, "고객센터")

		tf.applyPlan(map[string]string{phoneNumberAddress: "update"})
		api.requireNumber(t, numberA, "배송팀")
		tf.requirePhoneNumber(phoneNumberAddress, numberA, "배송팀")
		tf.requirePlan(nil)
	})

	t.Run("console_change_and_omitted_alias", func(t *testing.T) {
		api, tf := newNumberScenario(t, numberA)
		tf.writeConfig(singleNumberConfig(`friendly_name = "관리 이름"`))
		tf.applyPlan(map[string]string{phoneNumberAddress: "create"})

		api.setNumber(numberA, "콘솔에서 변경")
		tf.applyPlan(map[string]string{phoneNumberAddress: "update"})
		api.requireNumber(t, numberA, "관리 이름")

		api.setNumber(numberA, "콘솔에서 관리")
		tf.writeConfig(singleNumberConfig(""))
		tf.requirePlan(nil)
		tf.mustRun("apply", "-refresh-only", "-input=false", "-auto-approve", "-no-color")
		api.requireNumber(t, numberA, "콘솔에서 관리")
		tf.requirePhoneNumber(phoneNumberAddress, numberA, "콘솔에서 관리")
		api.requireRequests(t, http.MethodPut, numberA, 2)
	})

	t.Run("import_with_alias", func(t *testing.T) {
		api, tf := newNumberScenario(t, numberA)
		api.setNumber(numberA, "기존 번호")
		tf.writeConfig(singleNumberConfig(""))
		tf.mustRun("import", "-input=false", "-no-color", phoneNumberAddress, testAccountID+"/"+numberA)
		tf.requirePhoneNumber(phoneNumberAddress, numberA, "기존 번호")
		tf.requirePlan(nil)

		tf.writeConfig(singleNumberConfig(`friendly_name = ""`))
		tf.applyPlan(map[string]string{phoneNumberAddress: "update"})
		api.requireNumber(t, numberA, "")
		tf.requirePlan(nil)
		api.requireRequests(t, http.MethodPost, numberA, 0)
	})
}

var deniedAliasUpdate = numberAPIResponse{
	status: http.StatusForbidden,
	body:   `{"code":"api_key_scope_denied"}`,
}
