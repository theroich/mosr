#!/bin/sh
set -eu

MOSR_REPO="${MOSR_REPO:-theroich/mosr}"
MOSR_VERSION="${MOSR_VERSION:-latest}"
MOSR_INSTALL_DIR="${MOSR_INSTALL_DIR:-$HOME/.local/bin}"
MOSR_NO_GH="${MOSR_NO_GH:-0}"
TOKEN="${GITHUB_TOKEN:-${GH_TOKEN:-}}"

log() {
  printf '%s\n' "$*"
}

err() {
  printf 'Error: %s\n' "$*" >&2
  exit 1
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || err "required command not found: $1"
}

detect_os() {
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case "$os" in
    darwin|linux) printf '%s' "$os" ;;
    *) err "unsupported operating system: $os (supported: darwin, linux)" ;;
  esac
}

detect_arch() {
  arch=$(uname -m)
  case "$arch" in
    x86_64|amd64) printf '%s' "amd64" ;;
    arm64|aarch64) printf '%s' "arm64" ;;
    *) err "unsupported architecture: $arch (supported: amd64, arm64)" ;;
  esac
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    err "neither sha256sum nor shasum is installed"
  fi
}

extract_tag_from_json() {
  tr ',' '\n' < "$1" | awk -F'"' '/"tag_name"[[:space:]]*:/ { print $4; exit }'
}

extract_asset_url_from_json() {
  target_name="$2"
  tr '{},' '\n' < "$1" | awk -v target="$target_name" '
    /"url"[[:space:]]*:[[:space:]]*"https:\/\/api\.github\.com\/repos\/[^"]+\/releases\/assets\/[0-9]+"/ {
      line = $0
      sub(/.*"url"[[:space:]]*:[[:space:]]*"/, "", line)
      sub(/".*/, "", line)
      current_url = line
      if (pending_match) {
        print current_url
        exit
      }
      next
    }
    /"name"[[:space:]]*:/ {
      line = $0
      sub(/.*"name"[[:space:]]*:[[:space:]]*"/, "", line)
      sub(/".*/, "", line)
      if (line == target) {
        if (current_url != "") {
          print current_url
          exit
        }
        pending_match = 1
      } else {
        current_url = ""
        pending_match = 0
      }
    }
  '
}

curl_api() {
  url="$1"
  out="$2"
  if [ -n "$TOKEN" ]; then
    curl -fsSL \
      -H "Accept: application/vnd.github+json" \
      -H "Authorization: Bearer $TOKEN" \
      -H "User-Agent: mosr-installer" \
      "$url" -o "$out"
  else
    curl -fsSL \
      -H "Accept: application/vnd.github+json" \
      -H "User-Agent: mosr-installer" \
      "$url" -o "$out"
  fi
}

download_asset_curl() {
  asset_name="$1"
  dest_path="$2"
  release_json="$3"
  tag="$4"

  if [ -n "$TOKEN" ]; then
    asset_url=$(extract_asset_url_from_json "$release_json" "$asset_name")
    [ -n "$asset_url" ] || err "asset '$asset_name' not found in release $tag of $MOSR_REPO"
    curl -fsSL \
      -H "Accept: application/octet-stream" \
      -H "Authorization: Bearer $TOKEN" \
      -H "User-Agent: mosr-installer" \
      "$asset_url" -o "$dest_path"
  else
    curl -fsSL \
      -H "User-Agent: mosr-installer" \
      "https://github.com/$MOSR_REPO/releases/download/$tag/$asset_name" \
      -o "$dest_path"
  fi
}

OS=$(detect_os)
ARCH=$(detect_arch)
need_cmd tar
need_cmd mktemp

TMPDIR_WORK=$(mktemp -d)
trap 'rm -rf "$TMPDIR_WORK"' EXIT

USE_GH=0
if [ "$MOSR_NO_GH" != "1" ] && command -v gh >/dev/null 2>&1; then
  if gh auth status >/dev/null 2>&1; then
    USE_GH=1
  fi
fi

if [ "$USE_GH" = "1" ]; then
  if [ "$MOSR_VERSION" = "latest" ]; then
    TAG=$(gh release view --repo "$MOSR_REPO" --json tagName --jq .tagName) \
      || err "failed to resolve latest release via gh for $MOSR_REPO"
  else
    case "$MOSR_VERSION" in
      v*) TAG="$MOSR_VERSION" ;;
      *) TAG="v$MOSR_VERSION" ;;
    esac
  fi

  VERSION_NO_V="${TAG#v}"
  ARCHIVE="mosr_${VERSION_NO_V}_${OS}_${ARCH}.tar.gz"
  log "Downloading mosr $TAG ($OS/$ARCH) via gh..."
  gh release download "$TAG" \
    --repo "$MOSR_REPO" \
    --dir "$TMPDIR_WORK" \
    --pattern "$ARCHIVE" \
    --pattern "checksums.txt" \
    || err "failed to download release assets for $TAG via gh"
else
  need_cmd curl
  RELEASE_JSON="$TMPDIR_WORK/release.json"
  if [ "$MOSR_VERSION" = "latest" ]; then
    API_URL="https://api.github.com/repos/$MOSR_REPO/releases/latest"
  else
    case "$MOSR_VERSION" in
      v*) TAG_REQ="$MOSR_VERSION" ;;
      *) TAG_REQ="v$MOSR_VERSION" ;;
    esac
    API_URL="https://api.github.com/repos/$MOSR_REPO/releases/tags/$TAG_REQ"
  fi

  curl_api "$API_URL" "$RELEASE_JSON" \
    || err "failed to query GitHub Releases for $MOSR_REPO (if private, log in with 'gh auth login' or set GITHUB_TOKEN)"

  TAG=$(extract_tag_from_json "$RELEASE_JSON")
  [ -n "$TAG" ] || err "could not determine release tag from GitHub API response"

  VERSION_NO_V="${TAG#v}"
  ARCHIVE="mosr_${VERSION_NO_V}_${OS}_${ARCH}.tar.gz"
  log "Downloading mosr $TAG ($OS/$ARCH)..."
  download_asset_curl "$ARCHIVE" "$TMPDIR_WORK/$ARCHIVE" "$RELEASE_JSON" "$TAG"
  download_asset_curl "checksums.txt" "$TMPDIR_WORK/checksums.txt" "$RELEASE_JSON" "$TAG"
fi

EXPECTED_SUM=$(awk -v f="$ARCHIVE" '$2 == f || $2 == ("./" f) { print $1; exit }' "$TMPDIR_WORK/checksums.txt")
[ -n "$EXPECTED_SUM" ] || err "checksum for $ARCHIVE not found in checksums.txt"
ACTUAL_SUM=$(sha256_file "$TMPDIR_WORK/$ARCHIVE")
[ "$EXPECTED_SUM" = "$ACTUAL_SUM" ] || err "checksum mismatch for $ARCHIVE (expected $EXPECTED_SUM, got $ACTUAL_SUM)"

log "Verified SHA256 checksum."

EXTRACT_DIR="$TMPDIR_WORK/extract"
mkdir -p "$EXTRACT_DIR"
tar -xzf "$TMPDIR_WORK/$ARCHIVE" -C "$EXTRACT_DIR"
[ -f "$EXTRACT_DIR/mosr" ] || err "mosr binary not found inside $ARCHIVE"

mkdir -p "$MOSR_INSTALL_DIR"
cp "$EXTRACT_DIR/mosr" "$MOSR_INSTALL_DIR/mosr"
chmod 755 "$MOSR_INSTALL_DIR/mosr"

INSTALLED_VER=$("$MOSR_INSTALL_DIR/mosr" --version 2>/dev/null || printf '%s' "$TAG")
log "Installed: $INSTALLED_VER -> $MOSR_INSTALL_DIR/mosr"

case ":$PATH:" in
  *":$MOSR_INSTALL_DIR:"*) ;;
  *)
    log ""
    log "Note: $MOSR_INSTALL_DIR is not in your PATH."
    log "Add it with: export PATH=\"$MOSR_INSTALL_DIR:\$PATH\""
    ;;
esac
