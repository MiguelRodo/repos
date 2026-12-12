package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestrictedFetch(t *testing.T) {
	enableBareRepoAccess(t)
	root := t.TempDir()
	remote := createBareRepo(t, root, "courses", "course", "other", "extra")
	seed := filepath.Join(root, "courses-seed")
	runGit(t, remote, "branch", "trunk", "HEAD")
	runGit(t, remote, "symbolic-ref", "HEAD", "refs/heads/trunk")
	workspace := filepath.Join(root, "workspace")
	mustInitWorkspaceRepo(t, workspace, remote)
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir(workspace); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	mustWriteFile(t, "repos.list", strings.Join([]string{
		remote + "@course selected",
		remote + " plain",
		remote + "@course one --fetch-single",
		remote + "@course more --fetch-branches=extra,trunk,extra,course --depth 1",
		remote + "@course all --fetch-all",
		remote + "@course later --fetch-all-deferred",
	}, "\n"))
	if err := runClone(nil); err != nil {
		t.Fatal(err)
	}
	check := func(dir string, names ...string) {
		t.Helper()
		refs := strings.Fields(runGit(t, dir, "for-each-ref", "--format=%(refname:strip=3)", "refs/remotes/origin"))
		if len(refs) > 0 && refs[0] == "HEAD" {
			refs = refs[1:]
		}
		if strings.Join(refs, ",") != strings.Join(names, ",") {
			t.Fatalf("%s refs %v, want %v", dir, refs, names)
		}
	}
	check("selected", "course", "trunk")
	check("plain", "trunk")
	check("one", "course")
	check("more", "course", "extra", "trunk")
	check("later", "course")
	for _, dir := range []string{"all", "later"} {
		if dir == "later" {
			runGit(t, dir, "fetch")
		}
		runGit(t, dir, "rev-parse", "--verify", "refs/remotes/origin/other")
	}
	if strings.TrimSpace(runGit(t, "more", "rev-parse", "--is-shallow-repository")) != "true" {
		t.Fatal("missing shallow boundary")
	}
	if strings.TrimSpace(runGit(t, "selected", "rev-parse", "--abbrev-ref", "@{upstream}")) != "origin/course" {
		t.Fatal("missing course upstream")
	}
	config := func() string {
		return strings.TrimSpace(runGit(t, "selected", "config", "--get-all", "remote.origin.fetch"))
	}
	before := config()
	if before != branchRefspec("course")+"\n"+branchRefspec("trunk") {
		t.Fatalf("unexpected config %q", before)
	}
	for _, name := range []string{"course", "trunk", "other"} {
		runGit(t, seed, "fetch", "origin")
		runGit(t, seed, "checkout", name)
		mustWriteFile(t, filepath.Join(seed, name+".txt"), name)
		runGit(t, seed, "add", ".")
		runGit(t, seed, "commit", "-m", "advance "+name)
		runGit(t, seed, "push", "origin", name)
	}
	runGit(t, "selected", "fetch")
	check("selected", "course", "trunk")
	for _, name := range []string{"course", "trunk"} {
		if runGit(t, remote, "rev-parse", name) != runGit(t, "selected", "rev-parse", "origin/"+name) {
			t.Fatalf("%s stale", name)
		}
	}
	if exec.Command("git", "-C", "selected", "cat-file", "-e", strings.TrimSpace(runGit(t, remote, "rev-parse", "other"))).Run() == nil {
		t.Fatal("unrelated commit downloaded")
	}
	runGit(t, "selected", "pull", "--ff-only")
	runGit(t, "selected", "config", "user.email", "test@example.com")
	runGit(t, "selected", "config", "user.name", "Test")
	runGit(t, "selected", "merge", "--no-edit", "origin/trunk")
	runGit(t, "selected", "fetch", "origin", "refs/heads/extra")
	runGit(t, "selected", "merge", "--no-edit", "-X", "ours", "FETCH_HEAD")
	if config() != before {
		t.Fatal("one-off merge widened selection")
	}
	runGit(t, "selected", "remote", "set-branches", "origin", "*")
	runGit(t, "selected", "fetch", "origin")
	runGit(t, "selected", "rev-parse", "--verify", "origin/other")
	mustWriteFile(t, filepath.Join("selected", "README.md"), "dirty")
	if err := runClone([]string{"--fetch-single", "--force"}); err != nil {
		t.Fatal(err)
	}
	if config() != branchRefspec("*") || !strings.Contains(runGit(t, "selected", "status", "--porcelain"), "README.md") {
		t.Fatal("rerun modified config or dirty files")
	}
	for _, args := range [][]string{{"--fetch-branches=bad*"}, {"--fetch-branches=trunk,"}, {"--fetch-branches=-x"}, {"--fetch-branches=src:dst"}} {
		if runClone(args) == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	mustWriteFile(t, "repos.list", remote+"@course invalid\n")
	if runClone([]string{"--fetch-branches=missing"}) == nil {
		t.Fatal("missing extra accepted")
	}
	runGit(t, remote, "symbolic-ref", "HEAD", "refs/heads/gone")
	if runClone(nil) == nil {
		t.Fatal("unresolved HEAD accepted")
	}
	if err := runClone([]string{"--fetch-single"}); err != nil {
		t.Fatal(err)
	}
}
