package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWorktreeFetchUnion(t *testing.T) {
	enableBareRepoAccess(t)
	tmp := t.TempDir()
	remote := createBareRepo(t, tmp, "courses", "trunk", "math", "stats", "reading", "unused")
	runGit(t, "", "--git-dir", remote, "symbolic-ref", "HEAD", "refs/heads/trunk")
	dir := filepath.Join(tmp, "project")
	mustInitWorkspaceRepo(t, dir, createBareRepo(t, tmp, "workspace"))
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })

	list := filepath.Join(dir, "repos.list")
	for _, flag := range []string{"--fetch-single", "--fetch-all", "--fetch-all-deferred", "--all-branches"} {
		for _, content := range []string{remote + " " + flag + "\n@math --worktree", remote + "\n@math --worktree " + flag} {
			mustWriteFile(t, list, content+"\n")
			if err := runClone(nil); err == nil || !strings.Contains(err.Error(), "shared worktrees") {
				t.Fatalf("expected incompatible policy for %q, got %v", content, err)
			}
		}
	}
	if _, err := os.Stat("courses"); !os.IsNotExist(err) {
		t.Fatal("conflicting policies must fail before cloning")
	}

	courses := remote + "\n@math --worktree\n@stats --worktree --fetch-branches=reading,math,trunk\n"
	mustWriteFile(t, list, courses)
	if err := runClone([]string{"--depth", "1"}); err != nil {
		t.Fatal(err)
	}
	config := strings.Fields(runGit(t, "courses", "config", "--get-all", "remote.origin.fetch"))
	slices.Sort(config)
	if !slices.Equal(config, []string{branchRefspec("math"), branchRefspec("reading"), branchRefspec("stats"), branchRefspec("trunk")}) {
		t.Fatalf("unexpected shared fetch spec %v", config)
	}
	if got := strings.Fields(runGit(t, "courses", "for-each-ref", "--format=%(refname:strip=3)", "refs/remotes/origin")); !slices.Contains(got, "reading") || slices.Contains(got, "unused") {
		t.Fatalf("unexpected remote branches %v", got)
	}
	for _, course := range []string{"math", "stats"} {
		if got := strings.TrimSpace(runGit(t, "courses-"+course, "rev-list", "--count", "HEAD")); got != "1" {
			t.Fatalf("expected shallow worktree, got %s commits", got)
		}
		if got := strings.TrimSpace(runGit(t, "courses-"+course, "rev-parse", "--abbrev-ref", "@{upstream}")); got != "origin/"+course {
			t.Fatalf("wrong upstream for %s: %s", course, got)
		}
	}

	// A newly published course starts at the actual remote default and is tracked.
	mustWriteFile(t, list, remote+"\n@new-course --worktree\n")
	if err := runClone([]string{"--create"}); err != nil {
		t.Fatal(err)
	}
	if got := runGit(t, "courses-new-course", "rev-parse", "@{upstream}"); got != runGit(t, "courses", "rev-parse", "origin/trunk") {
		t.Fatalf("new course does not track its published branch at the default commit: %s", got)
	}

	// A re-run preserves both local edits and the user's new fetch policy.
	mustWriteFile(t, list, courses)
	mustWriteFile(t, "courses-math/README.md", "pending edits\n")
	runGit(t, "courses", "remote", "set-branches", "origin", "*")
	if err := runClone(nil); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(runGit(t, "courses", "config", "--get-all", "remote.origin.fetch")); got != branchRefspec("*") {
		t.Fatalf("overwrote custom config: %s", got)
	}
	if got, err := os.ReadFile("courses-math/README.md"); err != nil || string(got) != "pending edits\n" {
		t.Fatalf("lost local changes: %s, %v", got, err)
	}

	// Adding a worktree to an existing wildcard clone must still fetch narrowly.
	mustWriteFile(t, list, remote+"\n@reading --worktree\n")
	if err := runClone(nil); err != nil {
		t.Fatal(err)
	}
	if got := runGit(t, "courses", "for-each-ref", "refs/remotes/origin/unused"); got != "" {
		t.Fatalf("worktree fetched unrelated branch: %s", got)
	}
}
