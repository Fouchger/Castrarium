#!/usr/bin/env bash
# Upgrade checks for the PUBLISHED PACKAGE: v0.0.4 -> v0.0.5 and v0.0.3 -> v0.0.5, and the rollback. Run ON THE HOST as root, on a DISPOSABLE host.
# Each mode CHANGES the install. Order for one pair:
#   1. FROM=0.0.4 bash package-upgrade-checks.sh prepare        install the OLD package (its install.sh from tag v$FROM), wait until healthy
#   2. (use the old version: seed data, see package-seed.js)    sign in, make users, a request, a root folder, a setting, a library
#   3. bash package-upgrade-checks.sh snapshot                  write what must survive (row counts, users, requests, settings, folders)
#   4. TO=0.0.5 bash package-upgrade-checks.sh upgrade          run ./upgrade.sh --version $TO --yes, then verify
#      or press Upgrade in the UI (System > About) and then:   TO=0.0.5 bash package-upgrade-checks.sh verify
#   5. TO=0.0.5 bash package-upgrade-checks.sh rollback         force two failed upgrades and check the way back (see below)
# Then clean the host and start again with FROM=0.0.3.
# Pulling the images is done by upgrade.sh and install.sh (the app image, and the solver, about 3.5 GB): each pull needs Fouchger's OK.
# Written 2027-01-02 from release/upgrade.sh of dev 482085f; NOT YET RUN (v0.0.5 is not published). Real accounts are never used.
DIR="${DIR:-/root/castrarium}"; BASE="${BASE:-http://127.0.0.1:6969}"; MODE="${1:?prepare|snapshot|upgrade|verify|rollback}"
SNAP="${SNAP:-/root/castrarium-upgrade-snapshot}"
pass=0; fail=0
ok()  { echo "PASS  $1"; pass=$((pass+1)); }
bad() { echo "FAIL  $1  ($2)"; fail=$((fail+1)); }
chk() { if eval "$2"; then ok "$1"; else bad "$1" "$2"; fi; }
running() { docker inspect -f '{{.Config.Image}}' castrarium 2>/dev/null | sed 's/.*://'; }
health()  { docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' castrarium 2>/dev/null; }
started() { docker inspect -f '{{.State.StartedAt}}' "$1" 2>/dev/null; }
wait_healthy() { for _ in $(seq 1 60); do [ "$(health)" = healthy ] && return 0; sleep 3; done; return 1; }
PG() { (cd "$DIR" && docker compose exec -T postgres psql -U castrarium -d castrarium -tA -c "$1" 2>/dev/null); }
# what must survive: exact row counts of every table, and the contents of the tables a person would miss
snapshot_to() {
  mkdir -p "$1"; cd "$DIR" || exit 1
  for t in $(PG "select tablename from pg_tables where schemaname='public' order by 1"); do printf '%s:%s\n' "$t" "$(PG "select count(*) from \"$t\"")"; done > "$1/counts.txt"
  PG "select email from users order by id" > "$1/users.txt"
  PG "select media_type||':'||tmdb_id from media_requests order by id" > "$1/requests.txt" 2>/dev/null
  PG "select path from root_folders order by id" > "$1/rootfolders.txt" 2>/dev/null
  PG "select key from settings order by key" > "$1/settingkeys.txt"
  PG "select key||'='||md5(value::text) from settings where key not like '%secret%' and key not like '%token%' and key not like '%password%' order by key" > "$1/settings.txt"
  grep -v '^CASTRARIUM_VERSION=' .env | sort > "$1/env.txt"; cat docker-compose.override.yml 2>/dev/null | sha256sum > "$1/override.sha"
  cp docker-compose.yml "$1/compose.old"; running > "$1/version.txt"
  started castrarium-postgres > "$1/pg-started.txt"; started castrarium-redis > "$1/redis-started.txt"
}

case "$MODE" in
prepare)
  FROM="${FROM:?set FROM to the old release, 0.0.4 or 0.0.3}"
  echo "INFO  installing the published package of v$FROM into $DIR (this pulls its images)"
  CASTRARIUM_DIR="$DIR" CASTRARIUM_VERSION="$FROM" CASTRARIUM_REPO_RAW="https://raw.githubusercontent.com/Fouchger/Castrarium/v$FROM" \
    bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/v$FROM/install.sh)"
  chk "P-U-00a the old version v$FROM runs" "[ \"\$(running)\" = '$FROM' ]"
  chk "P-U-00b it is healthy" "wait_healthy" ;;
snapshot)
  cd "$DIR" || exit 1; rm -rf "$SNAP"; snapshot_to "$SNAP"
  echo "INFO  snapshot in $SNAP: $(wc -l < "$SNAP/counts.txt") tables, $(wc -l < "$SNAP/users.txt") users, $(wc -l < "$SNAP/requests.txt") requests, $(wc -l < "$SNAP/rootfolders.txt") root folders"
  chk "P-U-01 the old install has data to keep (at least 2 users and 1 request: seed it first)" "[ \$(wc -l < '$SNAP/users.txt') -ge 2 ] && [ \$(wc -l < '$SNAP/requests.txt') -ge 1 ]" ;;
upgrade|verify)
  TO="${TO:?set TO to the release, for example 0.0.5}"; cd "$DIR" || exit 1
  [ -d "$SNAP" ] || { echo "FAIL  no snapshot in $SNAP (run snapshot first)"; exit 1; }
  old=$(cat "$SNAP/version.txt")
  if [ "$MODE" = upgrade ]; then
    ./upgrade.sh --check >/tmp/pk-check.log 2>&1; rc=$?
    chk "P-U-02 before: --check says an upgrade is available (exit 10, got $rc) and names $TO" "[ $rc -eq 10 ] && grep -q '$TO' /tmp/pk-check.log"
    nb=$(ls backups 2>/dev/null | wc -l)
    ./upgrade.sh --version "$TO" --yes >/tmp/pk-upgrade.log 2>&1; rc=$?
    chk "P-U-03 upgrade.sh exits 0 (got $rc; log /tmp/pk-upgrade.log)" "[ $rc -eq 0 ]"
    chk "P-U-04 it printed the backup it made and how to go back" "grep -q 'Backup:' /tmp/pk-upgrade.log && grep -q 'docker-compose.yml.previous' /tmp/pk-upgrade.log"
    chk "P-U-05 a new backup file exists" "[ \$(ls backups | wc -l) -gt $nb ]"
  fi
  chk "P-U-06 the app runs v$TO and is healthy" "[ \"\$(running)\" = '$TO' ] && wait_healthy"
  b=$(ls -t backups/* 2>/dev/null | head -1)
  chk "P-U-07 the newest backup is named with the old version v$old and is not empty ($b)" "echo '$b' | grep -q 'v$old' && [ -s '$b' ]"
  chk "P-U-08 the backup reads back (pg_restore -l)" "docker compose exec -T postgres pg_restore -l < '$b' >/dev/null 2>&1"
  chk "P-U-09 docker-compose.yml.previous is the old compose file" "cmp -s docker-compose.yml.previous '$SNAP/compose.old'"
  chk "P-U-10 the new compose file pins $TO and differs from the old one" "grep -q 'CASTRARIUM_VERSION:-$TO}' docker-compose.yml && ! cmp -s docker-compose.yml '$SNAP/compose.old'"
  chk "P-U-11 .env keys other than the version are unchanged" "[ \"\$(grep -v '^CASTRARIUM_VERSION=' .env | sort)\" = \"\$(cat '$SNAP/env.txt')\" ]"
  chk "P-U-12 docker-compose.override.yml (Settings > Folders) is untouched" "[ \"\$(cat docker-compose.override.yml 2>/dev/null | sha256sum)\" = \"\$(cat '$SNAP/override.sha')\" ]"
  chk "P-U-13 Postgres and Redis were not recreated" "[ \"\$(started castrarium-postgres)\" = \"\$(cat '$SNAP/pg-started.txt')\" ] && [ \"\$(started castrarium-redis)\" = \"\$(cat '$SNAP/redis-started.txt')\" ]"
  last=$(PG "select max(name) from schema_migrations")
  chk "P-U-14 migrations ran through 0034 or later (last: $last)" "[ \"\$(echo '$last' | cut -c1-4)\" -ge 34 ] 2>/dev/null"
  # data kept: no table lost rows (log/session/job tables may shrink), every user, request, folder and setting key is still there
  mkdir -p /tmp/pk-after && snapshot_to /tmp/pk-after
  lost=$(join -t: -j1 <(grep -Eiv 'session|job|log|task|audit|cache|release' "$SNAP/counts.txt" | sort) <(sort /tmp/pk-after/counts.txt) | awk -F: '$3<$2{print $1" "$2"->"$3}')
  chk "P-U-15 no table lost rows ($lost)" "[ -z \"$lost\" ]"
  chk "P-U-16 every user is still there" "[ -z \"\$(comm -23 <(sort '$SNAP/users.txt') <(sort /tmp/pk-after/users.txt))\" ]"
  chk "P-U-17 every request is still there" "[ -z \"\$(comm -23 <(sort '$SNAP/requests.txt') <(sort /tmp/pk-after/requests.txt))\" ]"
  chk "P-U-18 every root folder is still there" "[ -z \"\$(comm -23 <(sort '$SNAP/rootfolders.txt') <(sort /tmp/pk-after/rootfolders.txt))\" ]"
  chk "P-U-19 every setting keeps its value (settings that existed before)" "[ -z \"\$(comm -23 <(sort '$SNAP/settings.txt') <(sort /tmp/pk-after/settings.txt))\" ]"
  chk "P-U-20 the solver image of v$TO was pulled and Locksmith runs" "docker image inspect ghcr.io/fouchger/castrarium-solver:$TO >/dev/null 2>&1 && [ \"\$(docker inspect -f '{{.State.Running}}' castrarium-solver 2>/dev/null)\" = true ]"
  chk "P-U-21 the API answers after the upgrade" "[ \"\$(curl -s -o /dev/null -w '%{http_code}' $BASE/api/v1/settings/public)\" = 200 ]"
  chk "P-U-22 --check now says up to date (exit 0)" "./upgrade.sh --check >/dev/null 2>&1" ;;
rollback)
  TO="${TO:?set TO to the release the install runs now, for example 0.0.5}"; cd "$DIR" || exit 1
  [ "$(running)" = "$TO" ] || { echo "FAIL  the install must run v$TO first"; exit 1; }
  # a release whose compose file cannot run: a broken copy is served through CASTRARIUM_REPO_RAW (a folder, read with file://).
  W=$(mktemp -d); cp docker-compose.yml "$W/docker-compose.yml"
  # variant A: the app container cannot start (an entrypoint that does not exist)
  sed -i '/^  castrarium:/,/^  [a-z-]*:/ s#^    container_name: castrarium$#    container_name: castrarium\n    entrypoint: ["/no-such-binary"]#' "$W/docker-compose.yml"
  cp -p docker-compose.yml "$W/before.yml"; v0=$(running); env0=$(grep -v '^CASTRARIUM_VERSION=' .env | sort)
  # upgrade.sh only changes to a DIFFERENT version: the target is an older published release (PREV), with the broken compose
  PREV="${PREV:?set PREV to an older published release whose images exist, for example 0.0.4}"
  CASTRARIUM_REPO_RAW="file://$W" CASTRARIUM_WAIT=40 ./upgrade.sh --version "$PREV" --yes >/tmp/pk-rb-a.log 2>&1; rc=$?
  chk "P-R-01 the failed upgrade exits non-zero (got $rc; log /tmp/pk-rb-a.log)" "[ $rc -ne 0 ]"
  chk "P-R-02 it says it is going back" "grep -q 'Going back to' /tmp/pk-rb-a.log"
  chk "P-R-03 it prints the backup path it kept and the --restore command" "grep -Eq 'The database backup is kept: backups/castrarium-.*\\.dump' /tmp/pk-rb-a.log && grep -q -- '--restore' /tmp/pk-rb-a.log"
  chk "P-R-04 the previous compose file is back" "cmp -s docker-compose.yml '$W/before.yml'"
  chk "P-R-05 the previous version v$v0 runs and is healthy again" "[ \"\$(running)\" = '$v0' ] && wait_healthy"
  chk "P-R-06 .env keys are unchanged" "[ \"\$(grep -v '^CASTRARIUM_VERSION=' .env | sort)\" = \"\$env0\" ]"
  chk "P-R-07 the backup it kept can be read" "docker compose exec -T postgres pg_restore -l < \"\$(ls -t backups/*.dump | head -1)\" >/dev/null 2>&1"
  chk "P-R-08 the data is still there (users table not empty)" "[ \"\$(PG 'select count(*) from users')\" -ge 1 ]"
  # variant B: the new app starts but never becomes healthy
  cp docker-compose.yml "$W/docker-compose.yml"
  sed -i '/^  castrarium:/,/^  [a-z-]*:/ s#^    container_name: castrarium$#    container_name: castrarium\n    healthcheck: {test: ["CMD", "false"], interval: 3s, timeout: 2s, retries: 1}#' "$W/docker-compose.yml"
  CASTRARIUM_REPO_RAW="file://$W" CASTRARIUM_WAIT=30 ./upgrade.sh --version "$PREV" --yes >/tmp/pk-rb-b.log 2>&1; rc=$?
  chk "P-R-09 an upgrade that never becomes healthy exits non-zero (got $rc)" "[ $rc -ne 0 ]"
  chk "P-R-10 it rolled back and printed the backup path" "grep -q 'Going back to' /tmp/pk-rb-b.log && grep -Eq 'backup is kept: backups/' /tmp/pk-rb-b.log"
  chk "P-R-11 v$v0 is running and healthy again" "[ \"\$(running)\" = '$v0' ] && wait_healthy"
  # variant C: a version that was never published is refused before anything changes
  cp -p docker-compose.yml "$W/before2.yml"
  ./upgrade.sh --version 9.9.9 --yes >/tmp/pk-rb-c.log 2>&1; rc=$?
  chk "P-R-12 an unpublished version is refused, saying nothing was changed (got $rc)" "[ $rc -ne 0 ] && grep -q 'Nothing was changed' /tmp/pk-rb-c.log && cmp -s docker-compose.yml '$W/before2.yml'"
  rm -rf "$W" ;;
*) echo "usage: package-upgrade-checks.sh prepare|snapshot|upgrade|verify|rollback"; exit 2 ;;
esac
echo "----"; echo "passed $pass, failed $fail"; [ "$fail" -eq 0 ]
