#!/usr/bin/env bash
# What an anonymous caller is refused. Read-only.
set -uo pipefail

test_access() {
  section "Anonymous access"
  local path
  for path in "/settings/filesystem/browse" "/settings/filesystem/browse?root=host" "/settings/main" \
    "/user" "/user/1" "/movie/10378" "/tv/1399" "/person/287" "/search?query=a" "/discover/movies"; do
    api_anon GET "$path" '^403$'
  done
  api_anon POST "/settings/filesystem/mkdir" '^403$'
  api_anon POST "/settings/users" '^403$'
  api_anon GET "/settings/public" '^200$'
  api_anon GET "/backdrops" '^200$'
  # Reading must not change anything, so reset is POST only.
  api_call GET "/settings/discover/reset" "" '^(404|405)$'
}
