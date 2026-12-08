# Copilot instructions

Read and follow the repository-root `AGENTS.md` before making changes. It is the canonical source for scope, architecture, testing and release policy.

For CLI or `repos.list` changes, read `repos-list.qmd` and the relevant Go parser/command tests; do not rely on duplicated flag rules. Preserve Go as the single implementation and update both wrappers and their tests when public CLI contracts change.

For GitHub Actions agent sessions, `.github/workflows/copilot-setup-steps.yml` prepares the Linux development environment. Check the session setup logs and report unavailable tools, skipped checks and untested platforms. A successful setup is not a successful test suite; never claim checks passed without running them.
