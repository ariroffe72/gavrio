#!/bin/sh
# gavrio installer for macOS, Linux and Git Bash on Windows.
#
#   curl -fsSL https://raw.githubusercontent.com/ariroffe72/gavrio/main/install.sh | sh
#
# Environment:
#   GAVRIO_VERSION      release tag to install (default: latest), e.g. v0.1.0
#   GAVRIO_INSTALL_DIR  where to put the binary (default: $HOME/.local/bin)
#   GAVRIO_DOWNLOAD_BASE  download from this URL instead of GitHub Releases (mirrors, testing)
#
# Downloads the release archive for this OS/arch, verifies it against the
# release's checksums.txt, and installs the gavrio binary. It does not edit
# PATH or run `gavrio init`.
set -eu

REPO="ariroffe72/gavrio"
INSTALL_DIR="${GAVRIO_INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${GAVRIO_VERSION:-latest}"

say() { printf 'gavrio: %s\n' "$*"; }
die() { printf 'gavrio: error: %s\n' "$*" >&2; exit 1; }
need() { command -v "$1" >/dev/null 2>&1 || die "'$1' is required"; }

need uname
need mkdir
if command -v curl >/dev/null 2>&1; then
  fetch() { curl -fsSL "$1" -o "$2"; }
elif command -v wget >/dev/null 2>&1; then
  fetch() { wget -qO "$2" "$1"; }
else
  die "curl or wget is required"
fi

case "$(uname -s)" in
  Darwin*) OS=darwin ;;
  Linux*) OS=linux ;;
  MINGW*|MSYS*|CYGWIN*) OS=windows ;;
  *) die "unsupported OS: $(uname -s)" ;;
esac
case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  arm64|aarch64) ARCH=arm64 ;;
  *) die "unsupported architecture: $(uname -m)" ;;
esac

if [ "$OS" = windows ]; then
  EXT=zip; BIN=gavrio.exe; need unzip
else
  EXT=tar.gz; BIN=gavrio; need tar
fi
ASSET="gavrio_${OS}_${ARCH}.${EXT}"

if [ -n "${GAVRIO_DOWNLOAD_BASE:-}" ]; then
  BASE="${GAVRIO_DOWNLOAD_BASE%/}"
elif [ "$VERSION" = latest ]; then
  BASE="https://github.com/${REPO}/releases/latest/download"
else
  BASE="https://github.com/${REPO}/releases/download/${VERSION}"
fi

TMP="$(mktemp -d 2>/dev/null || mktemp -d -t gavrio)"
trap 'rm -rf "$TMP"' EXIT INT TERM

say "downloading ${ASSET} (${VERSION})"
fetch "${BASE}/${ASSET}" "${TMP}/${ASSET}" || die "download failed: ${BASE}/${ASSET}"
fetch "${BASE}/checksums.txt" "${TMP}/checksums.txt" || die "could not download checksums.txt"

# Lines are "<sha256>  <file>" (GoReleaser) or "<sha256> *<file>" (binary mode).
EXPECTED="$(tr -d '\r' < "${TMP}/checksums.txt" | awk -v f="$ASSET" '{n=$2; sub(/^\*/, "", n)} n == f {print $1; exit}')"
[ -n "$EXPECTED" ] || die "${ASSET} is not listed in checksums.txt"
if command -v sha256sum >/dev/null 2>&1; then
  ACTUAL="$(sha256sum "${TMP}/${ASSET}" | awk '{print $1}')"
elif command -v shasum >/dev/null 2>&1; then
  ACTUAL="$(shasum -a 256 "${TMP}/${ASSET}" | awk '{print $1}')"
else
  die "sha256sum or shasum is required to verify the download"
fi
[ "$EXPECTED" = "$ACTUAL" ] || die "checksum mismatch for ${ASSET}"
say "checksum ok"

mkdir -p "${TMP}/x"
if [ "$EXT" = zip ]; then
  unzip -q "${TMP}/${ASSET}" "$BIN" -d "${TMP}/x"
else
  tar -xzf "${TMP}/${ASSET}" -C "${TMP}/x" "$BIN"
fi

mkdir -p "$INSTALL_DIR"
mv -f "${TMP}/x/${BIN}" "${INSTALL_DIR}/${BIN}"
chmod +x "${INSTALL_DIR}/${BIN}"
# Downloads by curl are not quarantined, but clear the flag in case.
if [ "$OS" = darwin ] && command -v xattr >/dev/null 2>&1; then
  xattr -d com.apple.quarantine "${INSTALL_DIR}/${BIN}" 2>/dev/null || true
fi

say "installed $("${INSTALL_DIR}/${BIN}" --version 2>/dev/null || echo gavrio) to ${INSTALL_DIR}/${BIN}"
case ":$PATH:" in
  *":${INSTALL_DIR}:"*) ;;
  *) say "${INSTALL_DIR} is not on your PATH; add it, e.g.:"
     printf '  export PATH="%s:$PATH"\n' "$INSTALL_DIR" ;;
esac
say "next: run 'gavrio init'"
