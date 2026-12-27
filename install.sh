#!/bin/sh
set -eu
REPO="mcqwyhud/unified-service-tool"
INSTALL_DIR=${INSTALL_DIR:-"$PWD/ust"}
VERSION=${VERSION:-}
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$OS" in linux|darwin) ;; *) echo "Unsupported OS: $OS (use install.ps1 on Windows)." >&2; exit 1 ;; esac
MACHINE=$(uname -m)
case "$MACHINE" in x86_64|amd64) ARCH=amd64 ;; aarch64|arm64) ARCH=arm64 ;; *) echo "Unsupported architecture: $MACHINE" >&2; exit 1 ;; esac
PACKAGE_ARCH=$ARCH
[ "$ARCH" = "amd64" ] && PACKAGE_ARCH=x64
command -v curl >/dev/null 2>&1 || { echo "curl is required for GitHub API downloads." >&2; exit 1; }
command -v python3 >/dev/null 2>&1 || { echo "python3 is required to read GitHub API responses." >&2; exit 1; }
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT HUP INT TERM
API="https://api.github.com/repos/$REPO/releases"
if [ -n "$VERSION" ]; then
  TAG=${VERSION#v}
  curl --retry 3 --retry-delay 2 -fsSL "$API/tags/v$TAG" -o "$TMP/release.json" || curl --retry 3 --retry-delay 2 -fsSL "$API/tags/$TAG" -o "$TMP/release.json"
else
  curl --retry 3 --retry-delay 2 -fsSL "$API/latest" -o "$TMP/release.json"
fi
ASSET_ID=$(python3 - "$TMP/release.json" "$OS" "$PACKAGE_ARCH" <<'PY'
import json, sys
data=json.load(open(sys.argv[1], encoding="utf-8"))
name="ust-%s-%s-%s.tar.gz" % (data.get("tag_name", ""), sys.argv[2], sys.argv[3])
asset=next((x for x in data.get("assets", []) if x.get("name")==name), None)
if not asset: raise SystemExit("Release %s is missing asset %s" % (data.get("tag_name","unknown"), name))
print(asset["id"])
PY
)
curl --retry 3 --retry-delay 2 -fL -H "Accept: application/octet-stream" -H "X-GitHub-Api-Version: 2022-11-28" "https://api.github.com/repos/$REPO/releases/assets/$ASSET_ID" -o "$TMP/package.tar.gz"
tar -xzf "$TMP/package.tar.gz" -C "$TMP"
if [ ! -f "$TMP/ust" ] || [ ! -d "$TMP/config" ]; then echo "Downloaded package is missing ust or config/." >&2; exit 1; fi
mkdir -p "$INSTALL_DIR"
INSTALL_DIR=$(cd "$INSTALL_DIR" && pwd)
mkdir -p "$INSTALL_DIR/config"
install -m 0755 "$TMP/ust" "$INSTALL_DIR/ust"
cp -Rn "$TMP/config/." "$INSTALL_DIR/config/"
if [ ! -f "$INSTALL_DIR/ust.yaml" ]; then (cd "$INSTALL_DIR" && "$INSTALL_DIR/ust" init); fi
printf 'Installed ust to %s/ust\n' "$INSTALL_DIR"
printf 'Configuration file: %s/ust.yaml\n' "$INSTALL_DIR"
printf 'SQLite database default: %s/data/state.db\n' "$INSTALL_DIR"
printf 'Run %s/ust <command>, or pass --config with an explicit path.\n' "$INSTALL_DIR"
