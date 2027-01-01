#!/usr/bin/env bash
# Castrarium /setup: anonymous (not signed in) checks. Read-only: only GETs, plus POSTs that must be refused.
#   scripts/test/setup/api-anon.sh [BASE_URL]      default http://localhost:6969
# Exit code = number of failed checks. Needs only bash and curl.
BASE="${1:-http://localhost:6969}"; FAIL=0; N=0
chk() { N=$((N+1)); if [ "$2" = "$3" ]; then printf 'PASS %-8s %s\n' "$1" "$4"; else printf 'FAIL %-8s %s (want %s, got %s)\n' "$1" "$4" "$3" "$2"; FAIL=$((FAIL+1)); fi; }
code() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
has()  { curl -s -D - -o /dev/null "$BASE$1" | tr -d '\r' | grep -ci "^$2:"; }

chk A-01 "$(code $BASE/setup)" 200 "GET /setup serves the page"
for f in /css/auth.css /css/credits.css /js/ui.js /js/backdrop.js /js/api.js /js/setup.js /js/credits.js /img/logo_stacked.svg /img/jellyfin.svg /img/plex.svg /img/emby.svg /plexauth.html; do
  chk A-02 "$(code $BASE$f)" 200 "asset $f"; done
chk A-03 "$(curl -s $BASE/api/v1/settings/public | grep -c '"initialized"')" 1 "public settings expose initialized flag"
chk A-04 "$(code $BASE/api/v1/auth/me)" 401 "auth/me refused when anonymous"
for p in /api/v1/settings/plex /api/v1/settings/jellyfin /api/v1/settings/plex/devices/servers /api/v1/settings/plex/sync /api/v1/settings/jellyfin/sync; do
  chk A-05 "$(code $BASE$p)" 401 "GET $p refused when anonymous"; done
for p in /api/v1/settings/initialize /api/v1/settings/plex /api/v1/settings/jellyfin /api/v1/settings/plex/library/sync /api/v1/settings/jellyfin/library/sync; do
  c=$(code -X POST -H 'Content-Type: application/json' -d '{}' $BASE$p); case $c in 401|403) c=refused;; esac
  chk A-06 "$c" refused "POST $p refused when anonymous (no CSRF/session)"; done
c=$(code -X POST -H 'Content-Type: application/json' -d '{"username":"x","password":"y","hostname":"127.0.0.1","port":1,"useSsl":false,"urlBase":"","email":"a@b.c","serverType":2}' $BASE/api/v1/auth/jellyfin)
echo "INFO A-07 POST /auth/jellyfin to a closed port returned $c (expect 4xx/5xx JSON error, not a hang)"
chk A-08 "$(code --max-time 10 -X POST -H 'Content-Type: application/json' -d '{bad json' $BASE/api/v1/auth/jellyfin)" 400 "malformed JSON rejected with 400"
for h in Content-Security-Policy X-Content-Type-Options X-Frame-Options Referrer-Policy; do chk A-09 "$(has /setup $h)" 1 "/setup sends $h"; done
chk A-10 "$(curl -s $BASE/setup | grep -c '<html lang=')" 1 "page declares a language"
chk A-11 "$(code $BASE/setup/)" 200 "trailing slash on /setup"
chk A-12 "$(code $BASE/setup.html)" 200 "GET /setup.html (informational: direct file)"
echo "-- $N checks, $FAIL failed"; exit $FAIL
