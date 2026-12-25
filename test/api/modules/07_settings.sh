#!/usr/bin/env bash
# Settings: read-only across the board (GET only) for anything that holds
# real configuration (General, Plex, Metadata Providers, Notifications,
# dockerhub), since overwriting those on a live instance would be a real
# behavior change, not a test. Jobs/cache actions are included directly —
# "run a job now" / "flush a cache" are themselves safe, idempotent
# actions, not configuration changes.
set -uo pipefail

test_settings() {
  section "Settings: General, Plex, Metadata"
  api_call GET "/settings/main"
  api_call GET "/settings/plex"
  api_call GET "/settings/plex/devices/servers" '' '^(200|400)$' # 400 = no Plex account linked
  api_call GET "/settings/plex/sync"
  api_call GET "/settings/metadatas"
  api_call POST "/settings/metadatas/test" '{}'

  section "Settings: About, Logs"
  api_call GET "/settings/about"
  api_call GET "/settings/logs"

  section "Settings: Jobs & Cache"
  api_call GET "/settings/jobs"
  local jobs_file="$LAST_BODY_FILE"
  local job_id
  job_id="$(grep -o '"id":"[^"]*"' "$jobs_file" 2>/dev/null | head -1 | sed 's/"id":"//;s/"$//')"
  if [[ -n "$job_id" && "$RUN_DESTRUCTIVE_TESTS" == "true" ]]; then
    api_call POST "/settings/jobs/$job_id/run"
  else
    skip_test "Settings: /jobs/{id}/run (set RUN_DESTRUCTIVE_TESTS=true; a job can search and grab)"
  fi

  api_call GET "/settings/cache"
  local cache_file="$LAST_BODY_FILE"
  local cache_id
  cache_id="$(grep -o '"id":"[^"]*"' "$cache_file" 2>/dev/null | head -1 | sed 's/"id":"//;s/"$//')"
  if [[ -n "$cache_id" ]]; then
    api_call POST "/settings/cache/$cache_id/flush"
  else
    skip_test "Settings: no cache id found in /settings/cache, skipping /cache/{id}/flush"
  fi

  section "Settings: Notifications (read-only)"
  for channel in discord slack telegram pushbullet pushover gotify ntfy email webhook webpush; do
    api_call GET "/settings/notifications/$channel"
  done
}
