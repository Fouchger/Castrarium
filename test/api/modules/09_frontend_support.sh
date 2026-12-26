#!/usr/bin/env bash
# Endpoints the frontend calls that were missing (#292). Nothing is changed:
# the reset request names an address with no account, and the delete an id
# that does not exist.
set -uo pipefail

test_frontend_support() {
  section "Password reset and media delete"
  api_call POST "/auth/reset-password" '{"email":"nobody@apitest.invalid"}'
  api_call POST "/auth/reset-password" '{}' '^500$'
  api_call POST "/auth/reset-password/not-a-real-token" '{"password":"long-enough-1"}' '^500$'
  api_call POST "/auth/reset-password/not-a-real-token" '{"password":"short"}' '^500$'
  api_call DELETE "/media/999999999" "" '^404$'

}
