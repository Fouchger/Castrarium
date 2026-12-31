#!/usr/bin/env bash
# Usage: code-changed.sh <base> <head>. Prints "true" if the change touches anything besides documentation, templates,
# licence texts and release-package files (nothing that goes into the app binary), otherwise "false".
# Used so a docs-only change neither runs the Go tests again nor builds a new image.
set -euo pipefail
git diff --name-only "$1" "$2" | grep -Evq '^(docs/|THIRD_PARTY_LICENSES/|release/|\.github/(ISSUE_TEMPLATE/|CODEOWNERS|pull_request_template\.md|workflows/|scripts/)|[^/]+\.md$|LICENSE$)' && echo true || echo false
