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
	api.setAutomaticPool(representativeRequest, representativeNumberA)
	for _, scenario := range []struct {
		name, number, config, attributes, alias string
		version                                 int
	}{
		{name: "registry", number: numberA},
		{name: "development", number: numberA, attributes: `,"friendly_name":"기존 별칭"`, alias: "기존 별칭"},
		{name: "representative_v1", number: representativeNumberA, config: `type = "REPRESENTATIVE"`,
			attributes: `,"type":"REPRESENTATIVE","friendly_name":"기존 대표번호"`, alias: "기존 대표번호", version: 1},
		{name: "routing_v2", number: numberA, config: `inbound_routing = { type = "AGENT", target = "agent-existing" }`,
			attributes: `,"type":"DID","inbound_routing":{"type":"AGENT","target":"agent-existing"}`, version: 2},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			tf := base.terraformHarness.workspace(t)
			api.setNumber(scenario.number, scenario.alias)
			if scenario.version == 2 {
				api.setRouting(scenario.number, "agent", "agentId", "agent-existing")
			}
			tf.writeConfig(singleNumberConfig(scenario.config))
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
      "schema_version": %d,
      "attributes": {"account_id":%q,"number":%q%s}
    }]
  }]
}`, scenario.version, testAccountID, scenario.number, scenario.attributes)
			if err := os.WriteFile(filepath.Join(tf.dir, "terraform.tfstate"), []byte(state), 0600); err != nil {
				t.Fatal(err)
			}
			tf.requirePlan(nil)
			tf.mustRun("apply", "-refresh-only", "-input=false", "-auto-approve", "-no-color")
			tf.requirePhoneNumber(phoneNumberAddress, scenario.number, scenario.alias)
			tf.requirePlan(nil)
		})
	}
	api.requireRequests(t, http.MethodPost, numberA, 0)
	api.requireRequests(t, http.MethodPut, numberA, 0)
	api.requireRequests(t, http.MethodDelete, numberA, 0)
}
