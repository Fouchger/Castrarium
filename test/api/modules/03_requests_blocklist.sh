#!/usr/bin/env bash
# Requests & Blocklist: create a request for a safe test title, approve/
# decline it, then delete it; blocklist the same title (and its
# collection), then remove both. Nothing here is left behind.
#
# Note: approving a *movie* request can auto-add it to the Movies library
# in the background if a root folder already exists on this instance (see
# cleanup_movie_by_tmdb_id in lib.sh) — a real feature, not a bug, but this
# module cleans up after it regardless of whether it actually fires.
set -uo pipefail

REQBL_TEST_MOVIE_TMDB_ID=45745    # Sintel
REQBL_TEST_COLLECTION_TMDB_ID=10  # Star Wars Collection (blocklist-by-collection path)

test_requests_blocklist() {
  section "Requests"
  api_call GET "/request/count"
  api_call GET "/request"

  api_call POST "/request" "{\"mediaType\":\"movie\",\"mediaId\":$REQBL_TEST_MOVIE_TMDB_ID}" '^20[01]$'
  local request_id
  request_id="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | head -1 | grep -o '[0-9]*')"

  if [[ -n "$request_id" ]]; then
    api_call POST "/request/$request_id/approve"
    api_call POST "/request/$request_id/decline"
    api_call DELETE "/request/$request_id" '^20[04]$'
    cleanup_movie_by_tmdb_id "$REQBL_TEST_MOVIE_TMDB_ID"
  else
    skip_test "Requests: could not parse created request's id, skipping approve/decline/delete"
  fi

  section "Blocklist"
  api_call GET "/blocklist"
  api_call POST "/blocklist" "{\"tmdbId\":$REQBL_TEST_MOVIE_TMDB_ID,\"mediaType\":\"movie\",\"title\":\"Sintel\",\"user\":1}" '^20[01]$'
  api_call GET "/blocklist/$REQBL_TEST_MOVIE_TMDB_ID?mediaType=movie"
  api_call DELETE "/blocklist/$REQBL_TEST_MOVIE_TMDB_ID?mediaType=movie" '' '^20[04]$'

  api_call POST "/blocklist/collection/$REQBL_TEST_COLLECTION_TMDB_ID" '' '^20[01]$'
  api_call DELETE "/blocklist/collection/$REQBL_TEST_COLLECTION_TMDB_ID" '^20[04]$'
}
