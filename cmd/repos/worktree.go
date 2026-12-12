package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/MiguelRodo/repos/v2/internal/gitcmd"
)

// Consecutive worktrees share their preceding checkout, even when the same
// remote occurs elsewhere in the list as an independent clone.
type worktreePlan struct {
	refs, extras  []string
	depth         int
	defaultBranch string
	heads         map[string]bool
}

func (p *worktreePlan) add(base, tree instruction) error {
	for _, line := range []instruction{base, tree} {
		if line.allBranches || line.fetchMode == "all" || line.fetchMode == "deferred" || line.fetchMode == "single" {
			return fmt.Errorf("shared worktrees require --fetch-default or --fetch-branches on both the base and worktree lines")
		}
	}
	if len(p.refs) == 0 {
		p.extras = fetchExtras(base.fetchMode)
		p.depth = base.depth
	}
	_, ref := splitRepoSpec(tree.repoSpec)
	p.refs = append(p.refs, ref)
	p.extras = append(p.extras, fetchExtras(tree.fetchMode)...)
	return nil
}

// Resolve and fetch only once, after skip checks so reruns leave existing
// checkouts and their configuration alone. Tags and commits are pinned separately.
func (p *worktreePlan) fetch(base string) error {
	if p.heads != nil {
		return nil
	}
	def, err := remoteDefaultIn(base, "origin")
	if err != nil {
		return err
	}
	args := []string{"ls-remote", "--heads", "origin"}
	for _, ref := range p.refs {
		args = append(args, "refs/heads/"+ref)
	}
	out, err := gitcmd.RunGit(base, args...)
	if err != nil {
		return err
	}
	heads := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		if _, branch, ok := strings.Cut(line, "\trefs/heads/"); ok {
			heads[branch] = true
		}
	}
	branches := append([]string{def}, p.extras...)
	for _, ref := range p.refs {
		if heads[ref] {
			branches = append(branches, ref)
		}
	}
	branches = uniqueBranches(branches...)
	// Never shorten the history of a pre-existing full checkout.
	if p.depth > 0 {
		shallow, err := gitcmd.RunGit(base, "rev-parse", "--is-shallow-repository")
		if err != nil {
			return err
		}
		if shallow != "true" {
			p.depth = 0
		}
	}
	if err := fetchBranches(base, p.depth, branches); err != nil {
		return err
	}
	if err := trackWorktreeBranches(base, branches); err != nil {
		return err
	}
	p.defaultBranch, p.heads = def, heads
	return nil
}

func trackWorktreeBranches(base string, branches []string) error {
	out, err := gitcmd.RunGit(base, "config", "--get-all", "remote.origin.fetch")
	if err != nil {
		return err
	}
	config := strings.Split(out, "\n")
	if slices.Contains(config, branchRefspec("*")) {
		return nil
	}
	var missing []string
	for _, branch := range branches {
		if !slices.Contains(config, branchRefspec(branch)) {
			missing = append(missing, branch)
		}
	}
	if len(missing) > 0 {
		_, err = gitcmd.RunGit(base, append([]string{"remote", "set-branches", "--add", "origin"}, missing...)...)
	}
	return err
}

func pushWorktreeBranch(dest, branch string) error {
	if _, err := gitcmd.RunGit(dest, "push", "-u", "origin", "--", "HEAD:"+branch); err != nil {
		return err
	}
	if err := trackWorktreeBranches(dest, []string{branch}); err != nil {
		return err
	}
	return fetchBranches(dest, 0, []string{branch})
}
