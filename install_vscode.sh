#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
EXT_SRC="${SCRIPT_DIR}/editors/vscode-ube-native"
EXT_VERSION="$(grep -o '"version": *"[^"]*"' "${EXT_SRC}/package.json" | head -n1 | cut -d'"' -f4)"
EXT_ID="ube-lang.ube-native-${EXT_VERSION}"
EXT_DIR="${HOME}/.vscode/extensions/${EXT_ID}"

if [ ! -d "${EXT_SRC}" ]; then
  echo "error: extension source not found at ${EXT_SRC}" >&2
  exit 1
fi

mkdir -p "${HOME}/.vscode/extensions"
rm -rf "${HOME}/.vscode/extensions"/ube-lang.ube-native-*
cp -r "${EXT_SRC}" "${EXT_DIR}"
echo "Installed Ube VS Code extension (${EXT_VERSION}) to: ${EXT_DIR}"

if [ -d "${HOME}/.vscode-server/extensions" ]; then
  REMOTE_EXT_DIR="${HOME}/.vscode-server/extensions/${EXT_ID}"
  rm -rf "${HOME}/.vscode-server/extensions"/ube-lang.ube-native-*
  cp -r "${EXT_SRC}" "${REMOTE_EXT_DIR}"
  echo "Installed Ube VS Code extension (${EXT_VERSION}) to: ${REMOTE_EXT_DIR}"
fi

echo "Done! Reload VS Code to activate Ube 0.0.1-alpha syntax highlighting and snippets."
