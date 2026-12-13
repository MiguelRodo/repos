"""
repos - Multi-Repository Management Tool

A Python wrapper for the repos Go CLI that manages multiple related Git repositories.
"""

import os
import re
import sys
import subprocess
import warnings
from typing import Optional, List, Sequence, Union

__version__ = "2.10.0"

# Version of the repos CLI targeted by this package.
# Update alongside the package version when the wrapper changes.
_BUNDLED_CLI_VERSION = "2.10.0"

def _warn_installer_failure(step: str, returncode: int) -> None:
    print(
        f"Warning: {step} step failed with status {returncode}."
        " Check the output above for details.",
        file=sys.stderr,
    )


def bundled_cli_version() -> str:
    """
    Return the version of the repos CLI targeted by this package.

    Returns:
        str: The targeted CLI version (e.g. ``"2.10.0"``).

    Examples:
        >>> from repos import bundled_cli_version
        >>> bundled_cli_version()
        '2.10.0'
    """
    return _BUNDLED_CLI_VERSION


def installed_cli_version() -> Optional[str]:
    """
    Return the version of the repos CLI installed on the system PATH, or None.

    Runs ``repos --version`` using the system-wide ``repos`` binary.  If no
    system-wide ``repos`` CLI is found, returns ``None`` instead of raising an
    exception.

    Returns:
        str or None: The installed CLI version string, or ``None`` if not found.

    Examples:
        >>> from repos import installed_cli_version
        >>> ver = installed_cli_version()
        >>> print(ver)   # e.g. "1.1.0" or None
    """
    import shutil
    if shutil.which("repos") is None:
        return None
    try:
        result = subprocess.run(
            ["repos", "--version"],
            capture_output=True,
            text=True,
            check=False,
        )
        output = result.stdout.strip() or result.stderr.strip()
        return re.sub(r"^(repos version )?v?", "", output) if output else None
    except Exception:
        return None


def install_cli(run: bool = False) -> None:
    """
    Print OS-appropriate instructions for installing the repos CLI globally.

    The Python package requires the ``repos`` CLI to be installed and available
    on your ``PATH``. This function prints the recommended installation command
    for your platform and, when *run* is ``True``, also executes it.

    Args:
        run (bool): If ``True``, attempt to run the installer automatically
            (Linux and macOS only; ignored on Windows).  Default is ``False``.

    Returns:
        None

    Examples:
        >>> from repos import install_cli
        >>> # Print installation instructions for your OS
        >>> install_cli()

        >>> # Print instructions AND run the installer
        >>> install_cli(run=True)
    """
    import platform
    system = platform.system()

    if system == "Linux":
        print("To install the repos CLI on Ubuntu/Debian, choose one of:\n")
        print("  # Option 1: APT repository (recommended — keeps repos up to date):")
        print("  sudo apt-get install -y curl gpg")
        print("  curl -fsSL https://miguelrodo.github.io/apt-miguelrodo/KEY.gpg \\")
        print("     | sudo gpg --dearmor -o /usr/share/keyrings/apt-miguelrodo.gpg")
        print('  echo "deb [signed-by=/usr/share/keyrings/apt-miguelrodo.gpg] '
              'https://miguelrodo.github.io/apt-miguelrodo stable main" \\')
        print("     | sudo tee /etc/apt/sources.list.d/apt-miguelrodo.list >/dev/null")
        print("  sudo apt-get update && sudo apt-get install -y repos\n")
        print("  # Option 2: User-level install (no sudo required):")
        print("  git clone https://github.com/MiguelRodo/repos.git /tmp/repos-cli")
        print("  bash /tmp/repos-cli/install-local.sh\n")
        if run:
            print("Running user-level installer...")
            import tempfile
            tmp = os.path.join(tempfile.mkdtemp(), "repos-cli")
            try:
                subprocess.run(
                    ["git", "clone", "https://github.com/MiguelRodo/repos.git", tmp],
                    check=True,
                )
            except subprocess.CalledProcessError as e:
                _warn_installer_failure("git clone", e.returncode)
                return
            try:
                subprocess.run(
                    ["bash", os.path.join(tmp, "install-local.sh")],
                    check=True,
                )
            except subprocess.CalledProcessError as e:
                _warn_installer_failure("install-local.sh", e.returncode)
    elif system == "Darwin":
        print("To install the repos CLI on macOS, run:\n")
        print("  brew tap MiguelRodo/tap")
        print("  brew install repos\n")
        if run:
            print("Running Homebrew installer...")
            ret = subprocess.run(
                "brew tap MiguelRodo/tap && brew install repos", shell=True
            ).returncode
            if ret != 0:
                print(
                    f"Warning: installer exited with status {ret}."
                    " Check the output above for details.",
                    file=sys.stderr,
                )
    elif system == "Windows":
        print("To install the repos CLI on Windows, run in PowerShell:\n")
        print("  scoop bucket add repos https://github.com/MiguelRodo/scoop-bucket")
        print("  scoop install repos\n")
        print("For a standalone installation, see:")
        print("  https://miguelrodo.github.io/repos/install.html\n")
        print("(Automatic installation via run=True is not supported on Windows.)")
    else:
        print("To install the repos CLI, see the installation guide:")
        print("  https://miguelrodo.github.io/repos/install.html\n")


def run_repos_command(command: str, args=None):
    """
    Run the installed repos CLI with a subcommand and arguments.
    """
    cmd = ["repos", command]
    if args:
        cmd.extend(args)
    return subprocess.run(cmd, check=True, text=True)


def self_update(*args: str):
    """Pass self-update flags directly to the CLI, e.g. self_update("--check")."""
    return run_repos_command("self-update", list(args))


def workspace(
    file: Optional[str] = None,
    debug: bool = False,
    debug_file: Optional[Union[bool, str]] = None,
    **kwargs
):
    """
    Generate or update the VS Code multi-root workspace file.

    Args:
        file: Path to repos list file (default: repos.list)
        debug: If True, enable debug output to stderr
        debug_file: Enable debug output to file (auto-generated if True, or specify path)
        **kwargs: Additional keyword arguments (captured but ignored, for extensibility)

    Returns:
        subprocess.CompletedProcess object

    Examples:
        >>> # Generate workspace from default repos.list
        >>> workspace()

        >>> # Use a different file
        >>> workspace(file="my-repos.list")
    """
    script_args = []

    if file is not None:
        script_args.extend(["-f", file])

    if debug:
        script_args.append("--debug")

    if debug_file is not None:
        if debug_file is True:
            script_args.append("--debug-file")
        else:
            script_args.extend(["--debug-file", debug_file])

    return run_repos_command("workspace", script_args)


def workspace_raw(*args):
    """
    Generate or update the VS Code workspace file (raw argument passing).

    Args:
        *args: Command-line arguments to pass directly to repos workspace

    Returns:
        subprocess.CompletedProcess object

    Examples:
        >>> workspace_raw("-f", "custom.list")
    """
    return run_repos_command("workspace", list(args))


def codespace(
    file: Optional[str] = None,
    devcontainer: Optional[Union[str, List[str]]] = None,
    permissions: Optional[str] = None,
    tool: Optional[str] = None,
    debug: bool = False,
    debug_file: Optional[Union[bool, str]] = None,
    **kwargs
):
    """
    Configure GitHub Codespaces authentication.

    Updates devcontainer.json with codespaces permissions for managed repositories
    that has a devcontainer.json.

    Args:
        file: Path to repos list file (default: repos.list)
        devcontainer: Path(s) to devcontainer.json file(s)
        permissions: Permission level for repos codespace
            ("default", "all", or "contents")
        tool: Deprecated and ignored (kept for backward compatibility)
        debug: If True, enable debug output to stderr
        debug_file: Enable debug output to file (auto-generated if True, or specify path)
        **kwargs: Additional keyword arguments (captured but ignored, for extensibility)

    Returns:
        subprocess.CompletedProcess object

    Examples:
        >>> # Configure with default devcontainer path
        >>> codespace()

        >>> # Specify devcontainer paths
        >>> codespace(devcontainer=".devcontainer/devcontainer.json")

        >>> # Multiple devcontainer paths
        >>> codespace(devcontainer=[".devcontainer/devcontainer.json",
        ...                         ".devcontainer/prebuild/devcontainer.json"])
    """
    script_args = []

    if file is not None:
        script_args.extend(["-f", file])

    if devcontainer is not None:
        devcontainers = [devcontainer] if isinstance(devcontainer, str) else devcontainer
        for dc in devcontainers:
            script_args.extend(["-d", dc])

    if permissions is not None:
        script_args.extend(["--permissions", permissions])

    if tool is not None:
        warnings.warn(
            "codespace(tool=...) is not supported by the Go CLI and will be ignored.",
            DeprecationWarning,
            stacklevel=2,
        )

    if debug:
        script_args.append("--debug")

    if debug_file is not None:
        if debug_file is True:
            script_args.append("--debug-file")
        else:
            script_args.extend(["--debug-file", debug_file])

    return run_repos_command("codespace", script_args)


def codespace_raw(*args):
    """
    Configure GitHub Codespaces authentication (raw argument passing).

    Args:
        *args: Command-line arguments to pass directly to repos codespace

    Returns:
        subprocess.CompletedProcess object

    Examples:
        >>> codespace_raw("-d", ".devcontainer/devcontainer.json")
    """
    return run_repos_command("codespace", list(args))


def run(
    file: Optional[str] = None,
    script: Optional[str] = None,
    include: Optional[Union[str, List[str]]] = None,
    exclude: Optional[Union[str, List[str]]] = None,
    ensure_setup: bool = False,
    skip_deps: bool = False,
    dry_run: bool = False,
    verbose: bool = False,
    continue_on_error: bool = False,
    **kwargs
):
    """
    Execute a script inside each cloned repository.
    
    Args:
        file: Path to repos list file (default: repos.list)
        script: Script to run in each repo, relative to repo root (default: run.sh)
        include: Repo name(s) to include (string or list of strings)
        exclude: Repo name(s) to exclude (string or list of strings)
        ensure_setup: If True, clone repositories before executing scripts
        skip_deps: If True, skip the install-r-deps step
        dry_run: If True, show what would be done without executing
        verbose: If True, enable verbose logging
        continue_on_error: If True, continue on failure and report all results
        **kwargs: Additional keyword arguments (captured but ignored, for extensibility)

    Notes:
        In script mode, repos.list lines with ``--dont-run`` are skipped.
        Hugging Face dataset/model entries are also skipped automatically.
        
    Returns:
        subprocess.CompletedProcess object
        
    Examples:
        >>> # Run the default script (run.sh) in each repo
        >>> run()
        
        >>> # Run a custom script
        >>> run(script="build.sh")
        
        >>> # Continue past failures
        >>> run(continue_on_error=True)
        
        >>> # Dry-run mode
        >>> run(dry_run=True)
        
        >>> # Include only specific repos
        >>> run(include=["repo1", "repo2"])
        
        >>> # Exclude specific repos
        >>> run(exclude="repo3")
        
        >>> # Multiple options
        >>> run(script="test.sh", verbose=True, ensure_setup=True)
    """
    script_args = []
    
    # Build argument list from keyword parameters
    if file is not None:
        script_args.extend(["-f", file])
    
    if script is not None:
        script_args.extend(["--script", script])
    
    if include is not None:
        include_str = ",".join(include) if isinstance(include, list) else include
        script_args.extend(["-i", include_str])
    
    if exclude is not None:
        exclude_str = ",".join(exclude) if isinstance(exclude, list) else exclude
        script_args.extend(["-e", exclude_str])
    
    if ensure_setup:
        script_args.append("--ensure-setup")
    
    if skip_deps:
        script_args.append("--skip-deps")
    
    if dry_run:
        script_args.append("--dry-run")
    
    if verbose:
        script_args.append("--verbose")
    
    if continue_on_error:
        script_args.append("--continue-on-error")
    
    return run_repos_command("run", script_args)


def run_raw(*args):
    """
    Execute a script inside each cloned repository (raw argument passing).
    
    This function provides backward compatibility for passing raw command-line arguments.
    For idiomatic Python usage, use run() with keyword arguments instead.
    
    Args:
        *args: Command-line arguments to pass directly to repos run
        
    Returns:
        subprocess.CompletedProcess object
        
    Examples:
        >>> # Backward compatibility - raw argument passing
        >>> run_raw("--script", "build.sh", "--dry-run")
        >>> run_raw("-f", "custom.list", "--continue-on-error")
    """
    return run_repos_command("run", list(args))


def clone(
    file: Optional[str] = None,
    debug: bool = False,
    debug_file: Optional[Union[bool, str]] = None,
    fetch_mode: Optional[str] = None,
    depth: Optional[int] = None,
    fetch_branches: Optional[Union[str, Sequence[str]]] = None,
    **kwargs
):
    """
    Clone repositories listed in a repos.list file.

    Each non-empty, non-comment line in the list file describes one cloning
    instruction (full repo, specific branch, worktree branch, or Hugging Face
    repo with ``hf:`` prefix).  See the
    `repos.list format <https://miguelrodo.github.io/repos/repos-list.html>`_
    for the full syntax.
    Hugging Face entries require ``huggingface-cli`` (install with
    ``pip install huggingface_hub[cli]``).
    For HF entries, ``@branch``/``@revision`` fallback semantics work the same
    way as Git entries in ``repos.list``, and Git-only clone flags on HF lines
    are safely ignored with warnings by the CLI.

    Global flags in repos.list (``--worktree``) are automatically applied.

    Fetch modes for new independent clones:

    * ``"default"`` tracks the requested branch and the remote default branch.
      This is the CLI default.
    * ``"single"`` fetches only the requested ref.
    * ``"deferred"`` restores the previous behaviour of fetching the selected
      ref first and all branches on later fetches.
    * ``"all"`` fetches all branches immediately.

    Args:
        file: Path to repos list file (default: repos.list, or
            repos-to-clone.list if repos.list is absent)
        debug: If True, enable debug tracing to stderr
        debug_file: Enable debug tracing to file (auto-generated if True,
            or specify an explicit path)
        fetch_mode: Leave unset to respect the list file, or select a mode above.
        fetch_branches: Sequence or comma-separated string of extra branches to
            track alongside the requested and default branches. Leave fetch_mode
            unset when using this option.
        depth: Optional shallow clone depth. Must be a positive integer.
        **kwargs: Additional keyword arguments (captured but ignored, for extensibility)

    Returns:
        subprocess.CompletedProcess object

    Examples:
        >>> clone()
        >>> clone(file="my-repos.list")
        >>> clone(debug=True)
        >>> clone(fetch_branches=["develop", "testing"])
        >>> clone(fetch_mode="single")   # CI/CD — strict single-branch isolation
        >>> clone(fetch_mode="all")      # download all branches upfront
        >>> clone(depth=1)               # opt-in shallow clone
    """
    script_args = []

    if file is not None:
        script_args.extend(["-f", file])

    if debug:
        script_args.append("--debug")

    if debug_file is not None:
        if debug_file is True:
            script_args.append("--debug-file")
        else:
            script_args.extend(["--debug-file", debug_file])

    if fetch_branches is not None:
        if fetch_mode is not None:
            raise ValueError("Use only one of fetch_mode and fetch_branches")
        if isinstance(fetch_branches, str):
            fetch_branches = [fetch_branches]
        if not isinstance(fetch_branches, Sequence) or not fetch_branches or not all(
            isinstance(name, str) and name for name in fetch_branches
        ):
            raise ValueError("fetch_branches must contain non-empty branch names")
        script_args.append("--fetch-branches=" + ",".join(fetch_branches))
    elif fetch_mode is not None:
        _fetch_flag_map = {
            "default":  "--fetch-default",
            "deferred": "--fetch-all-deferred",
            "single":   "--fetch-single",
            "all":      "--fetch-all",
        }
        flag = _fetch_flag_map.get(fetch_mode)
        if flag is None:
            raise ValueError(
                f"fetch_mode must be 'default', 'deferred', 'single', or 'all'; got: {fetch_mode!r}"
            )
        script_args.append(flag)

    if depth is not None:
        if isinstance(depth, bool) or not isinstance(depth, int) or depth <= 0:
            raise ValueError(f"depth must be a positive integer; got: {depth!r}")
        script_args.extend(["--depth", str(depth)])

    return run_repos_command("clone", script_args)


def clone_raw(*args):
    """
    Clone repositories listed in a repos.list file (raw argument passing).

    Args:
        *args: Command-line arguments to pass directly to repos clone

    Returns:
        subprocess.CompletedProcess object

    Examples:
        >>> clone_raw("-f", "my-repos.list")
        >>> clone_raw("--debug")
    """
    return run_repos_command("clone", list(args))
