#!/usr/bin/env bash
# Unauthenticated, read-only endpoints — the first thing to check on any
# instance, since a failure here means nothing else will work either.
set -uo pipefail

test_health() {
  section "Health / unauthenticated endpoints"
  api_call GET "/settings/public"
  api_call GET "/backdrops"
  api_call GET "/search?query=movie"
}
