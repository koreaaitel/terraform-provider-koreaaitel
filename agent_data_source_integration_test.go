package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestAgentDataSource(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "Bearer "+testAPIKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if req.Method != http.MethodGet {
			t.Errorf("unexpected API write: %s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.URL.Path {
		case agentsPath:
			fmt.Fprint(w, `{"data":[
				{"agentId":"agent-support-backup","name":"고객센터 백업"},
				{"agentId":"agent-support","name":"고객센터"},
				{"agentId":"agent-duplicate-1","name":"중복"},
				{"agentId":"agent-duplicate-2","name":"중복"}
			]}`)
		case agentsPath + "/agent-duplicate-2":
			fmt.Fprint(w, `{"agentId":"agent-duplicate-2","name":"중복","instructions":"fixture","greeting":false}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"code":"AGENT_NOT_FOUND"}`)
		}
	}))
	t.Cleanup(server.Close)
	harness := newTerraformHarness(t, server.URL)

	t.Run("name feeds the documented knowledge document", func(t *testing.T) {
		tf := harness.workspace(t)
		doc, err := os.ReadFile("docs/data-sources/agent.md")
		if err != nil {
			t.Fatal(err)
		}
		_, code, found := strings.Cut(string(doc), "```hcl\n")
		example, _, closed := strings.Cut(code, "```")
		if !found || !closed {
			t.Fatal("missing HCL example in the agent data source documentation")
		}
		tf.writeConfig(testProviderConfig + example + `
output "account_id" {
  value = data.koreaaitel_agent.support.account_id
}
`)
		planPath := tf.requirePlan(map[string]string{knowledgeDocumentAddress + "refund": "create"})
		out := tf.mustRun("show", "-json", planPath)
		var plan struct {
			PlannedValues struct {
				Outputs map[string]struct {
					Value string `json:"value"`
				} `json:"outputs"`
				RootModule struct {
					Resources []struct {
						Address string `json:"address"`
						Values  struct {
							AgentID string `json:"agent_id"`
						} `json:"values"`
					} `json:"resources"`
				} `json:"root_module"`
			} `json:"planned_values"`
		}
		if err := json.Unmarshal([]byte(out), &plan); err != nil {
			t.Fatal(err)
		}
		var documentAgentID string
		for _, resource := range plan.PlannedValues.RootModule.Resources {
			if resource.Address == knowledgeDocumentAddress+"refund" {
				documentAgentID = resource.Values.AgentID
				break
			}
		}
		accountID := plan.PlannedValues.Outputs["account_id"].Value
		if documentAgentID != "agent-support" || accountID != testAccountID {
			t.Fatalf("unexpected document target and account ID: %q, %q", documentAgentID, accountID)
		}
	})

	t.Run("ID disambiguates a duplicate name", func(t *testing.T) {
		tf := harness.workspace(t)
		tf.writeConfig(testProviderConfig + `
data "koreaaitel_agent" "selected" {
  agent_id = "agent-duplicate-2"
}

output "name" {
  value = data.koreaaitel_agent.selected.name
}
`)
		tf.mustRun("apply", "-input=false", "-auto-approve", "-no-color")
		if got := strings.TrimSpace(tf.mustRun("output", "-raw", "name")); got != "중복" {
			t.Fatalf("agent name = %q, want %q", got, "중복")
		}
	})

	for _, tc := range []struct {
		name       string
		arguments  string
		diagnostic string
	}{
		{"partial name", "name = \"고객\"", "이름의 에이전트를 찾을 수 없습니다."},
		{"duplicate name", "name = \"중복\"", "이름의 에이전트가 여러 개 있습니다."},
		{"unknown ID", "agent_id = \"agent-missing\"", "에이전트를 찾을 수 없습니다."},
		{"missing selector", "", "name 또는 agent_id 중 하나만 지정하세요."},
		{"conflicting selectors", "name = \"중복\"\nagent_id = \"agent-duplicate-2\"", "name 또는 agent_id 중 하나만 지정하세요."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tf := harness.workspace(t)
			tf.writeConfig(testProviderConfig + "data \"koreaaitel_agent\" \"selected\" {\n" + tc.arguments + "\n}\n")
			out, err := tf.run("plan", "-input=false", "-no-color")
			tf.requireFailure(out, err, tc.diagnostic)
		})
	}
}
