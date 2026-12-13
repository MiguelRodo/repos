# repos - Multi-Repository Management Tool

[![Test Installation Methods](https://github.com/MiguelRodo/repos/actions/workflows/test-installation.yml/badge.svg)](https://github.com/MiguelRodo/repos/actions/workflows/test-installation.yml)
[![Test Suite](https://github.com/MiguelRodo/repos/actions/workflows/test-suite.yml/badge.svg)](https://github.com/MiguelRodo/repos/actions/workflows/test-suite.yml)
[![R-CMD-check](https://github.com/MiguelRodo/repos/actions/workflows/R-CMD-check.yml/badge.svg)](https://github.com/MiguelRodo/repos/actions/workflows/R-CMD-check.yml)
[![Python package](https://github.com/MiguelRodo/repos/actions/workflows/python-package.yml/badge.svg)](https://github.com/MiguelRodo/repos/actions/workflows/python-package.yml)

`repos` is a Go command-line utility for managing multiple Git repositories as a
unified workspace from a single `repos.list` file.

## Installation

Install on Linux, macOS, or Windows, with optional R and Python wrappers.
→ [Full installation guide](https://miguelrodo.github.io/repos/install.html)

For a [standalone install](install.qmd#standalone-installation) on Linux, HPC,
macOS or Windows, choose the latest stable GitHub Release or a specific version.
Use `repos self-update --check` to preview changes, `repos self-update` to update,
`repos self-update --version X.Y.Z` to select a version or
`repos self-update --rollback` to restore the previous binary. Keep using
APT, Homebrew or Scoop for packages they manage.

Common install paths:

```bash
# Ubuntu / Debian
sudo apt-get install -y curl gpg
curl -fsSL https://miguelrodo.github.io/apt-miguelrodo/KEY.gpg | sudo gpg --dearmor -o /usr/share/keyrings/apt-miguelrodo.gpg
echo "deb [signed-by=/usr/share/keyrings/apt-miguelrodo.gpg] https://miguelrodo.github.io/apt-miguelrodo stable main" | sudo tee /etc/apt/sources.list.d/apt-miguelrodo.list >/dev/null
sudo apt-get update && sudo apt-get install -y repos

# Go (from source)
go install github.com/MiguelRodo/repos/v2/cmd/repos@latest
```

## Quick Start

Create a `repos.list` file in your project directory listing the repositories you want:

```
myorg/data-curation
myorg/analysis
myorg/documentation
hf:datasets/huggingface/stack
```

Then run:

```bash
repos clone
```

This clones all listed repositories into your current directory. For private
repositories, configure non-interactive authentication in Git. Clones and
fetches use the same credentials as Git for the target remote.
[Authentication examples](https://miguelrodo.github.io/repos/clone.html#authentication)
Hugging Face entries (`hf:...`) require `huggingface-cli`
(`pip install huggingface_hub[cli]`).

### Fetch modes

**New independent clones now track only the selected branch and the remote's
default branch.** Scripts that expect later fetches to include every branch
can use `repos clone --fetch-all-deferred`. Existing clones keep their settings.

For example, `MiguelRodo/lectures@sta2005s` checks out `sta2005s`. If the
remote's default branch is `main`, you can run `git fetch && git merge origin/main`
inside the clone. An entry without a branch tracks just the remote default.

- `--fetch-default` selects this default policy explicitly.
- `--fetch-branches=develop,testing` also tracks the named branches.
- `--fetch-single` fetches only the selected ref.
- `--fetch-all` downloads every branch immediately.
- `--depth <n>` separately limits history depth.

Inside an existing clone, use native Git to [change which branches you
track](https://miguelrodo.github.io/repos/clone.html#change-tracked-branches).

```bash
# Merge another branch once without changing future fetches
git fetch origin refs/heads/another-course && git merge FETCH_HEAD

# Or permanently track all branches
git remote set-branches origin '*' && git fetch origin
```

## Commands and capabilities

- `repos clone` — clone repos listed in `repos.list` (including branch/worktree
  patterns and fetch modes)
- `repos workspace` — generate or refresh `entire-project.code-workspace`
- `repos run` — run scripts or explicit commands across managed repos
- `repos create` — create missing GitHub repos from `repos.list`
- `repos codespace` — configure devcontainer
  repository permissions
- `repos install-r-deps` — install R dependencies across managed repos

`repos.list` supports specific branches (`owner/repo@branch`), fallback
`@branch` entries, Hugging Face entries (`hf:owner/repo@revision`), worktrees,
visibility flags, and global flags.
→ [repos.list reference](https://miguelrodo.github.io/repos/repos-list.html)

**Run a pipeline across all repos** — run `run.sh` (or another script), or run
an explicit command in each repo.
→ [Running pipelines](https://miguelrodo.github.io/repos/pipelines.html)

**IDE integration** — generate VS Code/Positron workspace files and set up
Codespaces auth.
→ [VS Code integration](https://miguelrodo.github.io/repos/vscode.html)

**R and Python wrappers** — both wrappers call the installed `repos` CLI.
→ [R package docs](https://miguelrodo.github.io/repos/r-package.html)  
→ [Python package docs](https://miguelrodo.github.io/repos/python-package.html)

## License

MIT License — see [debian/copyright](debian/copyright)

## Contributing

Issues and pull requests welcome at <https://github.com/MiguelRodo/repos>

## Author

Miguel Rodo \<miguel.rodo@uct.ac.za\>
