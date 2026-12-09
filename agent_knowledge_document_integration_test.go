package main

import (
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

const knowledgeDocumentAddress = "koreaaitel_agent_knowledge_document."
const knowledgeDocumentsTestPath = agentsPath + "/" + testAgentID + "/knowledge"

const inlineKnowledgeDocument = `
resource "koreaaitel_agent_knowledge_document" "pickup" {
  agent_id = "agent-support"
  title = "픽업 안내"
  text = "픽업 시 주문 번호를 확인합니다."
}
`

const markdownKnowledgeDocument = `
resource "koreaaitel_agent_knowledge_document" "refund" {
  agent_id = "agent-support"
  title = "환불 정책"
  text = file("${path.module}/refund.md")
}
`

type testKnowledgeDocument struct {
	ID     string `json:"documentId,omitempty"`
	Title  string `json:"title"`
	Status string `json:"status,omitempty"`
	Text   string `json:"text,omitempty"`
}

type knowledgeDocumentsFixture struct {
	mu           sync.Mutex
	documents    map[string]testKnowledgeDocument
	created      int
	loseResponse bool
}

func newKnowledgeDocumentsScenario(t *testing.T, loseResponse bool) (*knowledgeDocumentsFixture, *terraformWorkspace) {
	t.Helper()
	fixture := &knowledgeDocumentsFixture{documents: make(map[string]testKnowledgeDocument), loseResponse: loseResponse}
	server := httptest.NewServer(http.HandlerFunc(fixture.serveHTTP))
	t.Cleanup(server.Close)
	return fixture, newTerraformHarness(t, server.URL).workspace(t)
}

func (f *knowledgeDocumentsFixture) serveHTTP(w http.ResponseWriter, req *http.Request) {
	if req.Header.Get("Authorization") != "Bearer "+testAPIKey {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case req.URL.Path == knowledgeDocumentsTestPath && req.Method == http.MethodPost:
		var document testKnowledgeDocument
		if err := json.NewDecoder(req.Body).Decode(&document); err != nil || document.Title == "" || document.Text == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.created++
		document.ID = fmt.Sprintf("document-%d", f.created)
		document.Status = "ready"
		f.documents[document.ID] = document
		if f.loseResponse {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusCreated)
		document.Text = ""
		json.NewEncoder(w).Encode(document)
	case req.URL.Path == knowledgeDocumentsTestPath && req.Method == http.MethodGet:
		rows := make([]testKnowledgeDocument, 0, len(f.documents))
		for _, document := range f.documents {
			document.Text = ""
			rows = append(rows, document)
		}
		json.NewEncoder(w).Encode(map[string]any{"data": rows})
	case req.Method == http.MethodDelete && strings.HasPrefix(req.URL.Path, knowledgeDocumentsTestPath+"/"):
		id := strings.TrimPrefix(req.URL.Path, knowledgeDocumentsTestPath+"/")
		if _, ok := f.documents[id]; !ok {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"code":"KNOWLEDGE_DOCUMENT_NOT_FOUND"}`)
			return
		}
		delete(f.documents, id)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (f *knowledgeDocumentsFixture) requireDocuments(t *testing.T, created int, want map[string]string) map[string]string {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.created != created || len(f.documents) != len(want) {
		t.Fatalf("API documents = %d (%d created), want %d (%d created)", len(f.documents), f.created, len(want), created)
	}
	ids := make(map[string]string, len(want))
	for id, document := range f.documents {
		if text, exists := want[document.Title]; !exists || text != document.Text {
			t.Fatalf("unexpected API document: %+v", document)
		}
		ids[document.Title] = id
	}
	return ids
}

func TestAgentKnowledgeDocumentsLifecycle(t *testing.T) {
	api, tf := newKnowledgeDocumentsScenario(t, false)
	pickup := "픽업 시 주문 번호를 확인합니다."
	markdown := "# 환불 정책\n\n환불은 7일 이내에 요청하세요."
	file := filepath.Join(tf.dir, "refund.md")
	if err := os.WriteFile(file, []byte(markdown+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	tf.writeConfig(testProviderConfig + inlineKnowledgeDocument + markdownKnowledgeDocument)
	pickupAddr, refundAddr := knowledgeDocumentAddress+"pickup", knowledgeDocumentAddress+"refund"
	tf.applyPlan(map[string]string{pickupAddr: "create", refundAddr: "create"})
	original := api.requireDocuments(t, 2, map[string]string{"픽업 안내": pickup, "환불 정책": markdown})
	tf.requirePlan(nil)

	markdown = strings.Replace(markdown, "7일", "14일", 1)
	if err := os.WriteFile(file, []byte(markdown+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	tf.applyPlan(map[string]string{refundAddr: "delete,create"})
	updated := api.requireDocuments(t, 3, map[string]string{"픽업 안내": pickup, "환불 정책": markdown})
	if updated["픽업 안내"] != original["픽업 안내"] || updated["환불 정책"] == original["환불 정책"] {
		t.Fatalf("unexpected document replacement: from %v to %v", original, updated)
	}
	tf.requirePlan(nil)

	tf.writeConfig(testProviderConfig + markdownKnowledgeDocument)
	tf.applyPlan(map[string]string{pickupAddr: "delete"})
	remaining := api.requireDocuments(t, 3, map[string]string{"환불 정책": markdown})
	if remaining["환불 정책"] != updated["환불 정책"] {
		t.Fatalf("removing pickup changed the unrelated document: %v", remaining)
	}
	tf.requirePlan(nil)
}

func TestAgentKnowledgeDocumentUnconfirmedCreate(t *testing.T) {
	api, tf := newKnowledgeDocumentsScenario(t, true)
	tf.writeConfig(testProviderConfig + inlineKnowledgeDocument)
	out, err := tf.apply()
	tf.requireWarning(out, err, "지식 문서 등록 확인 대기")
	out, err = tf.apply()
	tf.requireFailure(out, err, "지식 문서 등록 결과를 확인해야 합니다")
	api.requireDocuments(t, 1, map[string]string{"픽업 안내": "픽업 시 주문 번호를 확인합니다."})
}
