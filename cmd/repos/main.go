package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/MiguelRodo/actions/selfupdate"
	"github.com/MiguelRodo/repos/v2/internal/gitcmd"
	"github.com/MiguelRodo/repos/v2/internal/parser"
)

type counters struct {
	total        int
	clonedFull   int
	clonedBranch int
	worktrees    int
	skipped      int
	errors       int
}

type state struct {
	startDir              string
	baseDir               string
	reposFile             string
	debug                 bool
	debugWriter           io.Writer
	allowCreate           bool
	globalWorktree        bool
	globalWorktreeForced  bool
	globalFetchMode       string
	globalFetchModeForced bool
	globalDepth           int
	globalDepthForced     bool
	cliWorktreeSet        bool
	cliFetchModeSet       bool
	cliDepthSet           bool
	cliForce              bool
	currentRepoHTTPS      string
	fallbackRepoHTTPS     string
	cloneDest             string
	seenRemoteLocal       map[string]string
	plan                  map[string]planInfo
	lines                 []cloneLine
	counts                counters
}

type cloneLine struct {
	text string
	instruction
	worktrees *worktreePlan
	earlyBase bool
}

type planInfo struct {
	full     instruction
	baseName string
	refCount int
}

type instruction struct {
	repoSpec    string
	repoType    string
	targetDir   string
	allBranches bool
	isWorktree  bool
	isAtBranch  bool
	dontRun     bool
	fetchMode   string
	depth       int
}

var version = "dev"

var ownerRepoRegex = regexp.MustCompile(`^[^/]+/[^/]+$`)

const (
	repoTypeGit         = "git"
	repoTypeHuggingFace = "huggingface"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	sub := os.Args[1]
	switch sub {
	case "self-update":
		if err := selfupdate.Run("repos", "repos", version, os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "clone":
		if err := runClone(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "workspace":
		if err := runWorkspace(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "install-r-deps":
		if err := runInstallRDeps(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "codespaces", "codespaces-auth":
		fmt.Fprintln(os.Stderr, "Error: command removed; use 'repos codespace'")
		os.Exit(1)
	case "codespace":
		if err := runCodespacesAuth(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "run":
		if err := runRun(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "create":
		if err := runCreate(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "version", "--version", "-v":
		fmt.Printf("repos version %s\n", version)
		os.Exit(0)
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "Error: unknown command '%s'\n\n", sub)
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`Usage: repos <command> [options]

Commands:
  clone             Clone repositories listed in repos.list into current directory
  workspace         Manage VS Code .code-workspace files
  install-r-deps    Install R dependencies for managed repositories
  codespace         Update devcontainer.json with codespaces permissions for managed repositories
  run               Execute a command inside each repository from repos.list
  create            Create missing GitHub repositories from repos.list
  self-update       Update a standalone install [--check] [--version X.Y.Z] or --rollback
  version           Print the version number

Run 'repos <command> --help' for more information.
`)
}

func cloneUsage() {
	fmt.Print(`Usage: repos clone [--file <repo-list>] [--debug] [--debug-file [file]] [--worktree] [--create]
                   [--fetch-default|--fetch-branches=a,b|--fetch-single|--fetch-all-deferred|--fetch-all]
                   [--depth <n>]
                   [--force]

Fetch modes:
  --fetch-default        track the selected branch and remote default (new default)
  --fetch-branches=a,b   also track a and b
  --fetch-all-deferred   old default: clone one ref, then track all branches
  --fetch-single         keep strict single-branch refspec
  --fetch-all            full clone of all branches
  --depth <n>            opt-in shallow clone depth (must be > 0)

Existing clones keep their settings. Inside a clone:
  Merge once:   git fetch origin refs/heads/other && git merge FETCH_HEAD
  Track one:    git remote set-branches --add origin other && git fetch origin
  Track all:    git remote set-branches origin '*' && git fetch origin
Shared worktrees combine branches and accept --fetch-default or --fetch-branches.

Precedence:
  Per-line flags override global defaults by default.
  Use --force to enforce CLI global flags over per-line overrides.

Branch creation:
  Missing remote branches are not created by default.
  Use --create to create and push missing branches requested in repos.list.
`)
}

func (s *state) dbg(format string, args ...any) {
	if s.debug {
		w := s.debugWriter
		if w == nil {
			w = os.Stderr
		}
		fmt.Fprintf(w, "[DEBUG clone-go] "+format+"\n", args...)
	}
}

func (s *state) initFallback() error {
	remote, err := getCurrentRepoRemoteHTTPS(s.startDir)
	if err != nil {
		// If Git fails (e.g., due to ownership or missing .git folder),
		// guess the fallback remote from repos.list instead of crashing.
		f, ferr := os.Open(s.reposFile)
		if ferr == nil {
			base := filepath.Base(s.startDir)
			var firstRemote string
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				line := trimLine(sc.Text())
				if line == "" || strings.HasPrefix(line, "@") || lineIsGlobalFlagsOnly(line) {
					continue
				}
				repoURL, _ := splitRepoSpec(strings.Fields(line)[0])
				httpsURL := specToHTTPS(repoURL)

				if firstRemote == "" {
					firstRemote = httpsURL
				}
				_, repoDir, perr := parseRepoURL(repoURL)
				if perr == nil && repoDir == base {
					remote = httpsURL
					err = nil
					break
				}
			}
			f.Close()

			// If the directory name didn't match anything, default to the very first repo
			if err != nil && firstRemote != "" {
				remote = firstRemote
				err = nil
			}
		}

		if err != nil {
			return err
		}
	}
	s.currentRepoHTTPS = remote
	s.fallbackRepoHTTPS = remote
	s.seenRemoteLocal[remote] = s.startDir
	return nil
}

func getCurrentRepoRemoteHTTPS(dir string) (string, error) {
	if _, err := gitcmd.RunGit(dir, "rev-parse", "--is-inside-work-tree"); err != nil {
		return "", errors.New("error: not inside a Git working tree; cannot derive fallback repo")
	}
	var remoteURL string
	if out, err := gitcmd.RunGit(dir, "remote", "get-url", "--push", "--", "origin"); err == nil {
		remoteURL = out
	} else if out, err := gitcmd.RunGit(dir, "remote", "get-url", "--", "origin"); err == nil {
		remoteURL = out
	} else {
		remotes, err := gitcmd.RunGit(dir, "remote")
		if err != nil || strings.TrimSpace(remotes) == "" {
			return "", errors.New("error: no Git remotes found in the current repository")
		}
		first := strings.Fields(remotes)[0]
		if out, err := gitcmd.RunGit(dir, "remote", "get-url", "--push", "--", first); err == nil {
			remoteURL = out
		} else if out, err := gitcmd.RunGit(dir, "remote", "get-url", "--", first); err == nil {
			remoteURL = out
		}
	}
	if remoteURL == "" {
		return "", errors.New("error: no Git remotes found in the current repository")
	}
	if strings.Contains(remoteURL, "..") {
		return "", fmt.Errorf("error: current repository remote contains path traversal: %s", gitcmd.SanitizeURL(remoteURL))
	}
	n := normaliseRemoteToHTTPS(remoteURL)
	if strings.Contains(n, "..") {
		return "", fmt.Errorf("error: current repository remote contains path traversal: %s", n)
	}
	return n, nil
}

func normaliseRemoteToHTTPS(url string) string {
	return parser.NormaliseRemoteToHTTPS(url)
}

func specToHTTPS(spec string) string {
	return parser.SpecToHTTPS(spec)
}

func splitRepoSpec(spec string) (string, string) {
	return parser.SplitRepoSpec(spec)
}

// sanitizeBranchName converts a branch name into a filesystem-safe suffix
// by replacing "/" with "-" (for directory names only, not git refs).
func sanitizeBranchName(branch string) string {
	return parser.SanitizeBranchName(branch)
}

func isWindowsAbsPath(s string) bool {
	return parser.IsWindowsAbsPath(s)
}

func trimLine(line string) string {
	t := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
	if t == "" || strings.HasPrefix(t, "#") {
		return ""
	}
	if i := strings.Index(t, " #"); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	return strings.TrimSpace(t)
}

func lineIsGlobalFlagsOnly(line string) bool { return parser.LineIsGlobalFlagsOnly(line) }

func (s *state) applyGlobalFlagsFromFile() error {
	f, err := os.Open(s.reposFile)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := trimLine(sc.Text())
		if line == "" {
			continue
		}
		if !lineIsGlobalFlagsOnly(line) {
			continue
		}
		parts := strings.Fields(line)
		lineForce := false
		for _, tok := range parts {
			if tok == "--force" {
				lineForce = true
				break
			}
		}
		for i := 0; i < len(parts); i++ {
			tok := parts[i]
			if depth, next, ok, derr := parser.ParseDepthToken(parts, i); ok {
				if derr != nil {
					return derr
				}
				if !s.cliDepthSet {
					s.globalDepth = depth
					s.globalDepthForced = lineForce
				}
				i = next
				continue
			}
			if mode, err := parser.FetchModeFlag(tok); err != nil {
				return err
			} else if mode != "" && !s.cliFetchModeSet {
				s.globalFetchMode = mode
				s.globalFetchModeForced = lineForce
			}
			if tok == "--worktree" && !s.cliWorktreeSet {
				s.globalWorktree = true
				if lineForce {
					s.globalWorktreeForced = true
				}
			}
		}
	}
	return sc.Err()
}

func validateBranch(branch string) error {
	if branch == "" || strings.HasPrefix(branch, "-") {
		return fmt.Errorf("error: '%s' is not a valid Git branch name", branch)
	}
	_, err := gitcmd.RunGit("", "check-ref-format", "--allow-onelevel", branch)
	if err != nil {
		return fmt.Errorf("error: '%s' is not a valid Git branch name", branch)
	}
	return nil
}

func validateTargetDir(target string) error {
	if target == "" {
		return nil
	}
	if strings.HasPrefix(target, "/") || strings.HasPrefix(target, `\\`) || isWindowsAbsPath(target) || strings.Contains(target, "..") || strings.HasPrefix(target, "-") {
		return fmt.Errorf("error: target directory cannot be absolute, contain '..', or start with a hyphen: %s", target)
	}
	return nil
}

func (s *state) parseEffectiveLine(trimmed string, fallbackHTTPS string) (instruction, error) {
	ins := instruction{fetchMode: s.globalFetchMode, depth: s.globalDepth}
	ignoreLineFlags := s.cliForce
	worktreeLocked := s.globalWorktreeForced
	fetchModeLocked := s.globalFetchModeForced
	depthLocked := s.globalDepthForced
	parts := strings.Fields(trimmed)
	if len(parts) == 0 {
		return ins, nil
	}
	first := parts[0]
	rest := parts[1:]

	if strings.HasPrefix(first, "@") {
		branch := strings.TrimPrefix(first, "@")
		repoType := repoTypeFromSpec(fallbackHTTPS)
		if repoType != repoTypeHuggingFace {
			if err := validateBranch(branch); err != nil {
				return ins, err
			}
		} else if branch == "" {
			return ins, errors.New("missing branch/revision")
		}
		useWorktree := s.globalWorktree
		for i := 0; i < len(rest); i++ {
			tok := rest[i]
			if depth, next, ok, derr := parser.ParseDepthToken(rest, i); ok {
				if derr != nil {
					return ins, derr
				}
				if repoType == repoTypeHuggingFace {
					fmt.Fprintf(os.Stderr, "Warning: '--depth' ignored on huggingface line: %s\n", trimmed)
				} else if !ignoreLineFlags && !depthLocked {
					ins.depth = depth
				}
				i = next
				continue
			}
			if mode, err := parser.FetchModeFlag(tok); err != nil {
				return ins, err
			} else if mode != "" {
				if repoType == repoTypeHuggingFace {
					fmt.Fprintf(os.Stderr, "Warning: %q ignored on huggingface line: %s\n", tok, trimmed)
				} else if !ignoreLineFlags && !fetchModeLocked {
					ins.fetchMode = mode
				}
				continue
			}
			switch tok {
			case "--dont-run":
				ins.dontRun = true
			case "-w", "--worktree":
				if repoType == repoTypeHuggingFace {
					fmt.Fprintf(os.Stderr, "Warning: %q ignored on huggingface line: %s\n", tok, trimmed)
				} else if !ignoreLineFlags && !worktreeLocked {
					useWorktree = true
				}
			case "-a", "--all-branches":
				if repoType == repoTypeHuggingFace {
					fmt.Fprintf(os.Stderr, "Warning: %q ignored on huggingface line: %s\n", tok, trimmed)
				} else if !ignoreLineFlags && !fetchModeLocked {
					ins.allBranches = true
				}
			case "--public", "--private", "--codespaces", "--force":
			default:
				if strings.HasPrefix(tok, "-") {
					return ins, fmt.Errorf("error: unknown option '%s' on line: %s", tok, trimmed)
				}
				if ins.targetDir != "" {
					return ins, fmt.Errorf("error: multiple target directories on one line: %s", trimmed)
				}
				ins.targetDir = tok
			}
		}
		if fallbackHTTPS == "" {
			return ins, fmt.Errorf("error: no fallback repo available for '%s'", trimmed)
		}
		if err := validateTargetDir(ins.targetDir); err != nil {
			return ins, err
		}
		ins.repoType = repoType
		ins.isWorktree = useWorktree && repoType != repoTypeHuggingFace
		ins.isAtBranch = true
		ins.repoSpec = fallbackHTTPS + "@" + branch
		if ins.fetchMode == "all" {
			ins.allBranches = true
		}
		return ins, nil
	}

	repoURL, _ := splitRepoSpec(first)
	if strings.HasPrefix(repoURL, "-") || strings.Contains(repoURL, "..") {
		return ins, fmt.Errorf("error: repository spec cannot start with a hyphen or contain '..': %s", first)
	}
	ins.repoSpec = first
	ins.repoType = repoTypeFromSpec(repoURL)
	for i := 0; i < len(rest); i++ {
		tok := rest[i]
		if depth, next, ok, derr := parser.ParseDepthToken(rest, i); ok {
			if derr != nil {
				return ins, derr
			}
			if ins.repoType == repoTypeHuggingFace {
				fmt.Fprintf(os.Stderr, "Warning: '--depth' ignored on huggingface line: %s\n", trimmed)
			} else if !ignoreLineFlags && !depthLocked {
				ins.depth = depth
			}
			i = next
			continue
		}
		if mode, err := parser.FetchModeFlag(tok); err != nil {
			return ins, err
		} else if mode != "" {
			if ins.repoType == repoTypeHuggingFace {
				fmt.Fprintf(os.Stderr, "Warning: %q ignored on huggingface line: %s\n", tok, trimmed)
			} else if !ignoreLineFlags && !fetchModeLocked {
				ins.fetchMode = mode
			}
			continue
		}
		switch tok {
		case "--dont-run":
			ins.dontRun = true
		case "-a", "--all-branches":
			if ins.repoType == repoTypeHuggingFace {
				fmt.Fprintf(os.Stderr, "Warning: %q ignored on huggingface line: %s\n", tok, trimmed)
			} else if !ignoreLineFlags && !fetchModeLocked {
				ins.allBranches = true
			}
		case "-w", "--worktree":
			if ins.repoType == repoTypeHuggingFace {
				fmt.Fprintf(os.Stderr, "Warning: '--worktree' ignored on huggingface line: %s\n", trimmed)
			} else {
				fmt.Fprintf(os.Stderr, "Warning: '--worktree' ignored on clone line: %s\n", trimmed)
			}
		case "--public", "--private", "--codespaces", "--force":
		default:
			if strings.HasPrefix(tok, "-") {
				return ins, fmt.Errorf("error: unknown option '%s' on line: %s", tok, trimmed)
			}
			if ins.targetDir != "" {
				return ins, fmt.Errorf("error: multiple target directories on one line: %s", trimmed)
			}
			ins.targetDir = tok
		}
	}
	if ins.fetchMode == "all" {
		ins.allBranches = true
	}
	if err := validateTargetDir(ins.targetDir); err != nil {
		return ins, err
	}
	return ins, nil
}

func (s *state) planForward() error {
	f, err := os.Open(s.reposFile)
	if err != nil {
		return err
	}
	defer f.Close()

	fallback := s.currentRepoHTTPS
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		trimmed := trimLine(sc.Text())
		if trimmed == "" || lineIsGlobalFlagsOnly(trimmed) {
			continue
		}
		ins, err := s.parseEffectiveLine(trimmed, fallback)
		if err != nil {
			return err
		}
		if ins.repoSpec == "" {
			continue
		}
		s.lines = append(s.lines, cloneLine{text: trimmed, instruction: ins})
		if ins.isAtBranch {
			if ins.isWorktree {
				pi := s.plan[fallback]
				pi.refCount++
				s.plan[fallback] = pi
			}
			continue
		}

		repoNoRef, ref := splitRepoSpec(ins.repoSpec)
		if strings.HasPrefix(repoNoRef, "-") || strings.Contains(repoNoRef, "..") {
			continue
		}
		remote := specToHTTPS(repoNoRef)
		target := ins.targetDir
		pi := s.plan[remote]
		pi.refCount++
		if ref == "" {
			if pi.baseName == "" {
				pi.full = ins
				if target != "" {
					pi.baseName = target
				} else {
					pi.baseName = filepath.Base(remote)
				}
			}
		}
		s.plan[remote] = pi
		fallback = remote
	}
	return sc.Err()
}

func parseRepoURL(repoURLNoRef string) (repoURL, repoDir string, err error) {
	return parser.ParseRepoURL(repoURLNoRef)
}

func (s *state) remoteRefCount(remote string) int {
	return s.plan[remote].refCount
}

func (s *state) planHasFull(remote string) bool {
	return s.plan[remote].full.repoSpec != ""
}

func (s *state) planBaseName(remote string) string {
	if pi, ok := s.plan[remote]; ok && pi.baseName != "" {
		return pi.baseName
	}
	return filepath.Base(remote)
}

func resolveReposListInDir(dir string) string {
	for _, name := range []string{"repos.list", "repos-to-clone.list", ".repos.list"} {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	if dir == "" || dir == "." {
		return "repos.list"
	}
	return filepath.Join(dir, "repos.list")
}

// resolveReposListFile resolves the repository list path from an explicit flag
// value, the REPOS_LIST environment variable, or default names in the current
// directory. If the resolved path is a directory, it looks for a default list
// file inside that directory.
func resolveReposListFile(explicit string) string {
	candidate := strings.TrimSpace(explicit)
	if candidate == "" {
		candidate = strings.TrimSpace(os.Getenv("REPOS_LIST"))
	}
	if candidate == "" {
		return resolveReposListInDir(".")
	}
	if info, err := os.Stat(candidate); err == nil && info.IsDir() {
		return resolveReposListInDir(candidate)
	}
	return candidate
}

func dirExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func isNonEmptyDir(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	_, err = f.Readdirnames(1)
	return err == nil
}

// preProcessDebugFileFlag replaces a bare "--debug-file" token (not followed by
// a non-flag value) with "--debug-file <auto-generated-temp-path>" so that the
// standard flag package can parse it as a string value.  It returns the
// modified arg slice and the auto-generated path (empty when the flag already
// had an explicit value or was absent).
func preProcessDebugFileFlag(args []string) (processed []string, autoPath string, err error) {
	// Fast path: nothing to rewrite.
	hasBare := false
	for _, a := range args {
		if a == "--debug-file" {
			hasBare = true
			break
		}
	}
	if !hasBare {
		return args, "", nil
	}

	out := make([]string, 0, len(args)+1)
	for i := 0; i < len(args); i++ {
		if args[i] != "--debug-file" {
			out = append(out, args[i])
			continue
		}
		// If the next arg is a non-flag value, let flag.Parse consume it.
		if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			out = append(out, args[i])
			continue
		}
		// No explicit value: auto-generate a temp file.
		f, ferr := os.CreateTemp("", "repos-debug-*.log")
		if ferr != nil {
			return nil, "", fmt.Errorf("creating debug temp file: %w", ferr)
		}
		f.Close()
		autoPath = f.Name()
		out = append(out, "--debug-file", autoPath)
	}
	return out, autoPath, nil
}

// openDebugWriter opens path for appending and returns the writer and a closer.
// When path is empty, it returns (nil, no-op, nil).
func openDebugWriter(path string) (io.Writer, func(), error) {
	if path == "" {
		return nil, func() {}, nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, func() {}, fmt.Errorf("opening debug file %q: %w", path, err)
	}
	return f, func() { f.Close() }, nil
}

func isGitRepo(path string) bool {
	if !dirExists(path) {
		return false
	}
	_, err := gitcmd.RunGit(path, "rev-parse", "--is-inside-work-tree")
	return err == nil
}

var commitSHARegex = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)

func isCommitSHA(ref string) bool {
	return commitSHARegex.MatchString(ref)
}

func isFullCommitSHA(ref string) bool {
	return len(ref) == 40 && isCommitSHA(ref)
}

// Use literal object IDs, not rev-parse's DWIM ref-name resolution: a
// same-named local tag or branch must not redirect an explicit commit pin.
func resolveCommit(repo, ref string) (string, error) {
	if !isCommitSHA(ref) {
		return "", fmt.Errorf("invalid commit SHA %q", ref)
	}
	out, err := gitcmd.RunGit(repo, "rev-parse", "--disambiguate="+strings.ToLower(ref))
	if err != nil {
		return "", err
	}
	matches := strings.Fields(out)
	if len(matches) != 1 || !isFullCommitSHA(matches[0]) {
		return "", fmt.Errorf("commit SHA %q is missing or ambiguous", ref)
	}
	kind, err := gitcmd.RunGit(repo, "cat-file", "-t", matches[0])
	if err != nil {
		return "", err
	}
	if kind != "commit" {
		return "", fmt.Errorf("object %q is not a commit", ref)
	}
	return matches[0], nil
}

// ls-remote patterns can match a suffix of a ref, even a nested branch.
// Check the returned full ref name so only exact branches or tags take precedence.
func remotePinRefExists(repo, remote, ref string) bool {
	out, err := gitcmd.RunGit(repo, "ls-remote", "--exit-code", "--refs", "--", remote, ref)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if _, name, ok := strings.Cut(line, "\t"); ok && strings.TrimSpace(name) == ref {
			return true
		}
	}
	return false
}

func (s *state) cloneOneRepo(ins instruction) (int, error) {
	repoURLNoRef, ref := splitRepoSpec(ins.repoSpec)
	if ref != "" && ins.repoType != repoTypeHuggingFace {
		if err := validateBranch(ref); err != nil {
			return 1, err
		}
	}
	repoURL, repoDir, err := parseRepoURL(repoURLNoRef)
	if err != nil {
		return 1, err
	}
	remoteHTTPS := specToHTTPS(repoURLNoRef)

	dest := ""
	switch {
	case ins.targetDir != "":
		dest = filepath.Join(s.baseDir, ins.targetDir)
	case ref != "":
		if s.remoteRefCount(remoteHTTPS) > 1 {
			dest = filepath.Join(s.baseDir, repoDir+"-"+sanitizeBranchName(ref))
		} else {
			dest = filepath.Join(s.baseDir, repoDir)
		}
	default:
		dest = filepath.Join(s.baseDir, repoDir)
	}
	if ins.repoType == repoTypeHuggingFace {
		return s.cloneHuggingFaceRepo(remoteHTTPS, repoURLNoRef, ref, dest)
	}

	if isGitRepo(dest) {
		existingHTTPS := normaliseRemoteToHTTPS(gitcmd.SafeGetOriginURL(dest))
		if existingHTTPS != "" && existingHTTPS == remoteHTTPS {
			fmt.Printf("Already exists: %s (matches %s)\n", dest, remoteHTTPS)
			s.cloneDest = dest
			s.seenRemoteLocal[remoteHTTPS] = dest
			s.counts.skipped++
			return 2, nil
		}
		fmt.Printf("Skip: %s is a Git repo for '%s' (wanted '%s'); leaving as-is.\n", dest, existingHTTPS, remoteHTTPS)
		s.counts.skipped++
		return 2, nil
	}

	if dirExists(dest) && isNonEmptyDir(dest) {
		fmt.Printf("Skip: %s exists and is not empty (non-Git); leaving as-is.\n", dest)
		s.counts.skipped++
		return 2, nil
	}

	mode := ins.fetchMode
	if ins.allBranches {
		mode = "all"
	}
	var defaultBranch string
	extras := fetchExtras(mode)
	if mode == "default" || len(extras) > 0 || (ref == "" && mode == "single") {
		defaultBranch, err = remoteDefault(repoURL)
		if err != nil {
			return 1, err
		}
	}
	branch := ref
	if branch == "" {
		branch = defaultBranch
	}
	tag, commit, create := false, false, false
	if ref != "" && ref != defaultBranch && !remotePinRefExists("", repoURL, "refs/heads/"+ref) {
		switch {
		case remotePinRefExists("", repoURL, "refs/tags/"+ref):
			tag = true
			branch = ""
		case isCommitSHA(ref):
			commit = true
			branch = ""
		case s.allowCreate:
			create = true
		default:
			return 1, fmt.Errorf("remote branch %q not found on %q (run with --create to create it)", ref, remoteHTTPS)
		}
	}
	branches := uniqueBranches(append([]string{branch, defaultBranch}, extras...)...)
	for _, extra := range uniqueBranches(extras...) {
		if extra != branch && extra != defaultBranch && !remotePinRefExists("", repoURL, "refs/heads/"+extra) {
			return 1, fmt.Errorf("extra branch %q not found on %q", extra, remoteHTTPS)
		}
	}
	fmt.Printf("Cloning %s → %s\n", remoteHTTPS, dest)
	if commit {
		if err := cloneCommit(repoURL, dest, ref, ins.depth); err != nil {
			return 1, err
		}
	} else {
		args := []string{"clone", "--no-local"}
		if mode != "all" {
			args = append(args, "--single-branch")
		} else if ins.depth > 0 {
			args = append(args, "--no-single-branch")
		}
		if ins.depth > 0 {
			args = append(args, "--depth", strconv.Itoa(ins.depth))
		}
		if !create && (tag || branch != "") {
			selected := branch
			if tag {
				selected = ref
			}
			args = append(args, "--branch", selected)
		}
		if _, err := gitcmd.RunGit("", append(args, "--", repoURL, dest)...); err != nil {
			return 1, err
		}
		if create {
			if _, err := gitcmd.RunGit(dest, "switch", "-c", ref, "--"); err != nil {
				return 1, err
			}
			if _, err := gitcmd.RunGit(dest, "push", "-u", "origin", "--", "HEAD:"+ref); err != nil {
				return 1, err
			}
		}
	}
	switch {
	case mode == "deferred" || mode == "all" && commit:
		if _, err := gitcmd.RunGit(dest, "remote", "set-branches", "origin", "*"); err != nil {
			return 1, err
		}
		if mode == "all" {
			args := []string{"fetch", "origin"}
			if ins.depth > 0 {
				args = append(args, "--depth", strconv.Itoa(ins.depth))
			}
			if _, err := gitcmd.RunGit(dest, args...); err != nil {
				return 1, err
			}
		}
	case mode != "all" && len(branches) > 0:
		if _, err := gitcmd.RunGit(dest, append([]string{"remote", "set-branches", "origin"}, branches...)...); err != nil {
			return 1, err
		}
		// The initial clone already fetched the selected branch.
		if branch != "" && !create {
			branches = branches[1:]
		}
		if err := fetchBranches(dest, ins.depth, branches); err != nil {
			return 1, err
		}
	}
	if mode == "all" {
		s.counts.clonedFull++
	} else {
		s.counts.clonedBranch++
	}
	s.cloneDest = dest
	s.seenRemoteLocal[remoteHTTPS] = dest
	return 0, nil
}

func (s *state) cloneHuggingFaceRepo(remoteKey, repoSpec, ref, dest string) (int, error) {
	if dirExists(dest) && isNonEmptyDir(dest) {
		fmt.Printf("Skip: %s exists and is not empty; leaving as-is.\n", dest)
		s.counts.skipped++
		return 2, nil
	}
	if ref == "" {
		ref = "main"
	}
	normalizedSpec := parser.SpecToHTTPS(repoSpec)
	hfPath := strings.TrimPrefix(normalizedSpec, "hf:")
	if hfPath == "" {
		return 1, fmt.Errorf("error: empty huggingface repo path after parsing %q", repoSpec)
	}
	if strings.HasPrefix(hfPath, "-") {
		return 1, fmt.Errorf("error: invalid huggingface repo id %q", hfPath)
	}
	args := []string{"download", hfPath, "--revision", ref, "--local-dir", dest}
	fmt.Printf("Downloading %s → %s (revision %s)\n", remoteKey, dest, ref)
	if _, err := gitcmd.RunHuggingFaceCLI("", args...); err != nil {
		return 1, err
	}
	s.counts.clonedBranch++
	s.cloneDest = dest
	s.seenRemoteLocal[remoteKey] = dest
	return 0, nil
}

func repoTypeFromSpec(spec string) string {
	if isHuggingFaceSpec(spec) {
		return repoTypeHuggingFace
	}
	return repoTypeGit
}

func isHuggingFaceSpec(spec string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(spec)), "hf:")
}

func (s *state) createWorktreeForBranch(base, branch, targetDir string, plan *worktreePlan) (int, error) {
	if branch == "" {
		return 1, errors.New("error: @branch requires a branch name")
	}
	if base == "" {
		return 1, errors.New("error: no fallback base path available for worktree")
	}
	if existing := gitcmd.FindWorktreeForBranch(base, branch); existing != "" {
		fmt.Printf("Skip: branch '%s' already checked out at %s\n", branch, existing)
		s.counts.skipped++
		return 2, nil
	}
	repoBase := filepath.Base(base)
	dest := ""
	if targetDir != "" {
		dest = filepath.Join(s.baseDir, targetDir)
	} else {
		dest = filepath.Join(s.baseDir, repoBase+"-"+sanitizeBranchName(branch))
	}
	if isGitRepo(dest) {
		curb, err := gitcmd.RunGit(dest, "rev-parse", "--abbrev-ref", "HEAD")
		if err == nil && strings.TrimSpace(curb) == branch {
			fmt.Printf("Already exists: %s (branch %s)\n", dest, branch)
		} else if err == nil {
			fmt.Printf("Skip: %s already exists (branch '%s'); leaving as-is.\n", dest, strings.TrimSpace(curb))
		} else {
			fmt.Printf("Skip: %s already exists and is a Git repo; leaving as-is.\n", dest)
		}
		s.counts.skipped++
		return 2, nil
	}
	if dirExists(dest) && isNonEmptyDir(dest) {
		fmt.Fprintf(os.Stderr, "Skip: destination '%s' exists and is not empty; not touching it.\n", dest)
		s.counts.skipped++
		return 2, nil
	}
	if err := plan.fetch(base); err != nil {
		return 1, err
	}

	if gitcmd.LocalBranchExists(base, branch) {
		fmt.Printf("Adding worktree %s (existing local branch '%s')\n", dest, branch)
		if _, err := gitcmd.RunGit(base, "worktree", "add", "--", dest, branch); err != nil {
			return 1, err
		}
		s.counts.worktrees++
		if plan.heads[branch] {
			if _, err := gitcmd.RunGit(dest, "branch", "--set-upstream-to", "origin/"+branch, "--"); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: failed to set upstream for %s: %v\n", branch, err)
			}
		} else {
			if s.allowCreate {
				if err := pushWorktreeBranch(dest, branch); err != nil {
					return 1, err
				}
			} else {
				fmt.Printf("Branch '%s' exists locally but not on origin; leaving it local (use --create to push).\n", branch)
			}
		}
		return 0, nil
	}

	if plan.heads[branch] {
		fmt.Printf("Adding worktree %s (tracking origin/%s)\n", dest, branch)
		if _, err := gitcmd.RunGit(base, "worktree", "add", "--track", "-b", branch, "--", dest, "refs/remotes/origin/"+branch); err != nil {
			return 1, err
		}
		s.counts.worktrees++
		return 0, nil
	}

	if remotePinRefExists(base, "origin", "refs/tags/"+branch) {
		if _, err := gitcmd.RunGit(base, "fetch", "--no-prune", "origin", "tag", branch); err != nil {
			return 1, err
		}
		fmt.Printf("Adding detached worktree %s (tag '%s')\n", dest, branch)
		if _, err := gitcmd.RunGit(base, "worktree", "add", "--detach", "--", dest, "refs/tags/"+branch); err != nil {
			return 1, err
		}
		s.counts.worktrees++
		return 0, nil
	}

	if isCommitSHA(branch) {
		resolved, err := resolveCommit(base, branch)
		if err != nil && isFullCommitSHA(branch) {
			if _, fetchErr := gitcmd.RunGit(base, "fetch", "--no-prune", "origin", strings.ToLower(branch)); fetchErr == nil {
				resolved, err = resolveCommit(base, branch)
			}
		}
		if err == nil {
			fmt.Printf("Adding detached worktree %s (commit '%s')\n", dest, branch)
			if _, err := gitcmd.RunGit(base, "worktree", "add", "--detach", "--", dest, resolved); err != nil {
				return 1, err
			}
			s.counts.worktrees++
			return 0, nil
		}
		origin := normaliseRemoteToHTTPS(gitcmd.SafeGetOriginURL(base))
		if origin == "" {
			origin = "origin"
		}
		if !isFullCommitSHA(branch) {
			return 1, fmt.Errorf("abbreviated commit SHA %q is not available or does not resolve uniquely locally on %q; use the full 40-character SHA to pin a remote commit", branch, origin)
		}
		return 1, fmt.Errorf("commit %q not found on %q", branch, origin)
	}

	if !s.allowCreate {
		origin := normaliseRemoteToHTTPS(gitcmd.SafeGetOriginURL(base))
		if origin == "" {
			origin = "origin"
		}
		return 1, fmt.Errorf("branch %q not found on %q (run with --create to create it)", branch, origin)
	}

	fmt.Printf("Branch not found: %s (on remote, creating new)\n", branch)
	baseRef := "refs/remotes/origin/" + plan.defaultBranch
	fmt.Printf("Adding worktree %s (new branch '%s' from %s)\n", dest, branch, baseRef)
	if _, err := gitcmd.RunGit(base, "worktree", "add", "--no-track", "-b", branch, "--", dest, baseRef); err != nil {
		return 1, err
	}
	if err := pushWorktreeBranch(dest, branch); err != nil {
		return 1, err
	}
	s.counts.worktrees++
	return 0, nil
}

func (s *state) processFile() error {
	var previous instruction
	seen := map[string]bool{s.currentRepoHTTPS: true}
	shared := &worktreePlan{}
	for i, line := range s.lines {
		if !line.isWorktree {
			previous = line.instruction
			spec, ref := splitRepoSpec(line.repoSpec)
			remote := specToHTTPS(spec)
			if !seen[remote] && ref != "" && s.planHasFull(remote) {
				// A later unqualified entry supplies the shared base and its policy.
				previous = s.plan[remote].full
				s.lines[i].earlyBase = true
			}
			seen[remote] = true
			shared = &worktreePlan{}
			continue
		}
		if err := shared.add(previous, line.instruction); err != nil {
			return err
		}
		s.lines[i].worktrees = shared
	}

	for _, line := range s.lines {
		trimmed, ins := line.text, line.instruction
		fmt.Fprintf(os.Stderr, "Processing: %s\n", gitcmd.SanitizeURL(trimmed))
		var err error
		var lineRC int
		if ins.isWorktree {
			_, branch := splitRepoSpec(ins.repoSpec)
			base := s.seenRemoteLocal[s.fallbackRepoHTTPS]
			lineRC, err = s.createWorktreeForBranch(base, branch, ins.targetDir, line.worktrees)
		} else {
			repoNoRef, ref := splitRepoSpec(ins.repoSpec)
			isBranchClone := ref != ""
			thisRemoteHTTPS := specToHTTPS(repoNoRef)

			if ins.isAtBranch && isBranchClone && ins.targetDir == "" {
				fallbackLocalName := ""
				if p := s.seenRemoteLocal[s.fallbackRepoHTTPS]; p != "" {
					fallbackLocalName = filepath.Base(p)
				} else if s.fallbackRepoHTTPS == s.currentRepoHTTPS {
					fallbackLocalName = filepath.Base(s.startDir)
				} else {
					fallbackLocalName = s.planBaseName(s.fallbackRepoHTTPS)
				}
				ins.targetDir = fallbackLocalName + "-" + sanitizeBranchName(ref)
			}

			s.cloneDest = ""
			lineRC, err = s.cloneOneRepo(ins)
			s.fallbackRepoHTTPS = thisRemoteHTTPS
			if err == nil && line.earlyBase {
				s.cloneDest = ""
				lineRC, err = s.cloneOneRepo(s.plan[thisRemoteHTTPS].full)
			}
			s.seenRemoteLocal[thisRemoteHTTPS] = s.cloneDest
		}

		s.counts.total++
		switch lineRC {
		case 0:
		case 2:
			fmt.Fprintf(os.Stderr, "SKIP: %s\n", gitcmd.SanitizeURL(trimmed))
		default:
			s.counts.errors++
			if err != nil {
				fmt.Fprintf(os.Stderr, "ERROR: line failed: %s\n", gitcmd.SanitizeURL(err.Error()))
			} else {
				fmt.Fprintf(os.Stderr, "ERROR: line failed (rc=%d): %s\n", lineRC, gitcmd.SanitizeURL(trimmed))
			}
		}
	}
	return nil
}
