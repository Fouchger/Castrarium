#!/usr/bin/env bash
# Castrarium upgrade checks. Run ON THE HOST, as root, in or against the install folder:
#   bash upgrade-checks.sh [install-dir] [base-url]
#
# Default mode is READ ONLY: it changes nothing. It checks upgrade.sh's interface (--help, --check, refused arguments,
# --restore with a missing file), that the running version is a release, and what an earlier upgrade left behind.
#
# Opt-in modes CHANGE the install. Use a disposable test install only, and a release that is newer than the running one:
#   UPGRADE_RUN=1 UPGRADE_TO=0.0.5 bash upgrade-checks.sh      upgrade with ./upgrade.sh --yes, then verify:
#       a backup was written and can be read, docker-compose.yml.previous exists, the override file and .env keys
#       (except CASTRARIUM_VERSION) are unchanged, the app is healthy on the new version, Postgres and Redis were NOT
#       recreated, no table lost rows, the data folders are untouched, and the API still answers.
#   UPGRADE_ROLLBACK=1 UPGRADE_BACK_TO=0.0.4 bash upgrade-checks.sh   go back with --version and check the same again.
# The in-app Upgrade button is tested by hand (see README): this script never presses it.
#
# Written 2027-01-02 against upgrade.sh of 0.0.4 (issues #241, #260, #276). Not yet run against a real upgrade: the first
# real run waits for the next release (0.0.4 is the newest published version).
DIR="${1:-/root/castrarium}"
BASE="${2:-http://127.0.0.1:6969}"
pass=0; fail=0
ok()  { echo "PASS  $1"; pass=$((pass+1)); }
bad() { echo "FAIL  $1  ($2)"; fail=$((fail+1)); }
chk() { if eval "$2"; then ok "$1"; else bad "$1" "$2"; fi; }
cd "$DIR" 2>/dev/null || { echo "FAIL  install folder $DIR not found"; exit 1; }
running() { docker inspect -f '{{.Config.Image}}' castrarium 2>/dev/null | sed 's/.*://'; }
health()  { docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' castrarium 2>/dev/null; }
started() { docker inspect -f '{{.State.StartedAt}}' "$1" 2>/dev/null; }
counts()  { docker compose exec -T postgres psql -U castrarium -d castrarium -tA -c "select relname||':'||n_live_tup from pg_stat_user_tables order by 1" 2>/dev/null; }
exact_counts() {
  local t; for t in $(docker compose exec -T postgres psql -U castrarium -d castrarium -tA -c "select tablename from pg_tables where schemaname='public' order by 1" 2>/dev/null); do
    printf '%s:%s\n' "$t" "$(docker compose exec -T postgres psql -U castrarium -d castrarium -tA -c "select count(*) from \"$t\"" 2>/dev/null)"
  done
}

# ---- U-01 the script and what it reports (read only)
chk "U-01a upgrade.sh exists and is executable" "[ -x ./upgrade.sh ]"
chk "U-01b --help prints usage and exits 0"      "./upgrade.sh --help 2>&1 | grep -q -- '--check' && ./upgrade.sh --help >/dev/null 2>&1"
cur=$(running)
chk "U-01c running version is x.y.z ($cur)"      "echo '$cur' | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+\$'"
out=$(./upgrade.sh --check 2>&1); rc=$?
chk "U-01d --check exits 0 (up to date) or 10 (upgrade available) (got $rc)" "[ $rc -eq 0 ] || [ $rc -eq 10 ]"
chk "U-01e --check names the running version"     "echo \"\$out\" | grep -q '$cur'"
chk "U-01f --check changed nothing (same version, healthy)" "[ \"\$(running)\" = '$cur' ] && [ \"\$(health)\" = healthy ]"
./upgrade.sh --bogus >/dev/null 2>&1; chk "U-02a unknown option is refused (non-zero)"        "[ $? -ne 0 ]"
./upgrade.sh --version abc --yes >/dev/null 2>&1; chk "U-02b a malformed version is refused"  "[ $? -ne 0 ]"
./upgrade.sh --version >/dev/null 2>&1; chk "U-02c --version without a value is refused"      "[ $? -ne 0 ]"
./upgrade.sh --restore /nonexistent.dump --yes >/dev/null 2>&1; chk "U-02d --restore of a missing file is refused" "[ $? -ne 0 ]"
chk "U-02e those refusals changed nothing"        "[ \"\$(running)\" = '$cur' ] && [ \"\$(health)\" = healthy ]"
# with no route to GitHub the script must say so, not upgrade or break
CASTRARIUM_LATEST_URL=http://127.0.0.1:9/none ./upgrade.sh --check >/dev/null 2>&1; rc2=$?
chk "U-03 --check with an unreachable release source does not exit 0 silently as 'upgrade available' (got $rc2)" "[ $rc2 -ne 10 ]"
# the API the UI reads
code() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
chk "U-04 GET /api/v1/system/update refuses anonymous" "[ \"\$(code $BASE/api/v1/system/update)\" = 401 ] || [ \"\$(code $BASE/api/v1/system/update)\" = 403 ]"
chk "U-04b POST /api/v1/system/upgrade refuses anonymous" "[ \"\$(code -X POST $BASE/api/v1/system/upgrade)\" = 401 ] || [ \"\$(code -X POST $BASE/api/v1/system/upgrade)\" = 403 ]"
# what an earlier upgrade leaves behind (only checked if one ran)
if ls backups/*.dump backups/*.sql* >/dev/null 2>&1; then
  b=$(ls -t backups/* | head -1)
  chk "U-05a newest backup is not empty ($b)" "[ -s '$b' ]"
  chk "U-05b newest backup is readable by pg_restore" "docker compose exec -T postgres pg_restore -l < '$b' >/dev/null 2>&1"
else echo "INFO  no backups/ yet (no upgrade has run on this install)"; fi

# ---- U-10 full upgrade (opt-in, changes the install)
if [ "${UPGRADE_RUN:-0}" = 1 ]; then
  to="${UPGRADE_TO:?set UPGRADE_TO to the release to go to, for example 0.0.5}"
  echo "INFO  upgrading $cur -> $to (this changes the install)"
  before=$(exact_counts); pg0=$(started castrarium-postgres); rd0=$(started castrarium-redis)
  envb=$(grep -v '^CASTRARIUM_VERSION=' .env | sort); ovr=$(cat docker-compose.override.yml 2>/dev/null | sha256sum)
  nb=$(ls backups 2>/dev/null | wc -l)
  ./upgrade.sh --version "$to" --yes > /tmp/upgrade-run.log 2>&1; rc=$?
  chk "U-10a upgrade.sh exits 0 (got $rc; log /tmp/upgrade-run.log)" "[ $rc -eq 0 ]"
  chk "U-10b app runs version $to"                  "[ \"\$(running)\" = '$to' ]"
  chk "U-10c app is healthy"                        "[ \"\$(health)\" = healthy ]"
  chk "U-10d a new backup was written"              "[ \$(ls backups | wc -l) -gt $nb ]"
  nbk=$(ls -t backups/* | head -1)
  chk "U-10e the backup reads back (pg_restore -l)" "docker compose exec -T postgres pg_restore -l < '$nbk' >/dev/null 2>&1"
  chk "U-10f docker-compose.yml.previous was kept"  "[ -s docker-compose.yml.previous ]"
  chk "U-10g .env keys other than the version are unchanged" "[ \"\$(grep -v '^CASTRARIUM_VERSION=' .env | sort)\" = \"\$envb\" ]"
  chk "U-10h docker-compose.override.yml untouched"  "[ \"\$(cat docker-compose.override.yml 2>/dev/null | sha256sum)\" = '$ovr' ]"
  chk "U-10i Postgres not recreated (same StartedAt)" "[ \"\$(started castrarium-postgres)\" = '$pg0' ]"
  chk "U-10j Redis not recreated (same StartedAt)"    "[ \"\$(started castrarium-redis)\" = '$rd0' ]"
  after=$(exact_counts)
  lost=$(join -t: -j1 <(echo "$before" | grep -Eiv 'session|job|log|task|audit' | sort) <(echo "$after" | sort) | awk -F: '$3<$2{print $1" "$2"->"$3}')
  chk "U-10k no table lost rows ($lost)"            "[ -z \"$lost\" ]"
  chk "U-10l settings/public answers 200 after the upgrade" "[ \"\$(code $BASE/api/v1/settings/public)\" = 200 ]"
  chk "U-10m Locksmith (solver) container is running" "[ \"\$(docker inspect -f '{{.State.Running}}' castrarium-solver 2>/dev/null)\" = true ]"
  chk "U-10n a second --check now says up to date (exit 0)" "./upgrade.sh --check >/dev/null 2>&1"
fi

# ---- U-20 go back (opt-in, changes the install)
if [ "${UPGRADE_ROLLBACK:-0}" = 1 ]; then
  back="${UPGRADE_BACK_TO:?set UPGRADE_BACK_TO to the version to return to, for example 0.0.4}"
  now=$(running); echo "INFO  going back $now -> $back"
  ./upgrade.sh --version "$back" --yes > /tmp/upgrade-back.log 2>&1; rc=$?
  chk "U-20a --version $back exits 0 (got $rc; log /tmp/upgrade-back.log)" "[ $rc -eq 0 ]"
  chk "U-20b app runs version $back"  "[ \"\$(running)\" = '$back' ]"
  chk "U-20c app is healthy"          "[ \"\$(health)\" = healthy ]"
  chk "U-20d settings/public answers 200" "[ \"\$(code $BASE/api/v1/settings/public)\" = 200 ]"
fi

echo "----"; echo "passed $pass, failed $fail"
[ "$fail" -eq 0 ]
