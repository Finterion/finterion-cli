#!/bin/sh
# Finterion CLI installer for macOS and Linux.
# Download this script from https://github.com/Finterion/finterion-cli/releases.
#
# Honoured environment variables:
#   FINTERION_VERSION   pin a version (default: latest)
#   FINTERION_PREFIX    install prefix (default: $HOME/.finterion)
#   FINTERION_DOWNLOADS optional mirror serving /cli/<version>/<asset>
set -eu

VERSION="${FINTERION_VERSION:-latest}"
PREFIX="${FINTERION_PREFIX:-$HOME/.finterion}"
RELEASES="https://github.com/Finterion/finterion-cli/releases"
if [ -n "${FINTERION_DOWNLOADS:-}" ]; then
  base="${FINTERION_DOWNLOADS}/cli/${VERSION}"
elif [ "$VERSION" = latest ]; then
  base="$RELEASES/latest/download"
else
  base="$RELEASES/download/$VERSION"
fi
BIN_DIR="$PREFIX/bin"

# ---- detect OS / arch ----
uname_s=$(uname -s)
case "$uname_s" in
  Darwin) os=darwin ;;
  Linux)  os=linux  ;;
  *) echo "Unsupported OS: $uname_s" >&2; exit 1 ;;
esac

uname_m=$(uname -m)
case "$uname_m" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "Unsupported arch: $uname_m" >&2; exit 1 ;;
esac

# ---- download ----
asset="finterion_${os}_${arch}.tar.gz"
url="$base/$asset"
sums_url="$base/checksums.txt"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Downloading ${url}"
curl --fail --location --silent --show-error --retry 4 -o "$tmp/$asset" "$url"
curl --fail --location --silent --show-error --retry 4 -o "$tmp/checksums.txt" "$sums_url"

# ---- verify SHA-256 ----
expected=$(grep " $asset\$" "$tmp/checksums.txt" | awk '{print $1}')
if [ -z "$expected" ]; then
  echo "Could not find $asset in checksums.txt" >&2
  exit 1
fi

if command -v shasum >/dev/null 2>&1; then
  actual=$(shasum -a 256 "$tmp/$asset" | awk '{print $1}')
elif command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$tmp/$asset" | awk '{print $1}')
else
  echo "Need shasum or sha256sum to verify the download" >&2
  exit 1
fi

if [ "$expected" != "$actual" ]; then
  echo "Checksum mismatch! expected=$expected actual=$actual" >&2
  exit 1
fi

# ---- install ----
mkdir -p "$BIN_DIR"
tar -xzf "$tmp/$asset" -C "$tmp"
mv "$tmp/finterion" "$BIN_DIR/finterion"
chmod 0755 "$BIN_DIR/finterion"

echo
echo "✓ Installed finterion to $BIN_DIR/finterion"
case ":$PATH:" in
  *":$BIN_DIR:"*) ;;
  *)
    echo
    echo "Add this to your shell rc file to put finterion on your PATH:"
    echo "    export PATH=\"$BIN_DIR:\$PATH\""
    ;;
esac
echo
echo "Run 'finterion login' to get started."
