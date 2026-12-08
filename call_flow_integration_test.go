package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const (
	callFlowsPath   = "/v1/accounts/" + testAccountID + "/call-flows"
	testCallFlowID  = "flow-support"
	callFlowAddress = "koreaaitel_call_flow.support"
	callFlowPhone   = `
resource "koreaaitel_phone_number" "main" {
  inbound_routing = {
    type   = "CALLFLOW"
    target = koreaaitel_call_flow.support.call_flow_id
  }
}
`
	callFlowGraph = `{"version":1,"start":"ask","nodes":{"ask":{"type":"menu","prompt":"안내입니다.","branches":{"1":"end"},"invalidNext":null,"timeoutNext":null},"end":{"type":"hangup"}}}`
)

func callFlowConfig(name, graph string) string {
	return testProviderConfig + fmt.Sprintf(`
resource "koreaaitel_call_flow" "support" {
  name  = %q
  graph = %q
}
`, name, graph)
}

func TestCallFlowLifecycle(t *testing.T) {
	api, tf := newCallFlowScenario(t, false)
	tf.writeConfig(callFlowConfig("  고객센터  ", callFlowGraph) + callFlowPhone)
	tf.applyPlan(map[string]string{callFlowAddress: "create", phoneNumberAddress: "create"})
	api.numbers.requireRouting(t, numberA, "callflow", "callFlowId", testCallFlowID)
	tf.requireRoutingState(phoneNumberAddress, "CALLFLOW", testCallFlowID)
	tf.requirePlan(nil)

	tf.writeConfig(callFlowConfig("고객 지원", callFlowGraph) + callFlowPhone)
	tf.applyPlan(map[string]string{callFlowAddress: "update"})
	api.requirePatches(t, 1, 0)

	// An out-of-band change to a defaulted field must still be visible to Terraform.
	api.mu.Lock()
	api.graph = json.RawMessage(strings.Replace(string(api.graph), `"timeoutSec":5`, `"timeoutSec":12`, 1))
	api.mu.Unlock()
	tf.applyPlan(map[string]string{callFlowAddress: "update"})
	api.requirePatches(t, 2, 1)

	changed := strings.Replace(callFlowGraph, "안내입니다.", "새 안내입니다.", 1)
	tf.writeConfig(callFlowConfig("고객 지원", changed) + callFlowPhone)
	tf.applyPlan(map[string]string{callFlowAddress: "update"})
	api.requirePatches(t, 3, 2)
	tf.requireRoutingState(phoneNumberAddress, "CALLFLOW", testCallFlowID)
	tf.requirePlan(nil)

	api.mu.Lock()
	savedGraph := string(api.graph)
	api.mu.Unlock()
	imported := tf.terraformHarness.workspace(t)
	imported.writeConfig(callFlowConfig("고객 지원", savedGraph))
	imported.mustRun("import", "-input=false", "-no-color", callFlowAddress, testAccountID+"/"+testCallFlowID)
	imported.requirePlan(nil)
	out, err := imported.destroy()
	imported.requireFailure(out, err, "이 콜 플로우를 사용하는 번호 또는 진행 중인 배치가 있습니다.")

	tf.writeConfig(testProviderConfig)
	tf.applyPlan(map[string]string{callFlowAddress: "delete", phoneNumberAddress: "delete"})
	api.numbers.requireReleased(t, numberA)
	imported.writeConfig(testProviderConfig)
	imported.requirePlan(nil)
}

func TestCallFlowGraphValidation(t *testing.T) {
	_, tf := newCallFlowScenario(t, false)
	missing := strings.Replace(callFlowGraph, `"start":"ask"`, `"start":"missing"`, 1)
	tf.writeConfig(callFlowConfig("고객 지원", missing))
	out, err := tf.run("plan", "-input=false", "-no-color")
	tf.requireFailure(out, err, "start가 가리키는 블록 ID를 nodes에 선언하세요.")

	typo := strings.Replace(callFlowGraph, `"prompt"`, `"timeoutSecs":5,"prompt"`, 1)
	tf.writeConfig(callFlowConfig("고객 지원", typo))
	out, err = tf.apply()
	tf.requireFailure(out, err, "nodes.ask.timeoutSecs — 알 수 없는 필드입니다.")
}

func TestCallFlowFileExample(t *testing.T) {
	api, tf := newCallFlowScenario(t, false)
	tf.useExample("call-flow")
	graph, err := os.ReadFile(filepath.Join("examples", "call-flow", "call-flow.json"))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(tf.dir, "call-flow.json")
	if err := os.WriteFile(file, graph, 0600); err != nil {
		t.Fatal(err)
	}
	tf.applyPlan(map[string]string{callFlowAddress: "create"})
	tf.requirePlan(nil)

	modified := bytes.Replace(graph, []byte("평일 오전 9시"), []byte("평일 오전 10시"), 1)
	if err := os.WriteFile(file, modified, 0600); err != nil {
		t.Fatal(err)
	}
	tf.applyPlan(map[string]string{callFlowAddress: "update"})
	api.requirePatches(t, 1, 1)
	tf.requirePlan(nil)

	var compact bytes.Buffer
	if err := json.Compact(&compact, modified); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, compact.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	tf.applyPlan(map[string]string{callFlowAddress: "update"})
	api.requirePatches(t, 1, 1)
	tf.requirePlan(nil)
	tf.mustRun("destroy", "-input=false", "-auto-approve", "-no-color")
}

func TestCallFlowUnconfirmedCreationPreventsDuplicates(t *testing.T) {
	api, tf := newCallFlowScenario(t, true)
	tf.writeConfig(callFlowConfig("고객 지원", callFlowGraph) + callFlowPhone)
	out, err := tf.apply()
	tf.requireFailure(out, err, "착신 대상을 확인할 수 없습니다")
	if !strings.Contains(out, "콜 플로우 생성 확인 대기") {
		t.Fatalf("missing pending creation warning:\n%s", out)
	}
	out, err = tf.apply()
	tf.requireFailure(out, err, "콜 플로우 생성 결과를 확인해야 합니다")
	api.numbers.requireRequests(t, http.MethodPost, numberA, 0)
	api.mu.Lock()
	defer api.mu.Unlock()
	if api.creates != 1 {
		t.Fatalf("expected a single API creation, got %d attempts", api.creates)
	}
}

type callFlowAPIFixture struct {
	mu                 sync.Mutex
	numbers            *numberAPIFixture
	name               string
	graph              json.RawMessage
	creates            int
	patches            int
	graphPatches       int
	loseCreateResponse bool
}

func newCallFlowScenario(t *testing.T, loseCreateResponse bool) (*callFlowAPIFixture, *terraformWorkspace) {
	t.Helper()
	api := &callFlowAPIFixture{numbers: newNumberAPIFixture(numberA), loseCreateResponse: loseCreateResponse}
	server := httptest.NewServer(http.HandlerFunc(api.serveHTTP))
	t.Cleanup(server.Close)
	return api, newTerraformHarness(t, server.URL).workspace(t)
}

func (f *callFlowAPIFixture) requirePatches(t *testing.T, total, graph int) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.patches != total || f.graphPatches != graph {
		t.Fatalf("PATCH count = %d (%d with graph), want %d (%d with graph)", f.patches, f.graphPatches, total, graph)
	}
}

func (f *callFlowAPIFixture) serveHTTP(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path != callFlowsPath && req.URL.Path != callFlowsPath+"/"+testCallFlowID {
		f.numbers.serveHTTP(w, req)
		return
	}
	if req.Header.Get("Authorization") != "Bearer "+testAPIKey {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	creating := req.Method == http.MethodPost && req.URL.Path == callFlowsPath
	if !creating && f.name == "" {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"code":"call_flow_not_found"}`)
		return
	}
	switch req.Method {
	case http.MethodPost, http.MethodPatch:
		var changes struct {
			Name  *string         `json:"name"`
			Graph json.RawMessage `json:"graph"`
		}
		decoder := json.NewDecoder(req.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&changes) != nil || (creating && (changes.Name == nil || changes.Graph == nil)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if strings.Contains(string(changes.Graph), `"timeoutSecs"`) {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"code":"call_flow_invalid_graph","issues":[{"path":"nodes.ask.timeoutSecs","message":"알 수 없는 필드입니다."}]}`)
			return
		}
		if changes.Graph != nil {
			var graph struct {
				Version int                       `json:"version"`
				Start   string                    `json:"start"`
				Nodes   map[string]map[string]any `json:"nodes"`
			}
			if json.Unmarshal(changes.Graph, &graph) != nil || graph.Nodes[graph.Start] == nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			for _, node := range graph.Nodes {
				if _, ok := node["timeoutSec"]; node["type"] == "menu" && !ok {
					node["timeoutSec"] = 5
				}
			}
			// Store in the same key order used for an imported plan.
			f.graph, _ = json.Marshal(map[string]any{"version": graph.Version, "start": graph.Start, "nodes": graph.Nodes})
		}
		if changes.Name != nil {
			f.name = *changes.Name
		}
		if creating {
			f.creates++
			if f.loseCreateResponse {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			w.WriteHeader(http.StatusCreated)
		} else {
			f.patches++
			if changes.Graph != nil {
				f.graphPatches++
			}
		}
	case http.MethodGet:
	case http.MethodDelete:
		f.numbers.mu.Lock()
		defer f.numbers.mu.Unlock()
		for _, route := range f.numbers.routing {
			if route["callFlowId"] == testCallFlowID {
				w.WriteHeader(http.StatusConflict)
				fmt.Fprint(w, `{"code":"call_flow_in_use"}`)
				return
			}
		}
		f.name, f.graph = "", nil
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	json.NewEncoder(w).Encode(struct {
		ID    string          `json:"callFlowId"`
		Name  string          `json:"name"`
		Graph json.RawMessage `json:"graph"`
	}{testCallFlowID, f.name, f.graph})
}
