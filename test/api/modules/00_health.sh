#!/usr/bin/env bash
# Unauthenticated, read-only endpoints — the first thing to check on any
# instance, since a failure here means nothing else will work either.
set -uo pipefail

test_health() {
  section "Health / unauthenticated endpoints"
  api_call GET "/settings/public"
  api_call GET "/backdrops"
  api_call GET "/search?query=movie"

  section "Health: protected routes refuse anonymous callers"
  local path
  for path in /auth/me /user /request /media /movies /series /history /queue /indexer /settings/main /settings/about; do
    api_anon GET "$path" '^40[13]$'
  done
}
