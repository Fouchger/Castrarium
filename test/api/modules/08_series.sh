#!/usr/bin/env bash
# Series module, phases 1-2 (see issues #250, #251): registers a
# throwaway Root Folder at /data if none exists yet (same precondition as
# Movies), adds a safe test series, exercises monitor/quality profile and
# the episode-level Wanted/Calendar/Library Import endpoints #251 added,
# then removes everything it created. No Queue/History yet -- those need
# automation (#252), not just library/episode data.
set -uo pipefail

SERIES_TEST_TMDB_ID=33050 # Pioneer One (Creative Commons-licensed)
SERIES_TEST_ROOT_FOLDER_PATH="/data"

test_series() {
  section "Series: Quality Profiles & Root Folders"
  api_call GET "/qualityprofile"
  local quality_profiles_file="$LAST_BODY_FILE"

  api_call GET "/rootfolder"
  local root_folder_id created_root_folder=false
  root_folder_id="$(grep -o "\"id\":[0-9]*,\"path\":\"$SERIES_TEST_ROOT_FOLDER_PATH\"" "$LAST_BODY_FILE" | head -1 | grep -o '^"id":[0-9]*' | grep -o '[0-9]*')"

  if [[ -z "$root_folder_id" ]]; then
    api_call POST "/rootfolder" "{\"path\":\"$SERIES_TEST_ROOT_FOLDER_PATH\"}" '^(201|409)$'
    if [[ "$LAST_STATUS" == "201" ]]; then
      root_folder_id="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | head -1 | grep -o '[0-9]*')"
      created_root_folder=true
    else
      api_call GET "/rootfolder"
      root_folder_id="$(grep -o "\"id\":[0-9]*,\"path\":\"$SERIES_TEST_ROOT_FOLDER_PATH\"" "$LAST_BODY_FILE" | head -1 | grep -o '^"id":[0-9]*' | grep -o '[0-9]*')"
    fi
  fi

  if [[ -z "$root_folder_id" ]]; then
    skip_test "Series: could not resolve a usable root folder, skipping the whole Series module"
    return
  fi

  section "Series: library"
  api_call GET "/series"
  api_call POST "/series" "{\"tmdbId\":$SERIES_TEST_TMDB_ID,\"rootFolder\":\"$SERIES_TEST_ROOT_FOLDER_PATH\"}" '^(20[01]|409)$'
  local series_id
  if [[ "$LAST_STATUS" == "409" ]]; then
    api_call GET "/series"
    series_id="$(grep -o "\"id\":[0-9]*,\"tmdbId\":$SERIES_TEST_TMDB_ID" "$LAST_BODY_FILE" | head -1 | grep -o '^"id":[0-9]*' | grep -o '[0-9]*')"
  else
    series_id="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | head -1 | grep -o '[0-9]*')"
  fi

  if [[ -n "$series_id" ]]; then
    api_call PUT "/series/$series_id/monitor" '{"monitored":true}' '^(200|204)$'
    local profile_id
    profile_id="$(grep -o '"id":[0-9]*' "$quality_profiles_file" 2>/dev/null | head -1 | grep -o '[0-9]*')"
    if [[ -n "$profile_id" ]]; then
      api_call PUT "/series/$series_id/qualityprofile" "{\"qualityProfileId\":$profile_id}" '^(200|204)$'
    else
      skip_test "Series: no quality profile found, skipping /qualityprofile assignment"
    fi
  else
    skip_test "Series: could not parse added series' id, skipping monitor/qualityprofile"
  fi

  section "Series: Wanted, Calendar"
  api_call GET "/wanted/episodes/missing"
  api_call GET "/wanted/episodes/cutoffunmet"
  api_call GET "/calendar"

  section "Series: Library Import"
  api_call GET "/libraryimport/series/scan?rootFolderId=$root_folder_id"
  api_call POST "/libraryimport/series" '{"items":[]}'

  section "Series: cleanup"
  if [[ -n "${series_id:-}" ]]; then
    api_call DELETE "/series/$series_id" '^20[04]$'
  fi
  if [[ "$created_root_folder" == "true" ]]; then
    api_call DELETE "/rootfolder/$root_folder_id" '^20[04]$'
  fi
}
