#!/usr/bin/env bash
# Usage: code-changed.sh <base> <head>. Prints "true" if the change touches anything besides documentation, templates,
# licence texts and release-package files (nothing that goes into the app binary), otherwise "false".
# Used so a docs-only change neither runs the Go tests again nor builds a new image.
# Changes to the workflows and scripts under .github count as code: a change to the CI itself must run the tests.
# A failure (a bad ref, no git) stops the script with a non-zero exit; it never turns into an answer.
set -euo pipefail
files=$(git diff --name-only "$1" "$2")
if grep -Evq '^(docs/|THIRD_PARTY_LICENSES/|release/|\.github/(ISSUE_TEMPLATE/|CODEOWNERS|pull_request_template\.md)|[^/]+\.md$|LICENSE$)' <<<"$files"; then
  echo true
else
  echo false
fi
