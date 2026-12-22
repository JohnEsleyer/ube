#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
EXT_SRC="${SCRIPT_DIR}/editors/vscode-ube-native"
EXT_ID="ube-lang.ube-native-0.1.0"
EXT_DIR="${HOME}/.vscode/extensions/${EXT_ID}"

if [ ! -d "${EXT_SRC}" ]; then
  echo "error: extension source not found at ${EXT_SRC}" >&2
  exit 1
fi

mkdir -p "${HOME}/.vscode/extensions"
rm -rf "${EXT_DIR}"
cp -r "${EXT_SRC}" "${EXT_DIR}"
echo "Installed Ube Native VS Code extension to: ${EXT_DIR}"

if [ -d "${HOME}/.vscode-server/extensions" ]; then
  REMOTE_EXT_DIR="${HOME}/.vscode-server/extensions/${EXT_ID}"
  rm -rf "${REMOTE_EXT_DIR}"
  cp -r "${EXT_SRC}" "${REMOTE_EXT_DIR}"
  echo "Installed Ube Native VS Code extension to: ${REMOTE_EXT_DIR}"
fi

echo "Done! Reload VS Code to activate Ube Native syntax highlighting."
