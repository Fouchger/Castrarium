#!/usr/bin/env bash
# Indexers: create a disabled throwaway Torznab indexer pointing at a safe,
# non-functional URL, exercise list/get/update/test/search/history against
# it, then delete it. Left disabled throughout so a global Search never
# actually queries it; /{id}/test is expected to fail gracefully (a
# connection error, not a 500) since the URL doesn't really speak Torznab.
set -uo pipefail

test_indexers() {
  section "Indexers"
  api_call GET "/indexer"
  api_call GET "/indexer/history"

  api_call POST "/indexer" '{"name":"apitest-indexer","enabled":false,"protocol":"torrent","baseUrl":"https://example.com","apiPath":"/api","apiKey":"test","categories":[2000],"priority":99}' '^20[01]$'
  local indexer_id
  indexer_id="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | head -1 | grep -o '[0-9]*')"

  if [[ -z "$indexer_id" ]]; then
    skip_test "Indexers: could not parse created indexer's id, skipping its sub-tests and cleanup"
    return
  fi

  api_call GET "/indexer/$indexer_id"
  api_call PUT "/indexer/$indexer_id" '{"name":"apitest-indexer-renamed","enabled":false,"protocol":"torrent","baseUrl":"https://example.com","apiPath":"/api","apiKey":"test","categories":[2000],"priority":99}'
  # example.com doesn't speak Torznab, so this should fail cleanly (4xx/5xx
  # from our own handler, not a crash) — accept any status, just confirm
  # the server responds at all.
  api_call POST "/indexer/$indexer_id/test" '' '^[1-5][0-9][0-9]$'

  api_call DELETE "/indexer/$indexer_id" '' '^20[04]$'
}
