#!/usr/bin/env python3
"""Test Python wrapper functions with idiomatic syntax"""

import sys
import warnings
from pathlib import Path

# Add src to path to import repos module
repo_root = Path(__file__).parent.parent
sys.path.insert(0, str(repo_root / "src"))

# Import the module
import repos

# Mock run_repos_command to capture arguments
test_args = {}

def mock_run_repos_command(command, args=None):
    global test_args
    test_args = {"command": command, "args": args or []}
    # Return a mock CompletedProcess
    class MockResult:
        returncode = 0
    return MockResult()

# Replace the real function with our mock
repos.run_repos_command = mock_run_repos_command

# Test tracking
test_count = 0
pass_count = 0
fail_count = 0

def test(description, func):
    global test_count, pass_count, fail_count
    test_count += 1
    print(f"Test {test_count}: {description}... ", end="")
    
    try:
        func()
        print("PASSED")
        pass_count += 1
    except AssertionError as e:
        print(f"FAILED\n  Error: {e}")
        fail_count += 1
    except Exception as e:
        print(f"FAILED\n  Unexpected error: {e}")
        fail_count += 1

def test_self_update():
    repos.self_update("--check", "--version", "2.10.0")
    assert test_args == {"command": "self-update", "args": ["--check", "--version", "2.10.0"]}


test("self-update preserves CLI arguments", test_self_update)

# Test version utilities
def test_bundled_cli_version():
    version = repos.bundled_cli_version()
    assert isinstance(version, str), f"Expected string, got {type(version)}"
    assert version == repos._BUNDLED_CLI_VERSION, f"Expected {repos._BUNDLED_CLI_VERSION}, got {version}"

def test_clone_fetch_policy():
    repos.clone()
    assert test_args["args"] == []
    for mode, flag in [("default", "--fetch-default"), ("single", "--fetch-single"),
                       ("deferred", "--fetch-all-deferred"), ("all", "--fetch-all")]:
        repos.clone(fetch_mode=mode)
        assert test_args["args"] == [flag]
    for branches in (["develop", "testing"], "develop,testing"):
        repos.clone(fetch_branches=branches)
        assert test_args["args"] == ["--fetch-branches=develop,testing"]

def test_clone_invalid_fetch_policy():
    for kwargs in ({"fetch_mode": "single", "fetch_branches": "testing"},
                   {"fetch_branches": []}):
        try:
            repos.clone(**kwargs)
        except ValueError as e:
            assert "fetch_branches" in str(e)
        else:
            raise AssertionError(f"Expected ValueError for {kwargs}")

def test_clone_depth():
    repos.clone(depth=1)
    assert test_args["command"] == "clone"
    assert "--depth" in test_args["args"]
    depth_idx = test_args["args"].index("--depth")
    assert test_args["args"][depth_idx + 1] == "1"

def test_clone_invalid_depth():
    try:
        repos.clone(depth=0)
    except ValueError as e:
        assert "depth must be a positive integer" in str(e)
        return
    raise AssertionError("Expected ValueError for non-positive depth")

def test_clone_bool_depth_rejected():
    try:
        repos.clone(depth=True)
    except ValueError as e:
        assert "depth must be a positive integer" in str(e)
        return
    raise AssertionError("Expected ValueError for boolean depth")

def test_workspace_no_args():
    repos.workspace()
    assert test_args["command"] == "workspace"
    assert test_args["args"] == []

def test_workspace_file():
    repos.workspace(file="custom.list")
    assert test_args["command"] == "workspace"
    assert "-f" in test_args["args"]
    assert "custom.list" in test_args["args"]

def test_workspace_debug():
    repos.workspace(debug=True)
    assert test_args["command"] == "workspace"
    assert "--debug" in test_args["args"]

def test_workspace_debug_file_bool():
    repos.workspace(debug_file=True)
    assert test_args["command"] == "workspace"
    assert "--debug-file" in test_args["args"]

def test_workspace_debug_file_path():
    repos.workspace(debug_file="debug.log")
    assert test_args["command"] == "workspace"
    assert "--debug-file" in test_args["args"]
    assert "debug.log" in test_args["args"]

# Test repos.codespace with idiomatic syntax
def test_codespace_no_args():
    repos.codespace()
    assert test_args["command"] == "codespace"
    assert test_args["args"] == []

def test_codespace_file():
    repos.codespace(file="custom.list")
    assert test_args["command"] == "codespace"
    assert "-f" in test_args["args"]
    assert "custom.list" in test_args["args"]

def test_codespace_devcontainer_list():
    repos.codespace(devcontainer=["path1", "path2"])
    assert test_args["command"] == "codespace"
    dc_indices = [i for i, x in enumerate(test_args["args"]) if x == "-d"]
    assert len(dc_indices) == 2
    assert test_args["args"][dc_indices[0] + 1] == "path1"
    assert test_args["args"][dc_indices[1] + 1] == "path2"

def test_codespace_devcontainer_single():
    repos.codespace(devcontainer="path1")
    assert test_args["command"] == "codespace"
    assert "-d" in test_args["args"]
    assert "path1" in test_args["args"]

def test_codespace_permissions():
    repos.codespace(permissions="all")
    assert test_args["command"] == "codespace"
    assert "--permissions" in test_args["args"]
    assert "all" in test_args["args"]

def test_codespace_tool():
    with warnings.catch_warnings(record=True) as caught:
        warnings.simplefilter("always")
        repos.codespace(tool="jq")
    assert test_args["command"] == "codespace"
    assert "-t" not in test_args["args"]
    assert "jq" not in test_args["args"]
    assert any("codespace(tool=...)" in str(w.message) for w in caught)
    assert any(w.category is DeprecationWarning for w in caught)

def test_codespace_debug():
    repos.codespace(debug=True)
    assert test_args["command"] == "codespace"
    assert "--debug" in test_args["args"]

# Test raw helpers
def test_workspace_raw():
    repos.workspace_raw("-f", "custom.list")
    assert test_args["command"] == "workspace"
    assert "-f" in test_args["args"]
    assert "custom.list" in test_args["args"]

def test_codespace_raw():
    repos.codespace_raw("-d", ".devcontainer/devcontainer.json")
    assert test_args["command"] == "codespace"
    assert "-d" in test_args["args"]
    assert ".devcontainer/devcontainer.json" in test_args["args"]

# Test repos.run with idiomatic syntax
def test_run_no_args():
    repos.run()
    assert test_args["command"] == "run"
    assert test_args["args"] == []

def test_run_script():
    repos.run(script="build.sh")
    assert test_args["command"] == "run"
    assert "--script" in test_args["args"]
    assert "build.sh" in test_args["args"]

def test_run_flags():
    repos.run(dry_run=True, verbose=True)
    assert test_args["command"] == "run"
    assert "--dry-run" in test_args["args"]
    assert "--verbose" in test_args["args"]

def test_run_include_list():
    repos.run(include=["repo1", "repo2"])
    assert test_args["command"] == "run"
    i_idx = test_args["args"].index("-i")
    assert test_args["args"][i_idx + 1] == "repo1,repo2"

def test_run_include_string():
    repos.run(include="repo1,repo2")
    assert test_args["command"] == "run"
    i_idx = test_args["args"].index("-i")
    assert test_args["args"][i_idx + 1] == "repo1,repo2"

def test_run_exclude_string():
    repos.run(exclude="repo3")
    assert test_args["command"] == "run"
    e_idx = test_args["args"].index("-e")
    assert test_args["args"][e_idx + 1] == "repo3"

def test_run_ensure_setup_skip_deps():
    repos.run(ensure_setup=True, skip_deps=True)
    assert test_args["command"] == "run"
    assert "--ensure-setup" in test_args["args"]
    assert "--skip-deps" in test_args["args"]

def test_run_continue_on_error():
    repos.run(continue_on_error=True)
    assert test_args["command"] == "run"
    assert "--continue-on-error" in test_args["args"]

def test_run_file():
    repos.run(file="custom.list")
    assert test_args["command"] == "run"
    assert "-f" in test_args["args"]
    assert "custom.list" in test_args["args"]

# Test backward compatibility
def test_run_backward_compat():
    repos.run_raw("--script", "test.sh", "--dry-run")
    assert test_args["command"] == "run"
    assert "--script" in test_args["args"]
    assert "test.sh" in test_args["args"]
    assert "--dry-run" in test_args["args"]

def test_installed_cli_version():
    from unittest.mock import patch
    with patch("shutil.which", return_value="repos"), patch("subprocess.run") as run:
        for output in ("repos version 2.10.0", "v2.10.0", "2.10.0"):
            run.return_value.stdout = output
            assert repos.installed_cli_version() == "2.10.0"

def test_installed_cli_version_exception():
    import shutil
    import subprocess

    # Save original functions
    orig_which = shutil.which
    orig_run = subprocess.run

    try:
        # Mock shutil.which to pretend CLI is installed
        shutil.which = lambda x: "/usr/local/bin/repos" if x == "repos" else orig_which(x)

        # Mock subprocess.run to raise an exception
        def mock_subprocess_run(*args, **kwargs):
            raise Exception("Mocked subprocess exception")

        subprocess.run = mock_subprocess_run

        # Test the function
        result = repos.installed_cli_version()
        assert result is None, f"Expected None, got {result}"
    finally:
        # Restore original functions
        shutil.which = orig_which
        subprocess.run = orig_run

# Run all tests
if __name__ == "__main__":
    print("Testing Python wrapper functions\n")
    
    test("repos.workspace() with no args", test_workspace_no_args)
    test("repos.workspace(file='custom.list')", test_workspace_file)
    test("repos.workspace(debug=True)", test_workspace_debug)
    test("repos.workspace(debug_file=True)", test_workspace_debug_file_bool)
    test("repos.workspace(debug_file='debug.log')", test_workspace_debug_file_path)
    test("repos.codespace() with no args", test_codespace_no_args)
    test("repos.codespace(file='custom.list')", test_codespace_file)
    test("repos.codespace(devcontainer=['path1', 'path2'])", test_codespace_devcontainer_list)
    test("repos.codespace(devcontainer='path1')", test_codespace_devcontainer_single)
    test("repos.codespace(permissions='all')", test_codespace_permissions)
    test("repos.codespace(tool='jq')", test_codespace_tool)
    test("repos.codespace(debug=True)", test_codespace_debug)
    test("repos.workspace_raw('-f', 'custom.list')", test_workspace_raw)
    test("repos.codespace_raw('-d', '.devcontainer/devcontainer.json')", test_codespace_raw)
    test("repos.clone passes fetch policy to the CLI", test_clone_fetch_policy)
    test("repos.clone rejects conflicting modes and empty branch lists", test_clone_invalid_fetch_policy)
    test("repos.clone(depth=1)", test_clone_depth)
    test("repos.clone(depth=0) raises ValueError", test_clone_invalid_depth)
    test("repos.clone(depth=True) raises ValueError", test_clone_bool_depth_rejected)
    
    test("repos.run() with no args", test_run_no_args)
    test("repos.run(script='build.sh')", test_run_script)
    test("repos.run(dry_run=True, verbose=True)", test_run_flags)
    test("repos.run(include=['repo1', 'repo2'])", test_run_include_list)
    test("repos.run(include='repo1,repo2')", test_run_include_string)
    test("repos.run(exclude='repo3')", test_run_exclude_string)
    test("repos.run(ensure_setup=True, skip_deps=True)", test_run_ensure_setup_skip_deps)
    test("repos.run(continue_on_error=True)", test_run_continue_on_error)
    test("repos.run(file='custom.list')", test_run_file)
    test("repos.run_raw('--script', 'test.sh', '--dry-run') backward compatibility", test_run_backward_compat)

    test("repos.installed_cli_version() parses CLI output", test_installed_cli_version)

    test("repos.bundled_cli_version() returns string", test_bundled_cli_version)

    test("repos.installed_cli_version() handles subprocess Exception", test_installed_cli_version_exception)
    
    print("\n" + "=" * 40)
    print(f"Total tests: {test_count}")
    print(f"Passed: {pass_count}")
    print(f"Failed: {fail_count}")
    print("=" * 40)
    
    sys.exit(0 if fail_count == 0 else 1)
