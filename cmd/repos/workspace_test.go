package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunWorkspaceGeneratesFoldersFromReposList(t *testing.T) {
	tmp := t.TempDir()
	projectDir := filepath.Join(tmp, "workspace")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatalf("mkdir project dir: %v", err)
	}
	listPath := filepath.Join(projectDir, "repos.list")
	content := strings.Join([]string{
		"@dev",
		"acme/repo",
		"@feature --worktree",
		"",
	}, "\n")
	if err := os.WriteFile(listPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write repos.list: %v", err)
	}

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(oldWD)
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	if err := runWorkspace(nil); err != nil {
		t.Fatalf("runWorkspace error: %v", err)
	}

	wsPath := findWorkspaceFile(projectDir)
	data, err := os.ReadFile(wsPath)
	if err != nil {
		t.Fatalf("read workspace file: %v", err)
	}
	got := string(data)
	for _, want := range []string{
		`"path": "."`,
		`"path": "workspace-dev"`,
		`"path": "repo"`,
		`"path": "repo-feature"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("workspace missing %q:\n%s", want, got)
		}
	}
}

func TestRunWorkspacePreservesExistingExtraFields(t *testing.T) {
	tmp := t.TempDir()
	projectDir := filepath.Join(tmp, "workspace")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatalf("mkdir project dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "repos.list"), []byte("acme/repo\n"), 0o644); err != nil {
		t.Fatalf("write repos.list: %v", err)
	}
	wsPath := filepath.Join(projectDir, "entire-project.code-workspace")
	existing := `{"folders":[{"path":"old"}],"settings":{"x":1}}`
	if err := os.WriteFile(wsPath, []byte(existing), 0o644); err != nil {
		t.Fatalf("write workspace: %v", err)
	}

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(oldWD)
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	if err := runWorkspace(nil); err != nil {
		t.Fatalf("runWorkspace error: %v", err)
	}

	data, err := os.ReadFile(wsPath)
	if err != nil {
		t.Fatalf("read workspace file: %v", err)
	}
	got := string(data)
	if !strings.Contains(got, `"settings": {`) {
		t.Fatalf("expected settings to be preserved, got:\n%s", got)
	}
	if !strings.Contains(got, `"path": "repo"`) {
		t.Fatalf("expected regenerated folders, got:\n%s", got)
	}
}

func TestRunWorkspaceCustomOutputAndRebasedPaths(t *testing.T) {
	tmp := t.TempDir()
	projectDir := filepath.Join(tmp, "project")
	listDir := filepath.Join(projectDir, "lists")
	if err := os.MkdirAll(listDir, 0o755); err != nil {
		t.Fatalf("mkdir list dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(listDir, "repos.list"), []byte("acme/repo\n"), 0o644); err != nil {
		t.Fatalf("write repos.list: %v", err)
	}

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	// Pass directory to -f and custom nested output path to -o.
	customOut := filepath.Join("ws", "custom.code-workspace")
	if err := runWorkspace([]string{"-f", "lists", "-o", customOut}); err != nil {
		t.Fatalf("runWorkspace error: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(projectDir, customOut))
	if err != nil {
		t.Fatalf("read custom workspace: %v", err)
	}
	got := string(data)
	for _, want := range []string{`"path": ".."`, `"path": "../repo"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected rebased path %q in:\n%s", want, got)
		}
	}
}

func TestFindWorkspaceFileDetectsSingleCustomWorkspaceAndEnvVars(t *testing.T) {
	tmp := t.TempDir()
	custom := filepath.Join(tmp, "my-analysis.code-workspace")
	if err := os.WriteFile(custom, []byte(`{"folders":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := findWorkspaceFile(tmp); got != custom {
		t.Fatalf("findWorkspaceFile = %q, want %q", got, custom)
	}

	// Multiple custom files fall back to canonical name.
	second := filepath.Join(tmp, "other.code-workspace")
	if err := os.WriteFile(second, []byte(`{"folders":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	wantCanonical := filepath.Join(tmp, "entire-project.code-workspace")
	if got := findWorkspaceFile(tmp); got != wantCanonical {
		t.Fatalf("findWorkspaceFile with 2 custom files = %q, want %q", got, wantCanonical)
	}

	// REPOS_LIST and REPOS_WORKSPACE_FILE env vars are respected.
	envList := filepath.Join(tmp, "custom.list")
	if err := os.WriteFile(envList, []byte("acme/repo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REPOS_LIST", envList)
	if got := resolveReposListFile(""); got != envList {
		t.Fatalf("resolveReposListFile = %q, want %q", got, envList)
	}

	envWS := filepath.Join(tmp, "env.code-workspace")
	t.Setenv("REPOS_WORKSPACE_FILE", envWS)
	if got := resolveWorkspaceOutputFile("", tmp); got != envWS {
		t.Fatalf("resolveWorkspaceOutputFile = %q, want %q", got, envWS)
	}
}
