package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/MiguelRodo/repos/v2/internal/gitcmd"
)

func remoteDefaultIn(repo, remote string) (string, error) {
	out, err := gitcmd.RunGit(repo, "ls-remote", "--symref", "--", remote, "HEAD")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(out, "\n") {
		ref, name, _ := strings.Cut(line, "\t")
		if branch, ok := strings.CutPrefix(ref, "ref: refs/heads/"); ok && name == "HEAD" {
			return branch, validateBranch(branch)
		}
	}
	return "", fmt.Errorf("cannot resolve remote symbolic HEAD on %s; specify a branch with --fetch-single", gitcmd.SanitizeURL(remote))
}

func remoteDefault(remote string) (string, error) { return remoteDefaultIn("", remote) }

func fetchExtras(mode string) []string {
	if names, ok := strings.CutPrefix(mode, "branches="); ok {
		return strings.Split(names, ",")
	}
	return nil
}

func uniqueBranches(branches ...string) []string {
	seen := map[string]bool{}
	var result []string
	for _, branch := range branches {
		if branch != "" && !seen[branch] {
			seen[branch] = true
			result = append(result, branch)
		}
	}
	return result
}

func branchRefspec(branch string) string {
	return "+refs/heads/" + branch + ":refs/remotes/origin/" + branch
}

func fetchBranches(repo string, depth int, branches []string) error {
	if len(branches) == 0 {
		return nil
	}
	args := []string{"fetch", "--no-prune"}
	if depth > 0 {
		args = append(args, "--depth", strconv.Itoa(depth))
	}
	args = append(args, "origin")
	for _, branch := range branches {
		if err := validateBranch(branch); err != nil {
			return err
		}
		args = append(args, branchRefspec(branch))
	}
	_, err := gitcmd.RunGit(repo, args...)
	return err
}

// Git servers accept full object IDs only. Resolve abbreviated pins in a
// disposable repository so unrelated branches never become tracking refs.
func expandCommit(remote, ref string, depth int) (string, error) {
	if isFullCommitSHA(ref) {
		return strings.ToLower(ref), nil
	}
	tmp, err := os.MkdirTemp("", "repos-pin-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	args := []string{"clone", "--bare", "--no-local", "--filter=tree:0"}
	if depth > 0 {
		args = append(args, "--no-single-branch", "--depth", strconv.Itoa(depth))
	}
	if _, err := gitcmd.RunGit("", append(args, "--", remote, tmp)...); err != nil {
		return "", err
	}
	sha, err := resolveCommit(tmp, ref)
	if err != nil {
		return "", fmt.Errorf("abbreviated commit SHA %q is missing or ambiguous; use the full 40-character SHA to pin a remote commit", ref)
	}
	return sha, nil
}

func cloneCommit(remote, dest, ref string, depth int) (err error) {
	sha, err := expandCommit(remote, ref, depth)
	if err != nil {
		return err
	}
	// Only clean up a directory we created ourselves.
	if err := os.Mkdir(dest, 0755); err == nil {
		defer func() {
			if err != nil {
				_ = os.RemoveAll(dest)
			}
		}()
	} else if !os.IsExist(err) || isNonEmptyDir(dest) {
		return err
	}
	if _, err := gitcmd.RunGit("", "init", "--", dest); err != nil {
		return err
	}
	if _, err := gitcmd.RunGit(dest, "remote", "add", "origin", "--", remote); err != nil {
		return err
	}
	// A strict pin has no branch to track. Persist only its literal object ID.
	if _, err := gitcmd.RunGit(dest, "config", "--replace-all", "remote.origin.fetch", sha); err != nil {
		return err
	}
	args := []string{"fetch"}
	if depth > 0 {
		args = append(args, "--depth", strconv.Itoa(depth))
	}
	if _, err := gitcmd.RunGit(dest, append(args, "origin", sha)...); err != nil {
		return fmt.Errorf("commit %q not found on %q: %w", ref, gitcmd.SanitizeURL(remote), err)
	}
	resolved, err := resolveCommit(dest, sha)
	if err != nil {
		return err
	}
	_, err = gitcmd.RunGit(dest, "checkout", "--detach", resolved)
	return err
}
