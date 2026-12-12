package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRunCloneSingleBranchRestoresWildcardRefspec(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)

	fallbackRemote := createBareRepo(t, remotes, "fallback-repo", "dev")
	branchRemote := createBareRepo(t, remotes, "repo-two", "hotfix/urgent")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, fallbackRemote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), branchRemote+"@hotfix/urgent\n")

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Logf("restore working directory: %v", err)
		}
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	if err := runClone([]string{"-f", "repos.list", "--fetch-all-deferred"}); err != nil {
		t.Fatalf("runClone returned error: %v", err)
	}

	cloneDir := filepath.Join(projectDir, "repo-two")
	assertDirExists(t, cloneDir)
	if got := strings.TrimSpace(runGit(t, cloneDir, "rev-parse", "--abbrev-ref", "HEAD")); got != "hotfix/urgent" {
		t.Fatalf("expected branch hotfix/urgent, got %q", got)
	}

	fetchCfg := runGit(t, cloneDir, "config", "--get-all", "remote.origin.fetch")
	if !strings.Contains(fetchCfg, "+refs/heads/*:refs/remotes/origin/*") {
		t.Fatalf("expected wildcard fetch refspec in clone config, got %q", fetchCfg)
	}
}

func TestRunCloneWorktreeAndFallbackTracking(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)

	repoOneRemote := createBareRepo(t, remotes, "repo-one", "dev")
	repoTwoRemote := createBareRepo(t, remotes, "repo-two", "staging")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, repoOneRemote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), strings.Join([]string{
		"@dev --worktree",
		repoTwoRemote,
		"@staging",
		"",
	}, "\n"))

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Logf("restore working directory: %v", err)
		}
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	if err := runClone([]string{"-f", "repos.list"}); err != nil {
		t.Fatalf("runClone returned error: %v", err)
	}

	worktreeDir := filepath.Join(projectDir, "workspace-dev")
	assertDirExists(t, worktreeDir)
	if got := strings.TrimSpace(runGit(t, worktreeDir, "rev-parse", "--abbrev-ref", "HEAD")); got != "dev" {
		t.Fatalf("expected worktree branch dev, got %q", got)
	}

	worktreeList := runGit(t, projectDir, "worktree", "list")
	resolvedWorktreeDir := worktreeDir
	if ev, err := filepath.EvalSymlinks(worktreeDir); err == nil {
		resolvedWorktreeDir = ev
	}
	if !strings.Contains(normalizePathForCompare(worktreeList), normalizePathForCompare(resolvedWorktreeDir)) {
		t.Fatalf("expected %s in worktree list, got %q", worktreeDir, worktreeList)
	}

	repoTwoClone := filepath.Join(projectDir, "repo-two")
	assertDirExists(t, repoTwoClone)

	fallbackClone := filepath.Join(projectDir, "repo-two-staging")
	assertDirExists(t, fallbackClone)
	if got := strings.TrimSpace(runGit(t, fallbackClone, "rev-parse", "--abbrev-ref", "HEAD")); got != "staging" {
		t.Fatalf("expected fallback clone on staging branch, got %q", got)
	}
	originURL := runGit(t, fallbackClone, "remote", "get-url", "origin")
	if !strings.Contains(originURL, "repo-two") {
		t.Fatalf("expected fallback clone origin to be repo-two remote, got %q", originURL)
	}
}

func TestRunCloneUsesGitAuthentication(t *testing.T) {
	for _, mode := range []string{"anonymous", "credential-helper"} {
		t.Run(mode, func(t *testing.T) {
			private := mode == "credential-helper"
			enableBareRepoAccess(t)
			tmp := t.TempDir()
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(tmp, "gitconfig"))
			t.Setenv("GH_CONFIG_DIR", tmp)
			t.Setenv("SSH_AUTH_SOCK", "")
			t.Setenv("GITHUB_PAT", "")
			t.Setenv("GITHUB_TOKEN", "")
			t.Setenv("GH_TOKEN", "")
			t.Setenv("NO_PROXY", "127.0.0.1")
			t.Setenv("no_proxy", "127.0.0.1")

			remote := createBareRepo(t, tmp, "example")
			runGit(t, "", "--git-dir", remote, "update-server-info")
			files := http.StripPrefix("/example", http.FileServer(http.Dir(remote)))
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if private {
					user, password, ok := r.BasicAuth()
					if !ok || user != "fixture" || password != "from-helper" {
						w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
				}
				files.ServeHTTP(w, r)
			}))
			t.Cleanup(server.Close)
			runGit(t, "", "config", "--global", "url."+server.URL+"/.insteadOf", "https://github.com/fixture/")
			if private {
				t.Setenv("GH_TOKEN", "unrelated-test-token")
				runGit(t, "", "config", "--global", "credential."+server.URL+".helper",
					`!f() { if test "$1" = get; then echo username=fixture; echo password=from-helper; fi; }; f`)
			}

			workspace := filepath.Join(tmp, "workspace")
			mustInitWorkspaceRepo(t, workspace, remote)
			mustWriteFile(t, filepath.Join(workspace, "repos.list"), "fixture/example\n")
			wd, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Chdir(workspace); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Chdir(wd); err != nil {
					t.Error(err)
				}
			})

			trace := filepath.Join(tmp, "git-trace.json")
			t.Setenv("GIT_TRACE2_EVENT", trace)
			if err := runClone(nil); err != nil {
				t.Fatal(err)
			}
			assertDirExists(t, filepath.Join(workspace, "example", ".git"))
			data, err := os.ReadFile(trace)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), "unrelated-test-token") ||
				strings.Contains(string(data), `"credential","fill"`) {
				t.Fatal("repos passed a token to Git or ran a separate credential probe")
			}
		})
	}
}

func TestRunCloneWithCLIDepthCreatesShallowClone(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)
	remote := createBareRepo(t, remotes, "repo-depth", "dev")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, remote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), "file://"+remote+"@dev\n")

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Logf("restore working directory: %v", err)
		}
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	if err := runClone([]string{"-f", "repos.list", "--depth", "1"}); err != nil {
		t.Fatalf("runClone returned error: %v", err)
	}

	cloneDir := filepath.Join(projectDir, "repo-depth")
	assertDirExists(t, cloneDir)
	if got := strings.TrimSpace(runGit(t, cloneDir, "rev-parse", "--is-shallow-repository")); got != "true" {
		t.Fatalf("expected shallow clone, got %q", got)
	}
	if got := strings.TrimSpace(runGit(t, cloneDir, "rev-list", "--count", "HEAD")); got != "1" {
		t.Fatalf("expected depth-limited history count 1, got %q", got)
	}
}

func TestRunClonePerLineDepthOverridesGlobalDepth(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)
	remote := createBareRepo(t, remotes, "repo-depth-override", "dev")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, remote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), strings.Join([]string{
		"--depth 2",
		"file://" + remote + "@dev --depth 1",
		"",
	}, "\n"))

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Logf("restore working directory: %v", err)
		}
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	if err := runClone([]string{"-f", "repos.list"}); err != nil {
		t.Fatalf("runClone returned error: %v", err)
	}

	cloneDir := filepath.Join(projectDir, "repo-depth-override")
	assertDirExists(t, cloneDir)
	if got := strings.TrimSpace(runGit(t, cloneDir, "rev-list", "--count", "HEAD")); got != "1" {
		t.Fatalf("expected per-line depth override to limit history to 1, got %q", got)
	}
}

func TestRunCloneRejectsInvalidDepth(t *testing.T) {
	tmp := t.TempDir()
	projectDir := filepath.Join(tmp, "workspace")
	mustMkdir(t, projectDir)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), "acme/repo\n")

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Logf("restore working directory: %v", err)
		}
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	err = runClone([]string{"-f", "repos.list", "--depth", "0"})
	if err == nil {
		t.Fatalf("expected invalid --depth error")
	}
	if !strings.Contains(err.Error(), "--depth") {
		t.Fatalf("expected --depth error message, got %v", err)
	}
}

func TestRunCloneMissingBranchRequiresCreateFlag(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)
	remote := createBareRepo(t, remotes, "repo-one")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, remote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), remote+"@feature/new-api\n")

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Logf("restore working directory: %v", err)
		}
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	err = runCloneExpectCreateGuidance(t, []string{"-f", "repos.list"})
	if branchExistsInBare(t, remote, "feature/new-api") {
		t.Fatalf("branch should not be created unless --create is set")
	}
}

func TestRunCloneCreateFlagCreatesMissingBranch(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)
	remote := createBareRepo(t, remotes, "repo-one")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, remote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), remote+"@feature/new-api\n")

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Logf("restore working directory: %v", err)
		}
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	if err := runClone([]string{"-f", "repos.list", "--create"}); err != nil {
		t.Fatalf("runClone returned error: %v", err)
	}
	if !branchExistsInBare(t, remote, "feature/new-api") {
		t.Fatalf("expected branch to be created when --create is set")
	}
}

func TestRunCloneWorktreeMissingBranchRequiresCreateFlag(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)
	remote := createBareRepo(t, remotes, "repo-one")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, remote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), "@feature/needs-create --worktree\n")

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Logf("restore working directory: %v", err)
		}
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	err = runCloneExpectCreateGuidance(t, []string{"-f", "repos.list"})
	if branchExistsInBare(t, remote, "feature/needs-create") {
		t.Fatalf("branch should not be created unless --create is set")
	}
}

func TestRunCloneHuggingFaceRequiresCLIWhenHFRepoPresent(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)
	remote := createBareRepo(t, remotes, "repo-one")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, remote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), "hf:datasets/acme/data\n")

	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}
	binDir := filepath.Join(tmp, "bin-no-hf")
	mustMkdir(t, binDir)
	mustExposeExecutableInBin(t, gitPath, binDir, "git")
	t.Setenv("PATH", binDir)

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Logf("restore working directory: %v", err)
		}
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	err = runClone([]string{"-f", "repos.list"})
	if err == nil {
		t.Fatalf("expected missing huggingface-cli error")
	}
	if !strings.Contains(err.Error(), "huggingface_hub[cli]") {
		t.Fatalf("expected install guidance in error, got: %v", err)
	}
}

func TestRunCloneHuggingFaceRoutesToCLIAndPassesHFToken(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)
	remote := createBareRepo(t, remotes, "repo-one")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, remote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), "HF://datasets/acme/data@dev --fetch-all --worktree\n")

	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}
	binDir := filepath.Join(tmp, "bin-with-hf")
	mustMkdir(t, binDir)
	mustExposeExecutableInBin(t, gitPath, binDir, "git")

	logFile := filepath.Join(tmp, "hf.log")
	mustWriteHuggingFaceShim(t, binDir, logFile, true)

	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HF_TOKEN", "token-123")

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Logf("restore working directory: %v", err)
		}
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	if err := runClone([]string{"-f", "repos.list"}); err != nil {
		t.Fatalf("runClone returned error: %v", err)
	}

	content, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("read hf log: %v", err)
	}
	logs := string(content)
	if !strings.Contains(logs, "download datasets/acme/data --revision dev --local-dir") {
		t.Fatalf("expected huggingface-cli download invocation, got: %s", logs)
	}
	if !strings.Contains(logs, "HF_TOKEN=token-123") {
		t.Fatalf("expected HF_TOKEN to be passed through, got: %s", logs)
	}
}

func TestRunCloneHuggingFaceWithoutToken(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)
	remote := createBareRepo(t, remotes, "repo-one")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, remote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), "hf:datasets/acme/data\n")

	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}
	binDir := filepath.Join(tmp, "bin-with-hf")
	mustMkdir(t, binDir)
	mustExposeExecutableInBin(t, gitPath, binDir, "git")

	logFile := filepath.Join(tmp, "hf.log")
	mustWriteHuggingFaceShim(t, binDir, logFile, true)

	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HF_TOKEN", "")

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Logf("restore working directory: %v", err)
		}
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	if err := runClone([]string{"-f", "repos.list"}); err != nil {
		t.Fatalf("runClone returned error: %v", err)
	}

	content, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("read hf log: %v", err)
	}
	logs := string(content)
	if !strings.Contains(logs, "download datasets/acme/data --revision main --local-dir") {
		t.Fatalf("expected huggingface-cli download invocation, got: %s", logs)
	}
	if !strings.Contains(logs, "HF_TOKEN=") {
		t.Fatalf("expected empty HF_TOKEN passthrough, got: %s", logs)
	}
}

func TestRunCloneHuggingFaceFallbackAllowsNonGitRevision(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)
	remote := createBareRepo(t, remotes, "repo-one")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, remote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), "hf:datasets/acme/data\n@main~1\n")

	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}
	binDir := filepath.Join(tmp, "bin-with-hf")
	mustMkdir(t, binDir)
	mustExposeExecutableInBin(t, gitPath, binDir, "git")

	logFile := filepath.Join(tmp, "hf.log")
	mustWriteHuggingFaceShim(t, binDir, logFile, false)

	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Logf("restore working directory: %v", err)
		}
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	if err := runClone([]string{"-f", "repos.list"}); err != nil {
		t.Fatalf("runClone returned error: %v", err)
	}

	content, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("read hf log: %v", err)
	}
	logs := string(content)
	if !strings.Contains(logs, "download datasets/acme/data --revision main~1 --local-dir") {
		t.Fatalf("expected fallback @revision to pass through for hf clone, got: %s", logs)
	}
}

func TestRunCloneHuggingFaceRejectsOptionStyleRepoID(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)
	remote := createBareRepo(t, remotes, "repo-one")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, remote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), "hf:-malicious\n")

	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}
	binDir := filepath.Join(tmp, "bin-with-hf")
	mustMkdir(t, binDir)
	mustExposeExecutableInBin(t, gitPath, binDir, "git")
	mustWriteNoopHuggingFaceShim(t, binDir)

	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Logf("restore working directory: %v", err)
		}
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	err = runClone([]string{"-f", "repos.list"})
	if err == nil {
		t.Fatalf("expected option-style huggingface repo id to be rejected")
	}
	if !strings.Contains(err.Error(), "clone finished with errors") {
		t.Fatalf("expected clone failure error, got: %v", err)
	}
}

func TestRunCloneHuggingFaceAuthIntegration(t *testing.T) {
	enableBareRepoAccess(t)

	privateRepo := strings.TrimSpace(os.Getenv("REPOS_TEST_HF_PRIVATE_REPO"))
	if privateRepo == "" {
		t.Skip("set REPOS_TEST_HF_PRIVATE_REPO to run authenticated Hugging Face integration test")
	}
	if strings.TrimSpace(os.Getenv("HF_TOKEN")) == "" {
		t.Skip("set HF_TOKEN to run authenticated Hugging Face integration test")
	}
	if _, err := exec.LookPath("huggingface-cli"); err != nil {
		t.Skip("huggingface-cli not found in PATH")
	}

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)
	remote := createBareRepo(t, remotes, "repo-one")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, remote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), "hf:"+privateRepo+"\n")

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWD); err != nil {
			t.Logf("restore working directory: %v", err)
		}
	})
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	if err := runClone([]string{"-f", "repos.list"}); err != nil {
		t.Fatalf("runClone returned error: %v", err)
	}

	targetDir := filepath.Join(projectDir, filepath.Base(privateRepo))
	entries, err := os.ReadDir(targetDir)
	if err != nil {
		t.Fatalf("read target dir %s: %v", targetDir, err)
	}
	if len(entries) == 0 {
		t.Fatalf("expected downloaded files in %s", targetDir)
	}
}

func enableBareRepoAccess(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "safe.bareRepository")
	t.Setenv("GIT_CONFIG_VALUE_0", "all")
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
}

func createBareRepo(t *testing.T, root, repoName string, branches ...string) string {
	t.Helper()

	barePath := filepath.Join(root, repoName+".git")
	runGit(t, "", "init", "--bare", barePath)

	seedPath := filepath.Join(root, repoName+"-seed")
	runGit(t, "", "clone", barePath, seedPath)
	runGit(t, seedPath, "config", "user.email", "test@example.com")
	runGit(t, seedPath, "config", "user.name", "Test User")

	mustWriteFile(t, filepath.Join(seedPath, "README.md"), "# "+repoName+"\n")
	runGit(t, seedPath, "add", "README.md")
	runGit(t, seedPath, "commit", "-m", "Initial commit")
	defaultBranch := strings.TrimSpace(runGit(t, seedPath, "symbolic-ref", "--short", "HEAD"))
	runGit(t, seedPath, "push", "origin", defaultBranch)

	for _, branch := range branches {
		runGit(t, seedPath, "checkout", defaultBranch)
		runGit(t, seedPath, "checkout", "-b", branch)
		mustWriteFile(t, filepath.Join(seedPath, "README.md"), "# "+repoName+"\n"+branch+"\n")
		runGit(t, seedPath, "add", "README.md")
		runGit(t, seedPath, "commit", "-m", branch+" commit")
		runGit(t, seedPath, "push", "origin", branch)
	}

	runGit(t, "", "--git-dir", barePath, "symbolic-ref", "HEAD", "refs/heads/"+defaultBranch)
	return barePath
}

func mustInitWorkspaceRepo(t *testing.T, repoDir, originBare string) {
	t.Helper()
	mustMkdir(t, repoDir)
	runGit(t, repoDir, "init")
	runGit(t, repoDir, "config", "user.email", "test@example.com")
	runGit(t, repoDir, "config", "user.name", "Test User")
	runGit(t, repoDir, "remote", "add", "origin", originBare)
	mustWriteFile(t, filepath.Join(repoDir, "README.md"), "# workspace\n")
	runGit(t, repoDir, "add", "README.md")
	runGit(t, repoDir, "commit", "-m", "Initial commit")
	runGit(t, repoDir, "fetch", "origin")
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
	}
	return string(out)
}

func branchExistsInBare(t *testing.T, barePath, branch string) bool {
	t.Helper()
	cmd := exec.Command("git", "--git-dir", barePath, "show-ref", "--verify", "--", "refs/heads/"+branch)
	return cmd.Run() == nil
}

func runCloneExpectCreateGuidance(t *testing.T, args []string) error {
	t.Helper()
	var err error
	stderr := captureStderr(t, func() {
		err = runClone(args)
	})
	if err == nil {
		t.Fatalf("expected missing-branch error")
	}
	if !strings.Contains(stderr, "--create") {
		t.Fatalf("expected guidance to use --create, got stderr: %s", stderr)
	}
	return err
}

func assertDirExists(t *testing.T, dir string) {
	t.Helper()
	st, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("expected dir %s to exist: %v", dir, err)
	}
	if !st.IsDir() {
		t.Fatalf("expected %s to be a directory", dir)
	}
}

func normalizePathForCompare(s string) string {
	normalized := strings.ReplaceAll(filepath.Clean(s), `\`, "/")
	if runtime.GOOS == "windows" {
		normalized = strings.ToLower(normalized)
	}
	return normalized
}

func mustExposeExecutableInBin(t *testing.T, srcPath, binDir, commandName string) {
	t.Helper()

	dstPath := filepath.Join(binDir, commandName)
	if runtime.GOOS == "windows" {
		dstPath += ".exe"
	}
	if err := os.Symlink(srcPath, dstPath); err == nil {
		return
	}

	src, err := os.Open(srcPath)
	if err != nil {
		t.Fatalf("open %s: %v", srcPath, err)
	}
	defer src.Close()

	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		t.Fatalf("create %s: %v", dstPath, err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		t.Fatalf("copy executable to %s: %v", dstPath, err)
	}
}

func mustWriteHuggingFaceShim(t *testing.T, binDir, logFile string, logToken bool) {
	t.Helper()

	if runtime.GOOS == "windows" {
		hfShim := filepath.Join(binDir, "huggingface-cli.bat")
		tokenLine := ""
		if logToken {
			tokenLine = fmt.Sprintf("echo HF_TOKEN=%%HF_TOKEN%%>> %q\n", logFile)
		}
		script := fmt.Sprintf(`@echo off
setlocal EnableDelayedExpansion
echo %%*>> %q
%sset "LOCAL_DIR="
:loop
if "%%~1"=="" goto done
if "%%~1"=="--local-dir" (
  shift
  if "%%~1"=="" goto done
  set "LOCAL_DIR=%%~1"
)
shift
goto loop
:done
if not "%%LOCAL_DIR%%"=="" mkdir "%%LOCAL_DIR%%" 2>nul
exit /b 0
`, logFile, tokenLine)
		if err := os.WriteFile(hfShim, []byte(script), 0o755); err != nil {
			t.Fatalf("write huggingface shim: %v", err)
		}
		return
	}

	hfShim := filepath.Join(binDir, "huggingface-cli")
	tokenLine := ""
	if logToken {
		tokenLine = fmt.Sprintf("echo \"HF_TOKEN=$HF_TOKEN\" >> %q\n", logFile)
	}
	script := fmt.Sprintf(`#!/bin/sh
echo "$@" >> %q
%swhile [ "$#" -gt 0 ]; do
  if [ "$1" = "--local-dir" ]; then
    shift
    mkdir -p "$1"
  fi
  shift
done
`, logFile, tokenLine)
	if err := os.WriteFile(hfShim, []byte(script), 0o755); err != nil {
		t.Fatalf("write huggingface shim: %v", err)
	}
}

func mustWriteNoopHuggingFaceShim(t *testing.T, binDir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		hfShim := filepath.Join(binDir, "huggingface-cli.bat")
		if err := os.WriteFile(hfShim, []byte("@echo off\r\nexit /b 0\r\n"), 0o755); err != nil {
			t.Fatalf("write huggingface shim: %v", err)
		}
		return
	}
	hfShim := filepath.Join(binDir, "huggingface-cli")
	if err := os.WriteFile(hfShim, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write huggingface shim: %v", err)
	}
}

func TestRunClonePinnedCommitAndTag(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)

	fallbackRemote := createBareRepo(t, remotes, "fallback-repo")
	targetRemote := createBareRepo(t, remotes, "pinned-repo", "feature")

	// Add a second commit and a tag on the non-default "feature" branch, then advance it further.
	work := filepath.Join(tmp, "seed")
	runGit(t, tmp, "clone", targetRemote, work)
	runGit(t, work, "config", "user.email", "test@example.com")
	runGit(t, work, "config", "user.name", "Test")
	runGit(t, work, "checkout", "feature")
	mustWriteFile(t, filepath.Join(work, "v1.txt"), "v1\n")
	runGit(t, work, "add", "v1.txt")
	runGit(t, work, "commit", "-m", "v1 on feature")
	pinnedSHA := strings.TrimSpace(runGit(t, work, "rev-parse", "HEAD"))
	runGit(t, work, "tag", "v1.0.0")
	runGit(t, work, "tag", "feature", pinnedSHA)
	mustWriteFile(t, filepath.Join(work, "v2.txt"), "v2\n")
	runGit(t, work, "add", "v2.txt")
	runGit(t, work, "commit", "-m", "v2 on feature")
	// A nested branch with the tag's final component must not shadow that tag.
	runGit(t, work, "branch", "nested/v1.0.0", "HEAD")
	runGit(t, work, "push", "origin", "refs/heads/feature", "refs/heads/nested/v1.0.0", "--tags")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, fallbackRemote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), strings.Join([]string{
		targetRemote + "@" + pinnedSHA + " by-sha",
		targetRemote + "@v1.0.0 by-tag",
		targetRemote + "@" + pinnedSHA[:10] + " by-short-sha",
		"file://" + targetRemote + "@" + pinnedSHA + " by-sha-depth --depth 1",
		"file://" + targetRemote + "@" + pinnedSHA[:10] + " by-short-sha-depth --depth 2",
		targetRemote + "@feature by-branch-tag-name",
		"",
	}, "\n"))

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	if err := runClone([]string{"-f", "repos.list"}); err != nil {
		t.Fatalf("runClone returned error: %v", err)
	}

	for _, dir := range []string{"by-sha", "by-tag", "by-short-sha", "by-sha-depth", "by-short-sha-depth"} {
		cloneDir := filepath.Join(projectDir, dir)
		assertDirExists(t, cloneDir)
		def, err := remoteDefault(targetRemote)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(runGit(t, cloneDir, "config", "--get-all", "remote.origin.fetch")); got != branchRefspec(def) {
			t.Fatalf("%s fetches %q", dir, got)
		}
		runGit(t, cloneDir, "rev-parse", "--verify", "refs/remotes/origin/"+def)
		runGit(t, cloneDir, "fetch", "origin")
		gotSHA := strings.TrimSpace(runGit(t, cloneDir, "rev-parse", "HEAD"))
		if gotSHA != pinnedSHA {
			t.Fatalf("%s: expected HEAD %s, got %s", dir, pinnedSHA, gotSHA)
		}
		if _, err := os.Stat(filepath.Join(cloneDir, "v2.txt")); err == nil {
			t.Fatalf("%s: unexpected v2.txt from later commit", dir)
		}
		if got := strings.TrimSpace(runGit(t, cloneDir, "rev-parse", "--abbrev-ref", "HEAD")); got != "HEAD" {
			t.Fatalf("%s: expected detached HEAD, got %q", dir, got)
		}
	}
	if got := strings.TrimSpace(runGit(t, filepath.Join(projectDir, "by-branch-tag-name"), "rev-parse", "HEAD")); got == pinnedSHA {
		t.Fatalf("expected branch 'feature' to take precedence over tag of the same name")
	}
}

func TestRunCloneMissingCommitSHAFailsCleanly(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)

	fallbackRemote := createBareRepo(t, remotes, "fallback-repo")
	targetRemote := createBareRepo(t, remotes, "target-repo")

	projectDir := filepath.Join(tmp, "workspace")
	mustInitWorkspaceRepo(t, projectDir, fallbackRemote)
	mustWriteFile(t, filepath.Join(projectDir, "repos.list"), targetRemote+"@deadbeef1234 missing-sha\n")

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	if err := os.Chdir(projectDir); err != nil {
		t.Fatalf("chdir project dir: %v", err)
	}

	stderr := captureStderr(t, func() {
		err = runClone([]string{"-f", "repos.list"})
	})
	if err == nil {
		t.Fatalf("expected error for non-existent commit SHA, got nil")
	}
	if !strings.Contains(stderr, "full 40-character SHA") {
		t.Fatalf("expected guidance to use full SHA, got stderr %q", stderr)
	}
	if _, err := os.Stat(filepath.Join(projectDir, "missing-sha")); err == nil {
		t.Fatalf("expected failed commit clone directory to be cleaned up")
	}
}

func TestCreateWorktreeRemoteFullSHAAndBranchTagPrecedence(t *testing.T) {
	enableBareRepoAccess(t)

	tmp := t.TempDir()
	remotes := filepath.Join(tmp, "remotes")
	mustMkdir(t, remotes)
	remote := createBareRepo(t, remotes, "worktree-pins", "feature")
	seed := filepath.Join(remotes, "worktree-pins-seed")
	runGit(t, seed, "tag", "feature", "feature^")
	runGit(t, seed, "tag", "v1.0.0", "refs/heads/feature")
	tagSHA := strings.TrimSpace(runGit(t, seed, "rev-parse", "refs/tags/v1.0.0"))
	mustWriteFile(t, filepath.Join(seed, "feature.txt"), "latest feature\n")
	runGit(t, seed, "add", "feature.txt")
	runGit(t, seed, "commit", "-m", "latest feature commit")
	pinnedSHA := strings.TrimSpace(runGit(t, seed, "rev-parse", "HEAD"))
	runGit(t, seed, "branch", "nested/v1.0.0", "HEAD")
	runGit(t, seed, "push", "origin", "refs/heads/feature", "refs/heads/nested/v1.0.0", "--tags")

	projectDir := filepath.Join(tmp, "workspace")
	base := filepath.Join(projectDir, "worktree-pins")
	mustMkdir(t, projectDir)
	defaultBranch := strings.TrimSpace(runGit(t, "", "--git-dir", remote, "symbolic-ref", "--short", "HEAD"))
	runGit(t, "", "clone", "--single-branch", "--branch", defaultBranch, "file://"+remote, base)
	s := state{baseDir: projectDir}
	addWorktree := func(ref string) error {
		_, err := s.createWorktreeForBranch(base, ref, "", &worktreePlan{refs: []string{ref}})
		return err
	}

	if err := addWorktree(pinnedSHA[:10]); err == nil {
		t.Fatalf("expected unavailable abbreviated SHA to fail")
	} else if !strings.Contains(err.Error(), "full 40-character SHA") {
		t.Fatalf("expected guidance to use full SHA, got %v", err)
	}

	if err := addWorktree(pinnedSHA); err != nil {
		t.Fatalf("expected remote full SHA worktree to succeed: %v", err)
	}
	shaWorktree := filepath.Join(projectDir, "worktree-pins-"+pinnedSHA)
	if got := strings.TrimSpace(runGit(t, shaWorktree, "rev-parse", "HEAD")); got != pinnedSHA {
		t.Fatalf("expected worktree HEAD %s, got %s", pinnedSHA, got)
	}

	// A local-only tag named after the abbreviation must not hijack a commit pin.
	runGit(t, base, "tag", pinnedSHA[:10], "HEAD")
	if err := addWorktree(pinnedSHA[:10]); err != nil {
		t.Fatalf("expected locally resolvable abbreviated SHA worktree to succeed: %v", err)
	}
	shortSHAWorktree := filepath.Join(projectDir, "worktree-pins-"+pinnedSHA[:10])
	if got := strings.TrimSpace(runGit(t, shortSHAWorktree, "rev-parse", "HEAD")); got != pinnedSHA {
		t.Fatalf("expected abbreviated-SHA worktree HEAD %s, got %s", pinnedSHA, got)
	}

	if err := addWorktree("feature"); err != nil {
		t.Fatalf("expected branch to take precedence over same-named tag: %v", err)
	}
	branchWorktree := filepath.Join(projectDir, "worktree-pins-feature")
	if got := strings.TrimSpace(runGit(t, branchWorktree, "rev-parse", "HEAD")); got != pinnedSHA {
		t.Fatalf("expected branch worktree HEAD %s, got %s", pinnedSHA, got)
	}

	if err := addWorktree("v1.0.0"); err != nil {
		t.Fatalf("expected exact tag to take precedence over nested branch: %v", err)
	}
	tagWorktree := filepath.Join(projectDir, "worktree-pins-v1.0.0")
	if got := strings.TrimSpace(runGit(t, tagWorktree, "rev-parse", "HEAD")); got != tagSHA {
		t.Fatalf("expected tag worktree HEAD %s, got %s", tagSHA, got)
	}
	if got := strings.TrimSpace(runGit(t, tagWorktree, "rev-parse", "--abbrev-ref", "HEAD")); got != "HEAD" {
		t.Fatalf("expected detached tag worktree, got %q", got)
	}
}

func TestResolveCommitRejectsNonCommitObjects(t *testing.T) {
	enableBareRepoAccess(t)
	tmp := t.TempDir()
	createBareRepo(t, tmp, "pin-types")
	seed := filepath.Join(tmp, "pin-types-seed")
	runGit(t, seed, "tag", "-a", "annotated", "-m", "tag message")
	tagSHA := strings.TrimSpace(runGit(t, seed, "rev-parse", "refs/tags/annotated"))
	if _, err := resolveCommit(seed, tagSHA); err == nil {
		t.Fatal("expected annotated tag object SHA to be rejected as a commit pin")
	}
	commitSHA := strings.TrimSpace(runGit(t, seed, "rev-parse", "HEAD"))
	for _, ref := range []string{commitSHA, commitSHA[:10], strings.ToUpper(commitSHA)} {
		got, err := resolveCommit(seed, ref)
		if err != nil || got != commitSHA {
			t.Fatalf("resolveCommit(%q) = %q, %v; want %s", ref, got, err, commitSHA)
		}
	}
}
