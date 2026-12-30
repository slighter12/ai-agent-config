#!/bin/sh
# Renders a walkthrough page written in Markdown to HTML beside it.
# Usage: render.sh [--cite-root <directory>] <page.md>
set -eu

if ! command -v go >/dev/null 2>&1; then
  echo "render.sh: Go is required; install it, then rerun." >&2
  exit 1
fi

# The skill directory is a symlink into the repository; resolve it to find hooks-go.
script_dir=$(cd -P "$(dirname "$0")" && pwd)
repo_root=$(cd -P "$script_dir/../../.." && pwd)
if [ ! -f "$repo_root/hooks-go/go.mod" ]; then
  echo "render.sh: hooks-go was not found beside this skill at $repo_root; run it from the installed repository." >&2
  exit 1
fi

absolute() {
  case "$1" in
    /*) printf '%s\n' "$1" ;;
    *) printf '%s/%s\n' "$PWD" "$1" ;;
  esac
}

cite_root=""
if [ "${1:-}" = "--cite-root" ]; then
  [ $# -ge 2 ] || { echo "render.sh: --cite-root needs a directory" >&2; exit 2; }
  cite_root=$(absolute "$2")
  shift 2
fi
if [ $# -ne 1 ]; then
  echo "usage: render.sh [--cite-root <directory>] <page.md>" >&2
  exit 2
fi
page=$(absolute "$1")

# go -C changes directory, so every path passed on is absolute.
if [ -n "$cite_root" ]; then
  exec go -C "$repo_root/hooks-go" run ./cmd/agent-config --repo-root "$repo_root" render-walkthrough --cite-root "$cite_root" "$page"
fi
exec go -C "$repo_root/hooks-go" run ./cmd/agent-config --repo-root "$repo_root" render-walkthrough "$page"
