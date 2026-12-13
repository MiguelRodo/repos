#!/usr/bin/env bash
# Exercise the user-local installer against a local Linux/amd64 release fixture.
set -euo pipefail
umask 002
root="$(mktemp -d)"
trap 'rm -rf "$root"' EXIT
export HOME="$root/home" XDG_STATE_HOME="$root/state"
export PATH="$root/bin:$HOME/.local/bin:$PATH"
mkdir -p "$root/bin"
target="$HOME/.local/bin/repos"
history="$HOME/.local/bin/.repos-self-update"
receipt="$XDG_STATE_HOME/repos/install-dir"
export fixture="${1:?pass the Linux repos release binary}"
export digest
digest="$(sha256sum "$fixture" | awk '{print $1}')"
unset REPOS_DOWNLOAD_BASE_URL REPOS_VERSION
cat >"$root/bin/curl" <<'CURL'
#!/usr/bin/env bash
set -eu
case "$4" in
  "https://api.github.com/repos/MiguelRodo/repos/releases/$expected_selector")
    printf '{"tag_name":"v2.11.0","draft":false,"prerelease":false,"assets":[{"name":"repos_linux_amd64","digest":"sha256:%s","state":"uploaded"}]}' "$digest" >"$6" ;;
  https://github.com/MiguelRodo/repos/releases/download/v2.11.0/repos_linux_amd64)
    cp "$fixture" "$6" ;;
  *) exit 1 ;;
esac
CURL
chmod +x "$root/bin/curl"
expect_failure() {
  if bash install-local.sh; then echo "Unexpected installer success" >&2; exit 1; fi
  test ! -e "$target"
}

export expected_selector=latest
REPOS_VERSION='' expect_failure
test ! -e "$target"
bash install-local.sh
test "$(stat -c %a "$HOME/.local/bin")" = 700
test "$(cat "$receipt")" = "$HOME/.local/bin"
result="$("$target" self-update --rollback 2>&1 || true)"
[[ "$result" == *method=standalone* ]]
mkdir -p "$history"
cp "$target" "$history/2.11.0-$digest"
bash uninstall-local.sh
export expected_selector=tags/v2.11.0 REPOS_VERSION=2.11.0
expect_failure
mv "$history" "$root/previous"
cmp "$root/previous/2.11.0-$digest" "$fixture"
chmod 775 "$HOME/.local"
expect_failure
test "$(stat -c %a "$HOME/.local")" = 775
chmod 755 "$HOME/.local"
chmod 775 "$HOME/.local/bin"
expect_failure
test "$(stat -c %a "$HOME/.local/bin")" = 775
chmod 755 "$HOME/.local/bin"
mkdir "$receipt"
expect_failure
rmdir "$receipt"
bash install-local.sh
cmp "$target" "$fixture"
bash uninstall-local.sh
expected_selector=latest REPOS_VERSION=latest bash install-local.sh
cmp "$target" "$fixture"
