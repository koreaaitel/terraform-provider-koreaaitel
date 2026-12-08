package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPhoneNumbersUseThePublicAPI(t *testing.T) {
	terraform, err := exec.LookPath("terraform")
	if err != nil {
		t.Skip("Terraform CLI is required for the provider integration test")
	}

	var mu sync.Mutex
	pool := []string{"07099990001", "07099990002", "07099990003", "07099990004", "07099990005", "07099990006"}
	issued := map[string]bool{}
	requests := map[string]int{}
	staleCandidates := false
	subscriptionActive := false
	forbiddenMessage := ""
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if forbiddenMessage != "" {
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"error": forbiddenMessage})
			return
		}
		const numbersPath = "/v1/accounts/ACtest/numbers"
		switch {
		case r.Method == http.MethodGet && r.URL.Path == numbersPath+"/available":
			var available []map[string]string
			for i, number := range pool {
				if !issued[number] || (staleCandidates && i >= 2) {
					available = append(available, map[string]string{"number": number})
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"data": available})
		case r.Method == http.MethodPost && r.URL.Path == numbersPath:
			var body struct {
				Number string `json:"number"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Number == "" || r.Header.Get("Idempotency-Key") != "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if !subscriptionActive {
				w.WriteHeader(http.StatusForbidden)
				fmt.Fprint(w, `{"error":"활성 구독이 없습니다"}`)
				return
			}
			requests[body.Number]++
			if issued[body.Number] {
				w.WriteHeader(http.StatusConflict)
				fmt.Fprint(w, `{"code":"NUMBER_UNAVAILABLE"}`)
				return
			}
			if body.Number == pool[1] && requests[body.Number] <= 2 {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			if body.Number == pool[5] {
				issued["07099990007"] = true
				w.WriteHeader(http.StatusCreated)
				fmt.Fprint(w, `{"number":"07099990007"}`)
				return
			}
			issued[body.Number] = true
			if body.Number == pool[0] {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			w.WriteHeader(http.StatusCreated)
			fmt.Fprintf(w, `{"number":%q}`, body.Number)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, numbersPath+"/"):
			number := strings.TrimPrefix(r.URL.Path, numbersPath+"/")
			if issued[number] {
				fmt.Fprintf(w, `{"number":%q}`, number)
				return
			}
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"code":"number_not_found"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer api.Close()

	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	binary := filepath.Join(dir, "terraform-provider-koreaaitel")
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", binary, "-ldflags", "-X main.apiBaseURL="+api.URL, ".").CombinedOutput(); err != nil {
		t.Fatalf("build provider: %v\n%s", err, out)
	}

	writeFile := func(dir, name string, contents []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), contents, 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(dir, "dev.tfrc", []byte(fmt.Sprintf(`provider_installation {
  dev_overrides {
    "koreaaitel/koreaaitel" = %q
  }
  direct {}
}
`, filepath.ToSlash(dir))))

	config, err := os.ReadFile(filepath.Join("examples", "phone-number", "main.tf"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(dir, "main.tf", config)
	run := func(workdir string, args ...string) (string, error) {
		t.Helper()
		cmd := exec.CommandContext(ctx, terraform, args...)
		cmd.Dir = workdir
		cmd.Env = append(os.Environ(),
			"TF_CLI_CONFIG_FILE="+filepath.Join(dir, "dev.tfrc"),
			"TF_DATA_DIR="+filepath.Join(workdir, "terraform-data"),
			"CHECKPOINT_DISABLE=1",
			"KOREAAITEL_ACCOUNT_ID=ACtest",
			"KOREAAITEL_API_KEY=test-key",
		)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	apply := func(workdir string) (string, error) {
		t.Helper()
		return run(workdir, "apply", "-input=false", "-auto-approve", "-no-color")
	}
	for _, scenario := range []struct{ response, want string }{
		{"본인확인을 마친 계정만 이용할 수 있습니다. 콘솔에서 휴대전화 본인확인을 완료해 주세요.", "계정의 본인확인이 필요합니다"},
		{"접근 권한 없음", "계정 ID와 API 키가 같은 계정의 값인지"},
		{"알 수 없는 내부 응답 test-key", "콘솔에서 계정 상태와 API 키 권한을 확인하세요"},
	} {
		mu.Lock()
		forbiddenMessage = scenario.response
		mu.Unlock()
		out, err := apply(dir)
		message := strings.Join(strings.Fields(out), " ")
		if err == nil || !strings.Contains(message, scenario.want) || strings.Contains(out, "test-key") || strings.Contains(out, "/settings/billing") {
			t.Fatalf("expected guidance for the denied candidate lookup: %v\n%s", err, out)
		}
	}
	mu.Lock()
	forbiddenMessage = ""
	mu.Unlock()
	out, err := apply(dir)
	if err == nil || !strings.Contains(out, "활성 구독이 없습니다") || !strings.Contains(out, "https://platform.koreaaitel.com/settings/billing") {
		t.Fatalf("expected Terraform to explain why the account cannot issue a number: %v\n%s", err, out)
	}
	t.Logf("구독이 없는 계정의 Terraform 출력\n%s", out)
	mu.Lock()
	subscriptionActive = true
	mu.Unlock()

	if out, err := apply(dir); err != nil || !strings.Contains(out, "070 번호 발급 확인 대기") {
		t.Fatalf("expected a pending allocation after losing the success response: %v\n%s", err, out)
	}
	if out, err := apply(dir); err == nil || !strings.Contains(out, "번호가 이미 이 계정에 있습니다") {
		t.Fatalf("expected Terraform to stop before acquiring or adopting another number: %v\n%s", err, out)
	}
	if out, err := run(dir, "state", "rm", "koreaaitel_phone_number.main"); err != nil {
		t.Fatalf("remove pending state: %v\n%s", err, out)
	}
	if out, err := run(dir, "import", "-input=false", "-no-color", "koreaaitel_phone_number.main", "ACtest/"+pool[0]); err != nil {
		t.Fatalf("import confirmed number: %v\n%s", err, out)
	}

	retryDir := t.TempDir()
	writeFile(retryDir, "main.tf", config)
	if out, err := apply(retryDir); err != nil || !strings.Contains(out, "070 번호 발급 확인 대기") {
		t.Fatalf("expected a pending number when the request does not finish: %v\n%s", err, out)
	}
	if out, err := apply(retryDir); err != nil || !strings.Contains(out, pool[1]) {
		t.Fatalf("expected the same requested number after retry: %v\n%s", err, out)
	}

	multiple, err := os.ReadFile(filepath.Join("examples", "multiple-phone-numbers", "main.tf"))
	if err != nil {
		t.Fatal(err)
	}
	multipleDir := t.TempDir()
	writeFile(multipleDir, "main.tf", multiple)
	mu.Lock()
	staleCandidates = true
	mu.Unlock()
	if out, err := apply(multipleDir); err != nil || !strings.Contains(out, "3 added") {
		t.Fatalf("expected three separate numbers after handling candidate conflicts: %v\n%s", err, out)
	}

	mu.Lock()
	staleCandidates = false
	mu.Unlock()
	mismatchDir := t.TempDir()
	writeFile(mismatchDir, "main.tf", config)
	if out, err := apply(mismatchDir); err != nil || !strings.Contains(out, "번호와 다른 결과를 보냈습니다") {
		t.Fatalf("expected a mismatched allocation to require review: %v\n%s", err, out)
	}
	if out, err := apply(mismatchDir); err == nil || !strings.Contains(out, "발급 응답이 요청과 일치하지 않았습니다") {
		t.Fatalf("expected Terraform to stop without issuing another number: %v\n%s", err, out)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(issued) != 6 || requests[pool[0]] != 1 || requests[pool[1]] != 3 || requests[pool[5]] != 1 {
		t.Fatalf("unexpected allocations or number retries: issued=%v requests=%v", issued, requests)
	}
}
