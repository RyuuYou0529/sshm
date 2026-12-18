#!/bin/sh
set -eu

# Quick installer for sshm from GitHub Releases.
# Usage:
#   REPO="your-github-user/sshm" sh install.sh
#   REPO="your-github-user/sshm" VERSION="2026.12.18" sh install.sh

REPO="${REPO:-}"
VERSION="${VERSION:-latest}"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
BINARY="sshm"

if [ -z "${REPO}" ]; then
  echo "error: set REPO=\"<owner>/<repo>\" before running install.sh" >&2
  exit 1
fi

case "$(uname -s)" in
  Darwin) OS="darwin" ;;
  Linux)  OS="linux" ;;
  *)
    echo "error: unsupported OS $(uname -s)" >&2
    exit 1
    ;;
esac

case "$(uname -m)" in
  x86_64|amd64)  ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *)
    echo "error: unsupported architecture $(uname -m)" >&2
    exit 1
    ;;
esac

ASSET="${BINARY}_${OS}_${ARCH}.tar.gz"
if [ "${VERSION}" = "latest" ]; then
  BASE_URL="https://github.com/${REPO}/releases/latest/download"
else
  BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
fi

TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/sshm-install.XXXXXX")"
trap 'rm -rf "${TMP_DIR}"' EXIT HUP INT TERM

echo "Downloading ${BASE_URL}/${ASSET}..."
curl -fsSL "${BASE_URL}/${ASSET}" -o "${TMP_DIR}/${ASSET}"

if curl -fsSL "${BASE_URL}/checksums.txt" -o "${TMP_DIR}/checksums.txt" 2>/dev/null; then
  expected="$(awk -v f="${ASSET}" '$2 == f { print $1 }' "${TMP_DIR}/checksums.txt")"
  if [ -n "${expected}" ]; then
    if command -v sha256sum >/dev/null 2>&1; then
      actual="$(sha256sum "${TMP_DIR}/${ASSET}" | awk '{ print $1 }')"
    elif command -v shasum >/dev/null 2>&1; then
      actual="$(shasum -a 256 "${TMP_DIR}/${ASSET}" | awk '{ print $1 }')"
    else
      actual=""
    fi
    if [ -n "${actual}" ] && [ "${actual}" != "${expected}" ]; then
      echo "error: checksum mismatch for ${ASSET}" >&2
      exit 1
    fi
  fi
fi

tar -xzf "${TMP_DIR}/${ASSET}" -C "${TMP_DIR}"
mkdir -p "${INSTALL_DIR}"
install -m 755 "${TMP_DIR}/${BINARY}" "${INSTALL_DIR}/${BINARY}"

echo "Installed ${BINARY} to ${INSTALL_DIR}/${BINARY}"
case ":${PATH}:" in
  *":${INSTALL_DIR}:"*) ;;
  *) echo "Note: add ${INSTALL_DIR} to your PATH." ;;
esac
