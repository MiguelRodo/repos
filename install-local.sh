#!/usr/bin/env bash
# install-local.sh - Install repos CLI to the user's .local/bin

set -euo pipefail
umask 077

RELEASE_REPO="${REPOS_RELEASE_REPO:-MiguelRodo/repos}"
BINARY_NAME="${REPOS_BINARY_NAME:-repos}"
DOWNLOAD_BASE_URL="${REPOS_DOWNLOAD_BASE_URL:-}"
STATE_DIR="${XDG_STATE_HOME:-$HOME/.local/state}/repos"
STATE_FILE="${STATE_DIR}/install-dir"

map_os() {
  case "$(uname -s)" in
    Linux) echo "linux" ;;
    Darwin) echo "darwin" ;;
    *)
      echo -e "Error: Unsupported OS: $(uname -s)" >&2
      exit 1
      ;;
  esac
}

map_arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo "amd64" ;;
    arm64|aarch64) echo "arm64" ;;
    *)
      echo -e "Error: Unsupported architecture: $(uname -m)" >&2
      exit 1
      ;;
  esac
}

INSTALL_DIR="$HOME/.local/bin"
if [[ ! "$RELEASE_REPO" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ || ! "$BINARY_NAME" =~ ^[A-Za-z0-9_-]+$ ]]; then
  echo 'Invalid release repository or binary name.' >&2
  exit 1
fi
target="$INSTALL_DIR/$BINARY_NAME"
if command -v "$BINARY_NAME" >/dev/null || [[ -e "$target" || -L "$target" ]]; then
  echo "Existing $BINARY_NAME installation. Use $BINARY_NAME self-update, brew upgrade $BINARY_NAME or apt-get install --only-upgrade $BINARY_NAME." >&2
  exit 1
fi
rollback="$INSTALL_DIR/.repos-self-update"
if [[ -e "$rollback" || -L "$rollback" ]]; then
  echo "Previous update state at $rollback. Move it outside PATH before reinstalling, preserving the backup." >&2
  exit 1
fi
if command -v sha256sum >/dev/null 2>&1; then
  sha256_tool=(sha256sum)
elif command -v shasum >/dev/null 2>&1; then
  sha256_tool=(shasum -a 256)
else
  echo 'Error: sha256sum or shasum is required; refusing unverified installation.' >&2
  exit 1
fi

OS_NAME="$(map_os)"
ARCH_NAME="$(map_arch)"
echo "Detected platform: ${OS_NAME}/${ARCH_NAME}"
echo "Install directory: ${INSTALL_DIR}"

ASSET_CANDIDATES=(
  "${BINARY_NAME}_${OS_NAME}_${ARCH_NAME}"
  "${BINARY_NAME}-${OS_NAME}-${ARCH_NAME}"
)

TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/repos-install.XXXXXX")"
trap 'rm -rf "$TMP_DIR"' EXIT
TMP_BIN="$TMP_DIR/binary"
TMP_SUM="$TMP_DIR/checksums.txt"
DOWNLOADED_ASSET=""
expected_sum=""
immutable=false

selector=latest
if [[ "${REPOS_VERSION-latest}" != latest ]]; then
  if [[ ! "$REPOS_VERSION" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ || -n "$DOWNLOAD_BASE_URL" ]]; then
    echo 'Error: use REPOS_VERSION=X.Y.Z with GitHub Releases.' >&2
    exit 1
  fi
  selector="tags/v$REPOS_VERSION"
fi

# Resolve the release once. The tag and digest come from the same GitHub release
# metadata response; the actual binary is fetched from that tag, not latest.
if [ -z "$DOWNLOAD_BASE_URL" ]; then
  curl --proto =https -fsSL "https://api.github.com/repos/${RELEASE_REPO}/releases/$selector" -o "$TMP_DIR/release.json"
  if command -v jq >/dev/null 2>&1; then
    selection="$(jq -er --arg first "${ASSET_CANDIDATES[0]}" --arg second "${ASSET_CANDIDATES[1]}" '
      select(.draft == false and .prerelease == false) | . as $release |
      ([.assets[] | select(.name == $first)] | if length == 0 then [$release.assets[] | select(.name == $second)] else . end) |
      if length != 1 or .[0].state != "uploaded" then error("expected exactly one release asset") else .[0] end |
      [$release.tag_name, .name, .digest, ($release.immutable // false)] | @tsv' "$TMP_DIR/release.json")"
  elif command -v python3 >/dev/null 2>&1; then
    selection="$(python3 - "$TMP_DIR/release.json" "${ASSET_CANDIDATES[@]}" <<'PY'
import json
import sys

with open(sys.argv[1], encoding='utf-8') as source:
    release = json.load(source)
if release['draft'] or release['prerelease']:
    sys.exit('Error: expected a published stable release')
for name in sys.argv[2:]:
    matches = [asset for asset in release['assets'] if asset['name'] == name]
    if matches:
        if len(matches) != 1 or matches[0]['state'] != 'uploaded':
            sys.exit('Error: duplicate or incomplete release asset')
        print(release['tag_name'], name, matches[0].get('digest') or '', str(release.get('immutable', False)).lower(), sep='\t')
        break
else:
    sys.exit('Error: release binary not found')
PY
    )"
  else
    echo 'Error: jq or python3 is required to read GitHub release digests.' >&2
    exit 1
  fi
  IFS=$'\t' read -r tag DOWNLOADED_ASSET digest immutable <<< "$selection"
  if [[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ || ! "$digest" =~ ^sha256:[0-9a-fA-F]{64}$ ]] ||
     [[ "$DOWNLOADED_ASSET" != "${ASSET_CANDIDATES[0]}" && "$DOWNLOADED_ASSET" != "${ASSET_CANDIDATES[1]}" ]]; then
    echo 'Error: missing or invalid release tag, asset or SHA-256 digest; refusing installation.' >&2
    exit 1
  fi
  if [[ "$selector" != latest && "$selector" != "tags/$tag" ]]; then
    echo 'Error: release did not match requested version.' >&2
    exit 1
  fi
  expected_sum="${digest#sha256:}"
  DOWNLOAD_BASE_URL="https://github.com/${RELEASE_REPO}/releases/download/${tag}"
  TMP_BIN="$TMP_DIR/$DOWNLOADED_ASSET"
  curl --proto =https -fsSL "${DOWNLOAD_BASE_URL}/${DOWNLOADED_ASSET}" -o "$TMP_BIN"
else
  # Explicit mirror/fixture URLs must supply checksums.txt for their exact assets.
  for asset in "${ASSET_CANDIDATES[@]}"; do
    if curl -fsSL "${DOWNLOAD_BASE_URL}/${asset}" -o "$TMP_BIN"; then
      DOWNLOADED_ASSET="$asset"
      break
    fi
  done
  if [ -z "$DOWNLOADED_ASSET" ]; then
    echo 'Error: release binary not found.' >&2
    exit 1
  fi
  curl -fsSL "${DOWNLOAD_BASE_URL}/checksums.txt" -o "$TMP_SUM"
  expected_sum="$(awk -v asset="$DOWNLOADED_ASSET" '$2 == asset || $2 == "*" asset {print $1}' "$TMP_SUM")"
fi

if [[ ! "$expected_sum" =~ ^[0-9a-fA-F]{64}$ ]]; then
  echo 'Error: expected exactly one valid SHA-256 checksum; refusing installation.' >&2
  exit 1
fi
actual_sum="$("${sha256_tool[@]}" "$TMP_BIN" | awk '{print $1}')"
if [[ "$(printf '%s' "$expected_sum" | tr A-F a-f)" != "$actual_sum" ]]; then
  echo "Error: checksum verification failed for ${DOWNLOADED_ASSET}." >&2
  exit 1
fi
if [[ "$immutable" == true ]]; then
  if command -v gh >/dev/null; then
    gh release verify-asset "$tag" "$TMP_BIN" --repo "github.com/$RELEASE_REPO"
  else
    echo 'GitHub CLI unavailable. Verified the release API digest only.' >&2
  fi
fi
echo "Verified SHA-256 for ${DOWNLOADED_ASSET}."

if [[ ! -s "$TMP_BIN" ]]; then echo 'Empty release binary.' >&2; exit 1; fi
# Validate each directory before creating anything below it.
for dir in "$HOME/.local" "$INSTALL_DIR"; do
  mkdir -p "$dir"
  permissions="$(find "$dir" -prune \( -perm -020 -o -perm -002 \) -print)"
  if [[ $EUID == 0 || ! -O "$dir" || ! -w "$dir" || ! -x "$dir" ||
        -n "$permissions" || "$(cd "$dir" && pwd -P)" != "$dir" ]]; then
    echo "Use a user-owned $dir without symlinks or group/other write access. Do not use sudo." >&2
    exit 1
  fi
done
mkdir -p "$STATE_DIR"
stage="$(mktemp "$INSTALL_DIR/.repos-install.XXXXXX")"
trap 'rm -rf "$TMP_DIR"; rm -f "$stage"' EXIT
receipt="$(mktemp "$STATE_DIR/.install-dir.XXXXXX")"
trap 'rm -rf "$TMP_DIR"; rm -f "$stage" "$receipt"' EXIT
cp "$TMP_BIN" "$stage"
chmod 0755 "$stage"
printf '%s\n' "$INSTALL_DIR" > "$receipt"
# Never publish a command without a matching uninstall receipt.
if [[ -e "$STATE_FILE" || -L "$STATE_FILE" ]]; then
  if [[ -L "$STATE_FILE" || ! -f "$STATE_FILE" ]] || ! cmp -s "$receipt" "$STATE_FILE"; then
    echo "Conflicting installation record at $STATE_FILE. Inspect it and move it aside before retrying." >&2
    exit 1
  fi
else
  ln "$receipt" "$STATE_FILE"
fi
if ! ln "$stage" "$target"; then
  if [[ "$receipt" -ef "$STATE_FILE" ]]; then rm -f "$STATE_FILE"; fi
  exit 1
fi
echo "Installed $target. Add $INSTALL_DIR to PATH if needed."
