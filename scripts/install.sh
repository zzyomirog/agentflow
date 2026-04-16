#!/usr/bin/env bash
set -euo pipefail

if ! command -v go >/dev/null 2>&1; then
  echo "Go is required but not installed." >&2
  exit 1
fi

repo_root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$repo_root"
mkdir -p ./bin

go build -o ./bin/agentflow ./cmd/agentflow

install_dir="$HOME/.local/bin"
mkdir -p "$install_dir"
cp ./bin/agentflow "$install_dir/agentflow"

echo "Installed to $install_dir/agentflow"
case ":$PATH:" in
  *":$install_dir:"*) ;;
  *) echo "Warning: $install_dir is not in PATH" ;;
esac
