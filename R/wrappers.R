# Version of the repos CLI targeted by this package.
# Update alongside the package version when the wrapper changes.
.bundled_cli_version <- "2.10.0"

#' Return the repos CLI version targeted by this package
#'
#' The R package targets a specific `repos` CLI version. This function returns
#' that version string.
#'
#' @return A character string with the targeted CLI version (e.g. \code{"2.0.0"}).
#'
#' @examples
#' repos_bundled_cli_version()
#'
#' @export
repos_bundled_cli_version <- function() {
  .bundled_cli_version
}

#' Return the version of the repos CLI installed on the system PATH
#'
#' Runs \code{repos --version} using the system-wide \code{repos} binary.  If
#' no system-wide \code{repos} CLI is found, returns \code{NULL} instead of
#' raising an error.
#'
#' @return A character string with the installed CLI version, or \code{NULL}
#'   if \code{repos} is not found on the system \code{PATH}.
#'
#' @examples
#' \dontrun{
#' ver <- repos_installed_cli_version()
#' if (is.null(ver)) {
#'   message("repos CLI is not installed on this system.")
#' } else {
#'   message("Installed CLI version: ", ver)
#' }
#' }
#'
#' @export
repos_installed_cli_version <- function() {
  # Check whether `repos` is on PATH
  found <- nchar(Sys.which("repos")) > 0L
  if (!found) {
    return(NULL)
  }
  out <- tryCatch(
    system2("repos", "--version", stdout = TRUE, stderr = TRUE),
    error = function(e) NULL
  )
  if (is.null(out) || length(out) == 0L) {
    return(NULL)
  }
  sub("^(repos version )?v?", "", trimws(out[[1L]]))
}

#' Install the repos CLI
#'
#' Prints OS-appropriate instructions for installing the \code{repos} command-line
#' tool and, when \code{run = TRUE}, attempts to run the installer automatically.
#'
#' @details
#' The \code{repos} R package requires the \code{repos} CLI to be installed and
#' available on your \code{PATH}.
#'
#' When \code{run = TRUE}, the function runs the user-level installer
#' (\code{install-local.sh}) on Linux or the \code{brew} installer on macOS.
#' On Windows, only instructions are printed.
#'
#' @param run Logical (default \code{FALSE}).  If \code{TRUE}, attempt to run
#'   the installer automatically.
#'
#' @return Invisibly returns \code{NULL}.
#'
#' @examples
#' \dontrun{
#' # Print installation instructions for your OS
#' repos_install_cli()
#'
#' # Print instructions AND run the installer
#' repos_install_cli(run = TRUE)
#' }
#'
#' @export
repos_install_cli <- function(run = FALSE) {
  sysname <- Sys.info()[["sysname"]]

  if (sysname == "Linux") {
    message("To install the repos CLI on Ubuntu/Debian, choose one of:\n")
    message("  # Option 1: APT repository (recommended -- keeps repos up to date):")
    message("  sudo apt-get install -y curl gpg")
    message("  curl -fsSL https://miguelrodo.github.io/apt-miguelrodo/KEY.gpg \\")
    message("     | sudo gpg --dearmor -o /usr/share/keyrings/apt-miguelrodo.gpg")
    message('  echo "deb [signed-by=/usr/share/keyrings/apt-miguelrodo.gpg] https://miguelrodo.github.io/apt-miguelrodo stable main" \\')
    message("     | sudo tee /etc/apt/sources.list.d/apt-miguelrodo.list >/dev/null")
    message("  sudo apt-get update && sudo apt-get install -y repos\n")
    message("  # Option 2: User-level install (no sudo required):")
    message("  git clone https://github.com/MiguelRodo/repos.git /tmp/repos-cli")
    message("  bash /tmp/repos-cli/install-local.sh\n")
    if (isTRUE(run)) {
      message("Running user-level installer...")
      tmp <- file.path(tempdir(), "repos-cli")
      ret <- system(paste0("git clone https://github.com/MiguelRodo/repos.git ", shQuote(tmp),
                           " && bash ", shQuote(file.path(tmp, "install-local.sh"))))
      if (ret != 0L) {
        warning("Installer exited with status ", ret,
                ". Check the output above for details.")
      }
    }
  } else if (sysname == "Darwin") {
    message("To install the repos CLI on macOS, run:\n")
    message("  brew tap MiguelRodo/tap")
    message("  brew install repos\n")
    if (isTRUE(run)) {
      message("Running Homebrew installer...")
      ret <- system("brew tap MiguelRodo/tap && brew install repos")
      if (ret != 0L) {
        warning("Installer exited with status ", ret,
                ". Check the output above for details.")
      }
    }
  } else if (sysname == "Windows") {
    message("To install the repos CLI on Windows, run in PowerShell:\n")
    message("  scoop bucket add repos https://github.com/MiguelRodo/scoop-bucket")
    message("  scoop install repos\n")
    message("For a standalone installation, see:")
    message("  https://miguelrodo.github.io/repos/install.html\n")
    message("(Automatic installation via run = TRUE is not supported on Windows.)")
  } else {
    message("To install the repos CLI, see the installation guide:")
    message("  https://miguelrodo.github.io/repos/install.html\n")
  }

  invisible(NULL)
}


#' Run a repos CLI subcommand
#'
#' Internal helper that dispatches wrapper calls to the installed
#' \code{repos} CLI.
#'
#' @param command repos subcommand name.
#' @param args Character vector of arguments to pass to the subcommand.
#' @return Invisibly returns the exit status of the \code{repos} command
#'   (0 for success).
#' @keywords internal
run_repos_script <- function(command, args = character()) {
  exit_status <- system2("repos", args = c(command, args))
  invisible(exit_status)
}

#' Multi-Repository Management Tool
#'
#' Dispatches to the appropriate repos subcommand.
#'
#' @param command Character string specifying the subcommand to run.
#'   Must be one of \code{"clone"}, \code{"workspace"}, \code{"codespace"},
#'   \code{"codespaces"}, \code{"run"}, or \code{"self-update"}.
#' @param ... Additional arguments passed to the underlying \code{repos}
#'   subcommand.
#'
#' @return Invisibly returns the exit status of the command (0 for success).
#'
#' @details
#' \code{repos("clone", ...)} delegates to \code{repos clone} (see
#' \code{\link{repos_clone}}).
#'
#' \code{repos("workspace", ...)} delegates to \code{repos workspace} (see
#' \code{\link{repos_workspace}}).
#'
#' \code{repos("codespace", ...)} / \code{repos("codespaces", ...)} delegates to
#' \code{repos codespace} (see \code{\link{repos_codespace}}).
#'
#' \code{repos("run", ...)} delegates to \code{repos run} (see
#' \code{\link{repos_run}}).
#'
#' @examples
#' \dontrun{
#' repos("self-update", "--check")
#' repos("clone")
#' repos("workspace")
#' repos("codespace")
#' repos("run")
#' repos("run", script = "build.sh")
#' }
#'
#' @export
repos <- function(command, ...) {
  valid <- c("clone", "workspace", "codespace", "codespaces", "run", "self-update")
  if (missing(command) || !(command %in% valid)) {
    message("Usage: repos(command, ...)\n")
    message("Commands:")
    message("  self-update  Pass flags to the standalone binary updater")
    message("  \"clone\"      Clone repositories listed in repos.list")
    message("  \"workspace\"  Generate or update the VS Code workspace file")
    message("  \"codespace\"  Configure GitHub Codespaces authentication")
    message("  \"run\"        Execute a script inside each cloned repository")
    message("\nSee ?repos_clone, ?repos_workspace, ?repos_codespace, and ?repos_run for details.")
    return(invisible(1L))
  }

  switch(command,
    `self-update` = run_repos_script("self-update", shQuote(c(...))),
    clone      = repos_clone(...),
    workspace  = repos_workspace(...),
    codespace  = repos_codespace(...),
    codespaces = repos_codespace(...),
    run        = repos_run(...)
  )
}

#' Clone Repositories Listed in repos.list
#'
#' Clone all repositories (and branches) described in a \code{repos.list} file
#' into the parent directory of the current working directory.
#'
#' @param file Path to repos list file (default: \code{repos.list}, falling
#'   back to \code{repos-to-clone.list} if absent).
#' @param worktree Logical. If \code{TRUE}, pass \code{--worktree} globally so
#'   that every \code{@branch} line creates a Git worktree instead of a fresh
#'   clone.
#' @param fetch_mode Character. Leave unset to respect the list file. For new
#'   independent clones, choose one of the following modes.
#'   \itemize{
#'     \item \code{"default"} tracks the requested branch and the remote
#'       default branch. This is the CLI default.
#'     \item \code{"single"} fetches only the requested ref.
#'     \item \code{"deferred"} restores the previous behaviour of fetching
#'       the selected ref first and all branches on later fetches.
#'     \item \code{"all"} fetches all branches immediately.
#'   }
#' @param fetch_branches Character vector or comma-separated string of extra
#'   branches to track alongside the requested and default branches. Leave
#'   \code{fetch_mode} unset when using this option.
#' @param depth Integer. Optional shallow clone depth. Must be a positive whole
#'   number when provided.
#' @param debug Logical. If \code{TRUE}, enable debug tracing to stderr.
#' @param debug_file Character string or logical. Enable debug tracing to a
#'   file.  If \code{TRUE}, an auto-generated filename is used; if a non-empty
#'   string, that path is used as the log file.
#' @param ... Additional arguments passed directly to \code{repos clone} as-is.
#'
#' @return Invisibly returns the exit status of \code{repos clone} (0 for
#'   success).
#'
#' @details
#' This function is a wrapper around \code{repos clone}.  Each non-empty,
#' non-comment line in the repos list file describes one of three operations:
#' \enumerate{
#'   \item Clone a repository (default or all branches): \code{owner/repo}
#'   \item Clone a specific branch: \code{owner/repo@branch}
#'   \item Clone or create a worktree for a branch from the fallback repo:
#'     \code{@branch}
#'   \item Download a Hugging Face repository: \code{hf:datasets/org/data}
#' }
#' Hugging Face entries require \code{huggingface-cli}
#' (\code{pip install huggingface_hub[cli]}).
#' For Hugging Face entries, fallback \code{@branch} / revision semantics follow
#' the same \code{repos.list} behavior as Git entries, and Git-only flags on HF
#' lines are ignored with warnings by the CLI.
#' Repositories are always cloned into the \strong{parent} directory of the
#' current working directory (i.e. the directory containing the project that
#' holds \code{repos.list}).
#'
#' @examples
#' \dontrun{
#' # Clone from the default repos.list
#' repos_clone()
#'
#' # Use a different list file
#' repos_clone(file = "my-repos.list")
#'
#' # Use worktrees globally for all @branch lines
#' repos_clone(worktree = TRUE)
#'
#' # Also track two other branches
#' repos_clone(fetch_branches = c("develop", "testing"))
#'
#' # CI/CD: strict single-branch isolation
#' repos_clone(fetch_mode = "single")
#'
#' # Download all branches upfront
#' repos_clone(fetch_mode = "all")
#'
#' # Opt-in shallow clone
#' repos_clone(depth = 1)
#' }
#'
#' @export
repos_clone <- function(file = NULL, worktree = FALSE, debug = FALSE,
                        debug_file = NULL, fetch_mode = NULL,
                        depth = NULL, ..., fetch_branches = NULL) {
  args <- character()

  if (!is.null(file)) {
    args <- c(args, "-f", file)
  }

  if (isTRUE(worktree)) {
    args <- c(args, "--worktree")
  }

  if (!is.null(fetch_branches)) {
    if (!is.null(fetch_mode)) {
      stop("Use only one of 'fetch_mode' and 'fetch_branches'.")
    }
    if (!is.character(fetch_branches) || !length(fetch_branches) ||
        anyNA(fetch_branches) || any(!nzchar(fetch_branches))) {
      stop("'fetch_branches' must contain non-empty branch names.")
    }
    args <- c(args, shQuote(paste0("--fetch-branches=", paste(fetch_branches, collapse = ","))))
  } else if (!is.null(fetch_mode)) {
    valid_fetch_modes <- c(
      "default"  = "--fetch-default",
      "deferred" = "--fetch-all-deferred",
      "single"   = "--fetch-single",
      "all"      = "--fetch-all"
    )
    if (!fetch_mode %in% names(valid_fetch_modes)) {
      stop(sprintf(
        "'fetch_mode' must be \"default\", \"deferred\", \"single\", or \"all\"; got: %s",
        dQuote(fetch_mode)
      ))
    }
    args <- c(args, valid_fetch_modes[[fetch_mode]])
  }

  if (!is.null(depth)) {
    if (is.logical(depth) || !is.numeric(depth) || length(depth) != 1 ||
        !is.finite(depth) || depth <= 0 ||
        depth != as.integer(depth)) {
      stop(sprintf(
        "'depth' must be a positive whole number; got: %s",
        dQuote(as.character(depth))
      ))
    }
    args <- c(args, "--depth", as.character(as.integer(depth)))
  }

  if (isTRUE(debug)) {
    args <- c(args, "--debug")
  }

  if (!is.null(debug_file)) {
    if (isTRUE(debug_file)) {
      args <- c(args, "--debug-file")
    } else {
      args <- c(args, "--debug-file", debug_file)
    }
  }

  additional_args <- c(...)
  if (length(additional_args) > 0) {
    args <- c(args, additional_args)
  }

  run_repos_script("clone", args = args)
}

#' Generate VS Code Workspace File
#'
#' Generate or update the VS Code multi-root workspace file from a
#' \code{repos.list} file.
#'
#' @param file Path to repos list file (default: repos.list)
#' @param debug Logical. If \code{TRUE}, enable debug output to stderr
#' @param debug_file Character string or logical. Enable debug output to file
#'   (auto-generated if \code{TRUE})
#' @param ... Additional arguments passed directly to \code{repos workspace}
#'   as-is.
#'
#' @return Invisibly returns the exit status of \code{repos workspace}
#'   (0 for success).
#'
#' @details
#' This function is a wrapper around \code{repos workspace}.
#' It writes (or refreshes) the \code{entire-project.code-workspace} file in
#' your project directory so you can open all cloned repositories as a
#' multi-root workspace in VS Code or other IDEs that support the VS Code workspace format.
#'
#' @examples
#' \dontrun{
#' # Generate workspace from default repos.list
#' repos_workspace()
#'
#' # Use a different file
#' repos_workspace(file = "my-repos.list")
#' }
#'
#' @export
repos_workspace <- function(file = NULL, debug = FALSE, debug_file = NULL, ...) {
  args <- character()

  if (!is.null(file)) {
    args <- c(args, "-f", file)
  }

  if (isTRUE(debug)) {
    args <- c(args, "--debug")
  }

  if (!is.null(debug_file)) {
    if (isTRUE(debug_file)) {
      args <- c(args, "--debug-file")
    } else {
      args <- c(args, "--debug-file", debug_file)
    }
  }

  additional_args <- c(...)
  if (length(additional_args) > 0) {
    args <- c(args, additional_args)
  }

  run_repos_script("workspace", args = args)
}

#' Configure GitHub Codespaces Authentication
#'
#' Update devcontainer.json with codespaces permissions for managed repositories
#' that has a \code{devcontainer.json}.
#'
#' @param file Path to repos list file (default: repos.list)
#' @param devcontainer Character vector of paths to devcontainer.json files
#' @param permissions Character string. \code{"default"}, \code{"all"}, or
#'   \code{"contents"}
#' @param tool Deprecated and ignored. Kept for backward compatibility.
#' @param debug Logical. If \code{TRUE}, enable debug output to stderr
#' @param debug_file Character string or logical. Enable debug output to file
#'   (auto-generated if \code{TRUE})
#' @param ... Additional arguments passed directly to \code{repos codespace}
#'   as-is.
#'
#' @return Invisibly returns the exit status of \code{repos codespace}
#'   (0 for success).
#'
#' @details
#' This function is a wrapper around \code{repos codespace}.
#'
#' @examples
#' \dontrun{
#' # Configure Codespaces with default devcontainer path
#' repos_codespace()
#'
#' # Specify devcontainer paths
#' repos_codespace(devcontainer = ".devcontainer/devcontainer.json")
#'
#' # Multiple devcontainer paths
#' repos_codespace(devcontainer = c("path1/devcontainer.json",
#'                                  "path2/devcontainer.json"))
#' }
#'
#' @export
repos_codespace <- function(file = NULL, devcontainer = NULL, permissions = NULL,
                            tool = NULL, debug = FALSE, debug_file = NULL, ...) {
  args <- character()

  if (!is.null(file)) {
    args <- c(args, "-f", file)
  }

  if (!is.null(devcontainer)) {
    for (dc in devcontainer) {
      args <- c(args, "-d", dc)
    }
  }

  if (!is.null(permissions)) {
    args <- c(args, "--permissions", permissions)
  }

  if (!is.null(tool)) {
    warning(
      "repos_codespace(tool=...) is not supported by the Go CLI and was ignored.",
      call. = FALSE
    )
  }

  if (isTRUE(debug)) {
    args <- c(args, "--debug")
  }

  if (!is.null(debug_file)) {
    if (isTRUE(debug_file)) {
      args <- c(args, "--debug-file")
    } else {
      args <- c(args, "--debug-file", debug_file)
    }
  }

  additional_args <- c(...)
  if (length(additional_args) > 0) {
    args <- c(args, additional_args)
  }

  run_repos_script("codespace", args = args)
}

#' Run Pipeline Across Repositories
#'
#' Execute a script inside each cloned repository.
#'
#' @param file Path to repos list file (default: repos.list)
#' @param script Script to run in each repo, relative to repo root (default: run.sh)
#' @param include Character vector or comma-separated string of repo names to include
#' @param exclude Character vector or comma-separated string of repo names to exclude
#' @param ensure_setup Logical. If \code{TRUE}, clone repositories before executing scripts
#' @param skip_deps Logical. If \code{TRUE}, skip the install-r-deps step
#' @param dry_run Logical. If \code{TRUE}, show what would be done without executing
#' @param verbose Logical. If \code{TRUE}, enable verbose logging
#' @param continue_on_error Logical. If \code{TRUE}, continue on failure and report all results
#' @param ... Additional arguments passed directly to \code{repos run} as-is.
#'   Useful for passing custom flags or for backward compatibility.
#'
#' @return Invisibly returns the exit status of \code{repos run} (0 for
#'   success).
#'
#' @details
#' This function is a wrapper around \code{repos run}.
#' It will:
#' \itemize{
#'   \item Optionally clone repositories (via \code{repos clone}) before running scripts
#'   \item Optionally install R dependencies
#'   \item Execute the target script (default: \code{run.sh}) in each repository
#'   \item Print a per-repo summary at the end of execution
#' }
#' In script mode, lines flagged with \code{--dont-run} in \code{repos.list}
#' are skipped. Hugging Face dataset/model entries are also skipped
#' automatically.
#'
#' @examples
#' \dontrun{
#' # Run the default script (run.sh) in each repo
#' repos_run()
#'
#' # Run a custom script
#' repos_run(script = "build.sh")
#'
#' # Continue past failures
#' repos_run(continue_on_error = TRUE)
#'
#' # Dry-run mode
#' repos_run(dry_run = TRUE)
#'
#' # Include only specific repos
#' repos_run(include = c("repo1", "repo2"))
#'
#' # Exclude specific repos
#' repos_run(exclude = "repo3")
#'
#' # Multiple options
#' repos_run(script = "test.sh", verbose = TRUE, ensure_setup = TRUE)
#'
#' # Backward compatibility - still works
#' repos_run("--script", "build.sh", "--dry-run")
#' }
#'
#' @export
repos_run <- function(file = NULL, script = NULL, include = NULL, exclude = NULL,
                      ensure_setup = FALSE, skip_deps = FALSE, dry_run = FALSE,
                      verbose = FALSE, continue_on_error = FALSE, ...) {
  args <- character()
  
  # Build argument vector from named parameters
  if (!is.null(file)) {
    args <- c(args, "-f", file)
  }
  
  if (!is.null(script)) {
    args <- c(args, "--script", script)
  }
  
  if (!is.null(include)) {
    include_str <- if (length(include) > 1) paste(include, collapse = ",") else include
    args <- c(args, "-i", include_str)
  }
  
  if (!is.null(exclude)) {
    exclude_str <- if (length(exclude) > 1) paste(exclude, collapse = ",") else exclude
    args <- c(args, "-e", exclude_str)
  }
  
  if (isTRUE(ensure_setup)) {
    args <- c(args, "--ensure-setup")
  }
  
  if (isTRUE(skip_deps)) {
    args <- c(args, "--skip-deps")
  }
  
  if (isTRUE(dry_run)) {
    args <- c(args, "--dry-run")
  }
  
  if (isTRUE(verbose)) {
    args <- c(args, "--verbose")
  }
  
  if (isTRUE(continue_on_error)) {
    args <- c(args, "--continue-on-error")
  }
  
  # Append any additional arguments passed via ...
  additional_args <- c(...)
  if (length(additional_args) > 0) {
    args <- c(args, additional_args)
  }
  
  run_repos_script("run", args = args)
}
