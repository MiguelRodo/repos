# Agent instructions for repos

`repos` is a Go CLI for managing related Git and Hugging Face repositories as a unified workspace. Keep command behaviour in Go; do not reintroduce shell-script command implementations. R and Python wrappers delegate to the CLI, not a second implementation.

## Sources of truth

- Go module: root `go.mod`; commands under `cmd/repos/`; shared parsing, Git execution and platform helpers under `internal/`.
- Wrappers: `R/wrappers.R`, `src/repos/__init__.py`. Keep wrapper arguments and validation in sync with the CLI when changing public commands.
- User-facing contract: README and the relevant Quarto pages, particularly `repos-list.qmd`, `clone.qmd`, `pipelines.qmd` and `install.qmd`. Consult actual parser and tests instead of copying an obsolete flag list.
- `MiguelRodo/actions` owns reusable release workflows; `MiguelRodo/setupmjr` consumes repos releases, not the other way round.

## Preserve these behaviours

- Clone beside the workspace (parent directory), respecting custom target names and existing repositories. Never overwrite user changes or discard local refs/worktrees just to make a clone succeed.
- A bare `@ref` uses the previous repository or the current repository's remote as fallback. Preserve branch/tag/commit resolution and detached HEAD for pinned tags/commits.
- New independent clones default to `--fetch-default`. Persist exact, deduplicated refspecs for the selected branch and remote symbolic HEAD branch. `--fetch-branches=...` adds exact names. Preserve strict `--fetch-single`, legacy `--fetch-all-deferred`, immediate `--fetch-all` and opt-in shallow depth. Keep existing clone refspecs on reruns.
- Worktrees are opt-in. Plan the shared default, required branches and extras before fetching. Reject single, deferred and all modes for shared worktrees. See `repos-list.qmd` for flag precedence, `--force` and per-line overrides. Keep visibility precedence separate.
- Keep supported Hugging Face entries and their explicit CLI dependency separate from Git-only behaviour. Do not add runtime dependencies on Python, R, jq or curl to implement ordinary Go commands. Prefer Go standard library and existing Git/gh or explicitly supported tool integration.
- Validate user inputs, avoid shell interpolation of untrusted arguments, use temporary local repositories for tests, and preserve authentication/user configuration.

## Build and test

Run from repository root:

```bash
go test ./...
go vet ./...
go build -o /tmp/repos-agent ./cmd/repos  # use a temporary path on Linux
python tests/test-python-wrappers.py
Rscript tests/test-r-wrappers.R
```

Use gofmt for changed Go files. Add focused behavioural regression tests; include `internal/` tests rather than only testing the command directory. Test real refspecs, remote branches, existing worktrees, flags and side effects where relevant. CI tests Go on Linux, Windows and macOS and wrappers separately; Linux-only or mocked results are not native cross-platform verification. Run relevant installer/ShellCheck and R/Python package checks from their corresponding workflows when those paths change. Render Quarto docs when changed if feasible. Report failures, skips and unavailable checks.

## Change discipline and releases

Prefer small changes in shared code paths, native platform behaviour and standard libraries over speculative abstractions. Keep commits focused and imperative; update user documentation and both wrappers when contracts change. Do not release, publish packages, move tags or change user configuration without explicit instruction. Releases use `.github/workflows/go-version-release.yml`; do not replace established publication channels. Agent-instruction-only changes do not require a release.

For Copilot Actions sessions the setup workflow provides Go, Python, R, and validation tools. Other agents can use the same commands manually.

## Coding and review

For coding and code review, read `.agents/skills/ponytail/SKILL.md` and use full mode by default. Use ultra only when explicitly requested. Repository-specific requirements for correctness, reproducibility, security and validation take precedence.

## Engineering principles

Optimise for operational simplicity, reliability, reproducibility and
recoverability. Assume capable coding agents will maintain the
implementation. Additional implementation complexity is acceptable when
it demonstrably improves these properties or reduces human intervention.
Prefer the simplest design that achieves those outcomes. Avoid unnecessary
coupling, dependencies and failure modes. Preserve deliberate safeguards
unless they are redundant, obsolete or better addressed by a simpler design.

Keep scientific assumptions, statistical methods, data transformations
and analytical decisions transparent, independently testable and
understandable to human researchers.
