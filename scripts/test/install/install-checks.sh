#!/usr/bin/env bash
# Fresh-install checks for Castrarium. Run ON THE HOST after install.sh finished (as root).
#   bash install-checks.sh [install-dir] [base-url]
# Read-only: it changes nothing. Prints PASS/FAIL per check and exits non-zero on any FAIL.
DIR="${1:-/root/castrarium}"
BASE="${2:-http://127.0.0.1:6969}"
pass=0; fail=0
ok()  { echo "PASS  $1"; pass=$((pass+1)); }
bad() { echo "FAIL  $1  ($2)"; fail=$((fail+1)); }
chk() { if eval "$2"; then ok "$1"; else bad "$1" "$2"; fi; }

# I-03 files
chk "I-03a docker-compose.yml exists"        "[ -s '$DIR/docker-compose.yml' ]"
chk "I-03b .env exists"                      "[ -s '$DIR/.env' ]"
chk "I-03c upgrade.sh exists and executable" "[ -x '$DIR/upgrade.sh' ]"
chk "I-03d setup-shared-drive.sh exists"     "[ -f '$DIR/scripts/setup-shared-drive.sh' ]"
chk "I-03e appdata and data folders exist"   "[ -d '$DIR/appdata' ] && [ -d '$DIR/data' ]"

# I-02 containers (name list from the installer output)
for c in castrarium castrarium-postgres castrarium-redis castrarium-socket-proxy castrarium-solver; do
  chk "I-02 container $c running" "[ \"\$(docker inspect -f '{{.State.Running}}' $c 2>/dev/null)\" = true ]"
done
for c in castrarium castrarium-postgres castrarium-redis; do
  h=$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' $c 2>/dev/null)
  chk "I-02 container $c healthy ($h)" "[ '$h' = healthy ]"
done

# I-04 image tags are a release, not dev
img=$(docker inspect -f '{{.Config.Image}}' castrarium 2>/dev/null)
chk "I-04 app image is a release tag ($img)" "echo '$img' | grep -Eq ':(latest|[0-9]+\\.[0-9]+\\.[0-9]+)\$'"
chk "I-04b image is not a dev build"         "! echo '$img' | grep -qi dev"

# I-06 port answers, first-run redirect, anonymous API refused
code() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
chk "I-06 GET / answers (200/302)"           "[ \"\$(code $BASE/)\" = 200 ] || [ \"\$(code $BASE/)\" = 302 ]"
chk "I-06b /setup answers 200 on first run"  "[ \"\$(code $BASE/setup)\" = 200 ]"
chk "I-06c /api/v1/auth/me refuses anonymous" "[ \"\$(code $BASE/api/v1/auth/me)\" = 401 ] || [ \"\$(code $BASE/api/v1/auth/me)\" = 403 ]"
chk "I-06d /api/v1/settings/public answers"  "[ \"\$(code $BASE/api/v1/settings/public)\" = 200 ]"

# I-07 initialized flag (true only after the wizard is finished)
echo "INFO  settings/public: $(curl -s $BASE/api/v1/settings/public | head -c 300)"

echo "----"; echo "passed $pass, failed $fail"
[ "$fail" -eq 0 ]
