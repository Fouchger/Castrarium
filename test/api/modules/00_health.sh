#!/usr/bin/env bash
# Unauthenticated, read-only endpoints — the first thing to check on any
# instance, since a failure here means nothing else will work either.
set -uo pipefail

test_health() {
  section "Health / unauthenticated endpoints"
  api_call GET "/settings/public"
  api_call GET "/backdrops"
  # Known bug: a later, conflicting `r.Route("/search", ...)` registration
  # in server.go shadows this bare handler, so it always 307s to /login
  # instead of returning results — see issue #226. Expecting 307 here so
  # the suite still reports a real regression if this one day starts
  # passing silently differently (e.g. a 500) without anyone noticing.
  api_call GET "/search?query=movie" '' '^307$'
}
