package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestPhoneNumberUpgradeExistingState(t *testing.T) {
	api, base := newNumberScenario(t, numberA)
	for _, scenario := range []struct {
		name, attributes, alias string
	}{
		{"registry", "", ""},
		{"development", `,"friendly_name":"기존 별칭"`, "기존 별칭"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			tf := base.terraformHarness.workspace(t)
			api.setNumber(numberA, scenario.alias)
			tf.writeConfig(singleNumberConfig(""))
			state := fmt.Sprintf(`{
  "version": 4,
  "serial": 1,
  "lineage": "87a11925-0960-4687-a5b8-b52aaf70880b",
  "outputs": {},
  "resources": [{
    "mode": "managed",
    "type": "koreaaitel_phone_number",
    "name": "main",
    "provider": "provider[\"registry.terraform.io/koreaaitel/koreaaitel\"]",
    "instances": [{
      "schema_version": 0,
      "attributes": {"account_id":%q,"number":%q%s}
    }]
  }]
}`, testAccountID, numberA, scenario.attributes)
			if err := os.WriteFile(filepath.Join(tf.dir, "terraform.tfstate"), []byte(state), 0600); err != nil {
				t.Fatal(err)
			}
			tf.requirePlan(nil)
			tf.mustRun("apply", "-refresh-only", "-input=false", "-auto-approve", "-no-color")
			tf.requirePhoneNumber(phoneNumberAddress, numberA, scenario.alias)
			tf.requirePlan(nil)
		})
	}
	api.requireRequests(t, http.MethodPost, numberA, 0)
	api.requireRequests(t, http.MethodPut, numberA, 0)
	api.requireRequests(t, http.MethodDelete, numberA, 0)
}
