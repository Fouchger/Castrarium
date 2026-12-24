#!/usr/bin/env bash
#
# Shared helpers for the API test suite (test/api/). Sourced by run_all.sh
# and by each module in test/api/modules/ — never run directly.
#
# Required environment:
#   CASTRARIUM_BASE_URL   e.g. http://192.168.30.102:5056 (no trailing slash)
#   CASTRARIUM_API_KEY    the regenerable key from Settings > General
#                          (acts as the main admin, user ID 1 — see the
#                          Authentication wiki page)
#
# Optional:
#   RUN_DESTRUCTIVE_TESTS=true   also exercises actions that touch the real
#                                Gluetun/qBittorrent containers (stop/restart)
#                                or trigger a real torrent grab. Off by
#                                default — everything else (indexers,
#                                movies, requests, blocklist, a throwaway
#                                local user) is created and cleaned up by
#                                the suite itself regardless of this flag.

set -uo pipefail

: "${CASTRARIUM_BASE_URL:?Set CASTRARIUM_BASE_URL, e.g. http://192.168.30.102:5056}"
: "${CASTRARIUM_API_KEY:?Set CASTRARIUM_API_KEY to the key from Settings > General}"
RUN_DESTRUCTIVE_TESTS="${RUN_DESTRUCTIVE_TESTS:-false}"

BASE_URL="${CASTRARIUM_BASE_URL%/}"
API_BASE="$BASE_URL/api/v1"

EVIDENCE_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/evidence"
RUN_ID="$(date -u +%Y%m%dT%H%M%SZ)"
EVIDENCE_DIR="$EVIDENCE_ROOT/api-$RUN_ID"
mkdir -p "$EVIDENCE_DIR"
RESULTS_TSV="$EVIDENCE_DIR/results.tsv"
printf 'status\tmethod\tpath\texpected\tactual\tbody_file\n' > "$RESULTS_TSV"

PASS_COUNT=0
FAIL_COUNT=0
SKIP_COUNT=0
TEST_SEQ=0

# api_call METHOD PATH [JSON_BODY] [EXPECTED_STATUS_REGEX]
# Sets globals LAST_STATUS and LAST_BODY_FILE for the caller to inspect.
# EXPECTED_STATUS_REGEX defaults to '^2[0-9][0-9]$' (any 2xx).
api_call() {
  local method="$1" path="$2" data="${3:-}" expected="${4:-^2[0-9][0-9]$}"
  TEST_SEQ=$((TEST_SEQ + 1))
  local slug
  slug="$(printf '%03d-%s-%s' "$TEST_SEQ" "$method" "$path" | tr -c 'A-Za-z0-9._-' '_')"
  local body_file="$EVIDENCE_DIR/$slug.json"
  local status

  if [[ -n "$data" ]]; then
    status="$(curl -sS -o "$body_file" -w '%{http_code}' \
      -X "$method" "$API_BASE$path" \
      -H "X-API-Key: $CASTRARIUM_API_KEY" \
      -H 'Content-Type: application/json' \
      -d "$data")"
  else
    status="$(curl -sS -o "$body_file" -w '%{http_code}' \
      -X "$method" "$API_BASE$path" \
      -H "X-API-Key: $CASTRARIUM_API_KEY")"
  fi

  LAST_STATUS="$status"
  LAST_BODY_FILE="$body_file"

  if [[ "$status" =~ $expected ]]; then
    PASS_COUNT=$((PASS_COUNT + 1))
    printf 'PASS\t%s\t%s\t%s\t%s\t%s\n' "$method" "$path" "$expected" "$status" "$slug.json" >> "$RESULTS_TSV"
  else
    FAIL_COUNT=$((FAIL_COUNT + 1))
    printf 'FAIL\t%s\t%s\t%s\t%s\t%s\n' "$method" "$path" "$expected" "$status" "$slug.json" >> "$RESULTS_TSV"
    echo "  FAIL  $method $path -> $status (expected $expected), body saved to $body_file" >&2
  fi
}

skip_test() {
  SKIP_COUNT=$((SKIP_COUNT + 1))
  printf 'SKIP\t-\t%s\t-\t-\t-\n' "$1" >> "$RESULTS_TSV"
  echo "  SKIP  $1" >&2
}

section() {
  echo "== $1 ==" >&2
}

# cleanup_movie_by_tmdb_id TMDB_ID
# Approving a movie-type request auto-adds it to the Movies library in the
# background (internal/httpapi/movies_handlers.go:addApprovedMovieToLibrary)
# whenever a default quality profile and a root folder both already exist —
# a real app behavior, not a test bug, but it means the Requests/Blocklist
# tests can leave a Movies library row behind depending on timing/ordering.
# Call this after any test that approves a movie request, so the suite
# never leaves one behind regardless of whether that side effect fired.
cleanup_movie_by_tmdb_id() {
  local tmdb_id="$1"
  sleep 2 # addApprovedMovieToLibrary runs in its own goroutine, not inline
  local list_file="$EVIDENCE_DIR/cleanup-movies-list-$tmdb_id.json"
  curl -sS -o "$list_file" "$API_BASE/movies" -H "X-API-Key: $CASTRARIUM_API_KEY"
  local movie_id
  movie_id="$(grep -o "\"id\":[0-9]*,\"tmdbId\":$tmdb_id" "$list_file" | head -1 | grep -o '^"id":[0-9]*' | grep -o '[0-9]*')"
  if [[ -n "$movie_id" ]]; then
    api_call DELETE "/movies/$movie_id" '^20[04]$'
  fi
}
