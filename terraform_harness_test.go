package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	testAccountID = "ACtest"
	testAPIKey    = "test-key"
)

type terraformHarness struct {
	ctx           context.Context
	terraformPath string
	cliConfig     string
}

type terraformWorkspace struct {
	*terraformHarness
	t   *testing.T
	dir string
}

func newTerraformHarness(t *testing.T, apiURL string) *terraformHarness {
	t.Helper()
	terraform, err := exec.LookPath("terraform")
	if err != nil {
		t.Skip("Terraform CLI is required for the provider integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	dir := t.TempDir()
	providerBinary := filepath.Join(dir, "terraform-provider-koreaaitel")
	build := exec.CommandContext(ctx, "go", "build", "-o", providerBinary, "-ldflags", "-X main.apiBaseURL="+apiURL, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build provider: %v\n%s", err, out)
	}
	cliConfig := filepath.Join(dir, "dev.tfrc")
	config := fmt.Sprintf(`provider_installation {
  dev_overrides {
    "koreaaitel/koreaaitel" = %q
  }
  direct {}
}
`, filepath.ToSlash(dir))
	if err := os.WriteFile(cliConfig, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	return &terraformHarness{ctx: ctx, terraformPath: terraform, cliConfig: cliConfig}
}

func (h *terraformHarness) workspace(t *testing.T) *terraformWorkspace {
	return &terraformWorkspace{terraformHarness: h, t: t, dir: t.TempDir()}
}

func (w *terraformWorkspace) writeConfig(config string) {
	w.t.Helper()
	if err := os.WriteFile(filepath.Join(w.dir, "main.tf"), []byte(config), 0600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *terraformWorkspace) useExample(name string) {
	w.t.Helper()
	config, err := os.ReadFile(filepath.Join("examples", name, "main.tf"))
	if err != nil {
		w.t.Fatal(err)
	}
	w.writeConfig(string(config))
}

func (w *terraformWorkspace) run(args ...string) (string, error) {
	cmd := exec.CommandContext(w.ctx, w.terraformPath, args...)
	cmd.Dir = w.dir
	for _, setting := range os.Environ() {
		if !strings.HasPrefix(setting, "TF_") && !strings.HasPrefix(setting, "KOREAAITEL_") {
			cmd.Env = append(cmd.Env, setting)
		}
	}
	cmd.Env = append(cmd.Env,
		"TF_CLI_CONFIG_FILE="+w.cliConfig,
		"TF_DATA_DIR="+filepath.Join(w.dir, "terraform-data"),
		"CHECKPOINT_DISABLE=1",
		"KOREAAITEL_ACCOUNT_ID="+testAccountID,
		"KOREAAITEL_API_KEY="+testAPIKey,
	)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (w *terraformWorkspace) mustRun(args ...string) string {
	w.t.Helper()
	out, err := w.run(args...)
	if err != nil {
		w.t.Fatalf("terraform %v: %v\n%s", args, err, out)
	}
	return out
}

func (w *terraformWorkspace) apply() (string, error) {
	return w.run("apply", "-input=false", "-auto-approve", "-no-color")
}

func (w *terraformWorkspace) destroy(options ...string) (string, error) {
	return w.run(append([]string{"destroy", "-input=false", "-auto-approve", "-no-color"}, options...)...)
}

func (w *terraformWorkspace) requirePlan(expected map[string]string) string {
	w.t.Helper()
	planPath := filepath.Join(w.t.TempDir(), "plan")
	planOutput, err := w.run("plan", "-input=false", "-no-color", "-detailed-exitcode", "-out="+planPath)
	if len(expected) == 0 {
		if err != nil {
			w.t.Fatalf("expected Terraform to plan no changes: %v\n%s", err, planOutput)
		}
	} else {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 2 {
			w.t.Fatalf("expected Terraform to plan changes: %v\n%s", err, planOutput)
		}
	}
	out := w.mustRun("show", "-json", planPath)
	var plan struct {
		ResourceChanges []struct {
			Address string
			Change  struct{ Actions []string }
		} `json:"resource_changes"`
	}
	if err := json.Unmarshal([]byte(out), &plan); err != nil {
		w.t.Fatalf("decode Terraform plan: %v\n%s", err, out)
	}
	actual := make(map[string]string)
	for _, change := range plan.ResourceChanges {
		actions := strings.Join(change.Change.Actions, ",")
		if actions != "no-op" {
			actual[change.Address] = actions
		}
	}
	if !maps.Equal(actual, expected) {
		w.t.Fatalf("Terraform plan actions = %v, want %v", actual, expected)
	}
	return planPath
}

func (w *terraformWorkspace) applyPlan(expected map[string]string) {
	w.t.Helper()
	w.mustRun("apply", "-input=false", "-no-color", w.requirePlan(expected))
}

func (w *terraformWorkspace) requireFailure(out string, err error, want string) {
	w.t.Helper()
	if err == nil || !strings.Contains(strings.Join(strings.Fields(out), " "), want) {
		w.t.Fatalf("expected Terraform to fail with %q: %v\n%s", want, err, out)
	}
}

func (w *terraformWorkspace) requireWarning(out string, err error, want string) {
	w.t.Helper()
	if err != nil || !strings.Contains(strings.Join(strings.Fields(out), " "), want) {
		w.t.Fatalf("expected Terraform to succeed with a warning containing %q: %v\n%s", want, err, out)
	}
}
