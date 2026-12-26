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

  local movie_before
  movie_before="$(movie_library_id "$REQBL_TEST_MOVIE_TMDB_ID")"

  api_call POST "/request" "{\"mediaType\":\"movie\",\"mediaId\":$REQBL_TEST_MOVIE_TMDB_ID}" '^(201|409)$'
  local request_id=""
  if [[ "$LAST_STATUS" == "201" ]]; then
    request_id="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | head -1 | grep -o '[0-9]*')"
  fi

  if [[ -n "$request_id" ]]; then
    api_call POST "/request/$request_id/approve"
    api_call POST "/request/$request_id/decline"
    api_call DELETE "/request/$request_id" '' '^20[04]$'
    cleanup_movie_by_tmdb_id "$REQBL_TEST_MOVIE_TMDB_ID" "$movie_before"
  else
    skip_test "Requests: the title already has a request (left alone)"
  fi

  section "Blocklist"
  api_call GET "/blocklist"
  api_call GET "/blocklist/$REQBL_TEST_MOVIE_TMDB_ID?mediaType=movie" '' '^(200|404)$'
  if [[ "$LAST_STATUS" == "404" ]]; then
    api_call POST "/blocklist" "{\"tmdbId\":$REQBL_TEST_MOVIE_TMDB_ID,\"mediaType\":\"movie\",\"title\":\"Sintel\",\"user\":1}" '^201$'
    api_call GET "/blocklist/$REQBL_TEST_MOVIE_TMDB_ID?mediaType=movie"
    api_call DELETE "/blocklist/$REQBL_TEST_MOVIE_TMDB_ID?mediaType=movie" '' '^20[04]$'
  else
    skip_test "Blocklist: the test title is already blocklisted (left alone)"
  fi

  # Removing a collection also removes entries that were there before the run.
  if [[ "$RUN_DESTRUCTIVE_TESTS" == "true" ]]; then
    api_call POST "/blocklist/collection/$REQBL_TEST_COLLECTION_TMDB_ID" '' '^20[01]$'
    api_call DELETE "/blocklist/collection/$REQBL_TEST_COLLECTION_TMDB_ID" '' '^20[04]$'
  else
    skip_test "Blocklist: collection add/remove (set RUN_DESTRUCTIVE_TESTS=true)"
  fi
}
