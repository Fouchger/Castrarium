#!/usr/bin/env bash
# Go vet, unit tests (with the race detector) and coverage, in a throwaway
# container -- no local Go toolchain needed. See test/README.md.
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# Git Bash on Windows needs a Windows-style path for the bind mount.
command -v cygpath >/dev/null && REPO="$(cygpath -m "$REPO")"

MSYS_NO_PATHCONV=1 docker run --rm \
  -v "$REPO:/src:ro" \
  -v castrarium-gomod-cache:/go/pkg/mod \
  -w /src \
  golang:1.23-alpine sh -c '
    apk add -q gcc musl-dev &&
    go vet ./... &&
    CGO_ENABLED=1 go test -race -cover ./...'
