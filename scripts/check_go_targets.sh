#!/usr/bin/env bash
set -euo pipefail

# Builds every Go module for every supported GOOS: linux, darwin, and windows,
# the platforms named in the build tags under hooks-go/internal/securepath.
#
# Building ./... rather than the library packages alone is deliberate: it
# includes the cmd/... main packages, so the link step runs and resolves the
# //go:linkname syscall.openat bridge hooks-go uses on darwin. A failure there
# is invisible to `go test` on the host platform.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

if ! command -v go >/dev/null 2>&1; then
  echo "Go is required to check build targets." >&2
  exit 1
fi

TARGETS=(
  linux/amd64
  linux/arm64
  darwin/amd64
  darwin/arm64
  windows/amd64
)

MODULES=(
  hooks-go
  factlint
  factlint/frontend-go
)

failed=()
for module in "${MODULES[@]}"; do
  for target in "${TARGETS[@]}"; do
    goos="${target%/*}"
    goarch="${target#*/}"
    printf '%-22s %-16s ' "$module" "$target"
    if output="$(GOOS="$goos" GOARCH="$goarch" go -C "$ROOT_DIR/$module" build ./... 2>&1)"; then
      echo "ok"
    else
      echo "FAIL"
      failed+=("$module:$target")
      printf '%s\n' "$output" | sed 's/^/    /'
    fi
  done
done

if [ ${#failed[@]} -gt 0 ]; then
  echo "" >&2
  echo "Failed targets: ${failed[*]}" >&2
  exit 1
fi

echo ""
echo "All ${#MODULES[@]} modules built for ${#TARGETS[@]} targets."
