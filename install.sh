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
ASSET_INFO=$(python3 - "$TMP/release.json" "$OS" "$PACKAGE_ARCH" <<'PY'
import json, re, sys
data=json.load(open(sys.argv[1], encoding="utf-8"))
name="ust-%s-%s-%s.tar.gz" % (data.get("tag_name", ""), sys.argv[2], sys.argv[3])
asset=next((x for x in data.get("assets", []) if x.get("name")==name), None)
if not asset:
    raise SystemExit("Release %s is missing asset %s" % (data.get("tag_name","unknown"), name))
digest=asset.get("digest") or ""
match=re.fullmatch(r"sha256:([0-9a-fA-F]{64})", digest)
if not match:
    raise SystemExit("Release asset %s has no valid SHA-256 digest; refusing to install an unverifiable package." % name)
print(asset["id"])
print(match.group(1).lower())
PY
)
ASSET_ID=$(printf '%s\n' "$ASSET_INFO" | sed -n '1p')
EXPECTED_SHA256=$(printf '%s\n' "$ASSET_INFO" | sed -n '2p')
curl --retry 3 --retry-delay 2 -fL -H "Accept: application/octet-stream" -H "X-GitHub-Api-Version: 2022-11-28" "https://api.github.com/repos/$REPO/releases/assets/$ASSET_ID" -o "$TMP/package.tar.gz"
python3 - "$TMP/package.tar.gz" "$EXPECTED_SHA256" <<'PY'
import hashlib, sys
path, expected = sys.argv[1], sys.argv[2]
digest = hashlib.sha256()
with open(path, "rb") as package:
    for chunk in iter(lambda: package.read(1024 * 1024), b""):
        digest.update(chunk)
actual = digest.hexdigest()
if actual != expected:
    raise SystemExit("UST package SHA-256 mismatch: expected %s, got %s" % (expected, actual))
print("Verified UST package SHA-256: %s" % actual)
PY
tar -xzf "$TMP/package.tar.gz" -C "$TMP"
if [ ! -f "$TMP/ust" ] || [ ! -d "$TMP/config" ]; then echo "Downloaded package is missing ust or config/." >&2; exit 1; fi
mkdir -p "$INSTALL_DIR"
INSTALL_DIR=$(cd "$INSTALL_DIR" && pwd)
mkdir -p "$INSTALL_DIR/config"
install -m 0755 "$TMP/ust" "$INSTALL_DIR/ust"
cp -Rn "$TMP/config/." "$INSTALL_DIR/config/"
# Synchronize provider directories shipped by this release. Provider directories
# absent from the package are user-defined and remain untouched. Runtime credentials
# and other files under config/ are not replaced.
if [ -d "$TMP/config/providers" ]; then
  mkdir -p "$INSTALL_DIR/config/providers"
  for source_provider in "$TMP/config/providers"/*; do
    [ -d "$source_provider" ] || continue
    provider_name=$(basename "$source_provider")
    target_provider="$INSTALL_DIR/config/providers/$provider_name"
    stage_provider="$INSTALL_DIR/config/providers/.$provider_name.update.$"
    backup_provider="$INSTALL_DIR/config/providers/.$provider_name.backup.$"
    rm -rf "$stage_provider" "$backup_provider"
    mkdir -p "$stage_provider"
    cp -a "$source_provider/." "$stage_provider/"
    had_provider=0
    if [ -d "$target_provider" ]; then
      mv "$target_provider" "$backup_provider"
      had_provider=1
    fi
    if mv "$stage_provider" "$target_provider"; then
      rm -rf "$backup_provider"
    else
      [ ! -d "$target_provider" ] || rm -rf "$target_provider"
      if [ "$had_provider" -eq 1 ] && [ -d "$backup_provider" ]; then
        mv "$backup_provider" "$target_provider"
      fi
      exit 1
    fi
  done
fi
if [ ! -f "$INSTALL_DIR/ust.yaml" ]; then (cd "$INSTALL_DIR" && "$INSTALL_DIR/ust" init); fi
if ! "$INSTALL_DIR/ust" --config "$INSTALL_DIR/ust.yaml" config update; then
  echo "Warning: official provider configuration could not be synchronized; the bundled configuration remains available." >&2
fi
printf 'Installed ust to %s\n' "$INSTALL_DIR"
printf 'Configuration file: %s/ust.yaml\n' "$INSTALL_DIR"
printf 'SQLite database default: %s/data/state.db\n' "$INSTALL_DIR"
printf 'Run %s/ust <command>, or pass --config with an explicit path.\n' "$INSTALL_DIR"
