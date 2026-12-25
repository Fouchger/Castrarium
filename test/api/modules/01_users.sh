#!/usr/bin/env bash
# Users & Permissions: list, create a throwaway local test user, read its
# sub-settings, edit its permission bitmask, then delete it. Never touches
# the real admin account or any pre-existing user.
set -uo pipefail

test_users() {
  section "Users & Permissions"
  api_call GET "/user"
  api_call GET "/auth/me"

  local email="apitest+${RUN_ID}@castrarium.test"
  api_call POST "/user" "{\"email\":\"$email\",\"username\":\"apitest-$RUN_ID\",\"password\":\"Test1234!\"}" '^201$'
  local new_id
  new_id="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | head -1 | grep -o '[0-9]*')"

  if [[ -z "$new_id" ]]; then
    skip_test "Users: could not parse created test user's id, skipping its sub-tests and cleanup"
    return
  fi

  api_call GET "/user/$new_id"
  api_call GET "/user/$new_id/requests"
  api_call GET "/user/$new_id/settings/main"
  api_call GET "/user/$new_id/settings/notifications"
  api_call GET "/user/$new_id/settings/permissions"
  api_call POST "/user/$new_id/settings/permissions" '{"permissions":32}'

  api_call DELETE "/user/$new_id" '' '^20[04]$'
}
