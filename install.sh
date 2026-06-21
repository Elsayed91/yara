#!/bin/sh
# yara installer — downloads the latest release binary for your OS/arch.
#
#   curl -fsSL https://raw.githubusercontent.com/Elsayed91/yara/main/install.sh | sh
#
# Environment overrides:
#   YARA_VERSION       install a specific tag (e.g. v0.2.0) instead of latest
#   YARA_INSTALL_DIR   install location (default: /usr/local/bin)
set -eu

REPO="Elsayed91/yara"
BIN="yara"
INSTALL_DIR="${YARA_INSTALL_DIR:-/usr/local/bin}"

err() { echo "install: $*" >&2; exit 1; }

# --- detect platform -------------------------------------------------------
os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  linux)  os=linux ;;
  darwin) os=darwin ;;
  *) err "unsupported OS '$os' (linux and darwin only — Windows is not supported)" ;;
esac

arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) err "unsupported architecture '$arch'" ;;
esac

command -v curl >/dev/null 2>&1 || err "curl is required"
command -v tar  >/dev/null 2>&1 || err "tar is required"

# --- resolve version -------------------------------------------------------
version="${YARA_VERSION:-}"
if [ -z "$version" ]; then
  version=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" \
    | grep '"tag_name"' | head -1 | cut -d'"' -f4)
fi
[ -n "$version" ] || err "could not determine the latest version"

ver_no_v=${version#v}
archive="yara_${ver_no_v}_${os}_${arch}.tar.gz"
base="https://github.com/$REPO/releases/download/${version}"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Downloading $archive ($version)..."
curl -fsSL "$base/$archive" -o "$tmp/$archive" \
  || err "download failed — is there a release asset for ${os}/${arch} in $version?"

# --- verify checksum (best effort) -----------------------------------------
if curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt" 2>/dev/null; then
  expected=$(grep " ${archive}\$" "$tmp/checksums.txt" | awk '{print $1}')
  if [ -n "$expected" ]; then
    if command -v sha256sum >/dev/null 2>&1; then
      actual=$(sha256sum "$tmp/$archive" | awk '{print $1}')
    elif command -v shasum >/dev/null 2>&1; then
      actual=$(shasum -a 256 "$tmp/$archive" | awk '{print $1}')
    fi
    if [ -n "${actual:-}" ] && [ "$expected" != "$actual" ]; then
      err "checksum mismatch for $archive — aborting"
    fi
  fi
fi

tar -xzf "$tmp/$archive" -C "$tmp"
[ -f "$tmp/$BIN" ] || err "archive did not contain a '$BIN' binary"
chmod +x "$tmp/$BIN"

# --- install ---------------------------------------------------------------
if [ -w "$INSTALL_DIR" ]; then
  mv "$tmp/$BIN" "$INSTALL_DIR/$BIN"
else
  echo "Installing to $INSTALL_DIR (requires sudo)..."
  sudo mv "$tmp/$BIN" "$INSTALL_DIR/$BIN"
fi

echo "Installed $BIN $("$INSTALL_DIR/$BIN" --version 2>/dev/null) to $INSTALL_DIR/$BIN"
