#!/bin/sh
set -eu

REPO="mcqwyhud/unified-service-tool"
# Run from /opt to install into /opt/ust. INSTALL_DIR overrides this default.
INSTALL_DIR=${INSTALL_DIR:-"$PWD/ust"}
VERSION=${VERSION:-}

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$OS" in linux|darwin) ;; *) echo "Unsupported OS: $OS (use install.ps1 on Windows)." >&2; exit 1 ;; esac
MACHINE=$(uname -m)
case "$MACHINE" in x86_64|amd64) ARCH=amd64 ;; aarch64|arm64) ARCH=arm64 ;; *) echo "Unsupported architecture: $MACHINE" >&2; exit 1 ;; esac
ASSET="unified-service-tool_${OS}_${ARCH}.tar.gz"
LEGACY_ASSET="unified-cloud-buyer_${OS}_${ARCH}.tar.gz"
if [ -n "$VERSION" ]; then
  API_URL="https://api.github.com/repos/$REPO/releases/tags/$VERSION"
else
  API_URL="https://api.github.com/repos/$REPO/releases/latest"
fi

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT HUP INT TERM
command -v curl >/dev/null 2>&1 || { echo "curl is required." >&2; exit 1; }
curl -fsSL -H "Accept: application/vnd.github+json" -H "User-Agent: ust-installer" "$API_URL" -o "$TMP/release.json"
ASSET_ID=$(python3 -c 'import json,sys; r=json.load(open(sys.argv[1])); a=next((x for x in r.get("assets",[]) if x["name"]==sys.argv[2]),None); print(a["id"] if a else "")' "$TMP/release.json" "$ASSET")
if [ -z "$ASSET_ID" ]; then
  ASSET_ID=$(python3 -c 'import json,sys; r=json.load(open(sys.argv[1])); a=next((x for x in r.get("assets",[]) if x["name"]==sys.argv[2]),None); print(a["id"] if a else "")' "$TMP/release.json" "$LEGACY_ASSET")
  [ -n "$ASSET_ID" ] || { echo "Release asset not found: $ASSET or $LEGACY_ASSET" >&2; exit 1; }
fi
curl -fL -H "Accept: application/octet-stream" -H "User-Agent: ust-installer" "https://api.github.com/repos/$REPO/releases/assets/$ASSET_ID" -o "$TMP/package.tar.gz"

tar -xzf "$TMP/package.tar.gz" -C "$TMP"
if [ ! -f "$TMP/ust" ] || [ ! -d "$TMP/config" ]; then echo "Downloaded package is missing ust or config/." >&2; exit 1; fi
mkdir -p "$INSTALL_DIR"
INSTALL_DIR=$(cd "$INSTALL_DIR" && pwd)
mkdir -p "$INSTALL_DIR/config"
install -m 0755 "$TMP/ust" "$INSTALL_DIR/ust"
# Preserve existing provider definitions, credentials and runtime configuration.
cp -Rn "$TMP/config/." "$INSTALL_DIR/config/"
if [ ! -f "$INSTALL_DIR/ust.yaml" ]; then
  (cd "$INSTALL_DIR" && "$INSTALL_DIR/ust" init)
fi
printf 'Installed ust to %s/ust\n' "$INSTALL_DIR"
printf 'Configuration file: %s/ust.yaml\n' "$INSTALL_DIR"
printf 'SQLite database default: %s/data/state.db\n' "$INSTALL_DIR"
printf 'Run %s/ust <command>, or pass --config with an explicit path.\n' "$INSTALL_DIR"
