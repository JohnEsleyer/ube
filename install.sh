#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTALL_DIR="${INSTALL_DIR:-/usr/local/bin}"
BIN_NAME="ube"
BUILD_OUT="${SCRIPT_DIR}/${BIN_NAME}"

echo "Building ${BIN_NAME}..."
(cd "${SCRIPT_DIR}" && go build -o "${BUILD_OUT}" ./editors/ube)

echo "Installing to ${INSTALL_DIR}/${BIN_NAME}..."
if [ -w "${INSTALL_DIR}" ]; then
  install -m 755 "${BUILD_OUT}" "${INSTALL_DIR}/${BIN_NAME}"
elif command -v sudo >/dev/null 2>&1; then
  sudo install -m 755 "${BUILD_OUT}" "${INSTALL_DIR}/${BIN_NAME}"
else
  echo "error: ${INSTALL_DIR} is not writable and sudo is not available." >&2
  echo "Try: INSTALL_DIR=\"\${HOME}/.local/bin\" ./install.sh" >&2
  exit 1
fi

TARGET_BIN="${INSTALL_DIR}/${BIN_NAME}"
RESOLVED_BIN="$(command -v "${BIN_NAME}" 2>/dev/null || true)"
echo "Installed: ${TARGET_BIN}"
if [ -n "${RESOLVED_BIN}" ] && [ "${RESOLVED_BIN}" != "${TARGET_BIN}" ]; then
  echo "warning: '${BIN_NAME}' in PATH resolves to '${RESOLVED_BIN}', which shadows '${TARGET_BIN}'" >&2
fi
"${TARGET_BIN}" version
