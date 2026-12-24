#!/usr/bin/env bash
# Downloaders & Docker: read-only by default (get config, get status) since
# this instance's Gluetun/qBittorrent are real, running containers other
# tests (Movies grab) may depend on. Actions that stop/restart/pull/update
# containers only run when RUN_DESTRUCTIVE_TESTS=true.
set -uo pipefail

test_downloaders() {
  section "Downloaders (Gluetun / qBittorrent)"
  api_call GET "/settings/gluetun"
  api_call GET "/settings/gluetun/status"
  api_call GET "/settings/qbittorrent"
  api_call GET "/settings/qbittorrent/status"
  api_call GET "/settings/qbittorrent/advanced"
  api_call GET "/settings/qbittorrent/categories"
  api_call GET "/settings/dockerhub"

  if [[ "$RUN_DESTRUCTIVE_TESTS" == "true" ]]; then
    section "Downloaders: container actions (destructive, opt-in)"
    api_call POST "/settings/gluetun/restart"
    api_call POST "/settings/qbittorrent/restart"
  else
    skip_test "Downloaders: container restart/stop/pull actions (set RUN_DESTRUCTIVE_TESTS=true to include)"
  fi

  section "Docker management"
  if [[ "$RUN_DESTRUCTIVE_TESTS" == "true" ]]; then
    api_call POST "/settings/containers/update-all"
  else
    skip_test "Docker: /settings/containers/update-all (set RUN_DESTRUCTIVE_TESTS=true to include — restarts every container)"
  fi
}
