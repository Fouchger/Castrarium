#!/usr/bin/env bash
# Fresh-install checks for the PUBLISHED PACKAGE (v0.0.5 or later), read only. Run ON THE HOST as root, after the package's install.sh finished
# on a disposable host (for example the test LXC):
#   EXPECT=0.0.5 bash package-install-checks.sh [install-dir] [base-url]
# It adds to install-checks.sh (run that one too): who owns what, what .env holds, the port, the migrations, the solver image and the
# healthy app. Nothing is changed. Written 2027-01-02 from release/install.sh and release/docker-compose.yml of dev 482085f; NOT YET RUN
# against the published package (it does not exist yet).
DIR="${1:-/root/castrarium}"; BASE="${2:-http://127.0.0.1:6969}"; EXPECT="${EXPECT:?set EXPECT to the release, for example 0.0.5}"
pass=0; fail=0
ok()  { echo "PASS  $1"; pass=$((pass+1)); }
bad() { echo "FAIL  $1  ($2)"; fail=$((fail+1)); }
chk() { if eval "$2"; then ok "$1"; else bad "$1" "$2"; fi; }
cd "$DIR" 2>/dev/null || { echo "FAIL  install folder $DIR not found"; exit 1; }
PG() { docker compose exec -T postgres psql -U castrarium -d castrarium -tA -c "$1" 2>/dev/null; }
envget() { sed -n "s/^$1=//p" .env | tail -1; }

# ---- the folder and what the installer wrote
for f in docker-compose.yml .env upgrade.sh scripts/setup-shared-drive.sh; do chk "P-I-01 $f exists" "[ -s '$f' ]"; done
chk "P-I-02 the install folder is group-owned by 65532 (the app writes the override file here)" "[ \"\$(stat -c %g .)\" = 65532 ]"
chk "P-I-03 .env and docker-compose.yml are group-owned by 65532" "[ \"\$(stat -c %g .env)\" = 65532 ] && [ \"\$(stat -c %g docker-compose.yml)\" = 65532 ]"
chk "P-I-04 appdata/castrarium belongs to 65532:65532" "[ \"\$(stat -c %u:%g appdata/castrarium)\" = 65532:65532 ]"
for d in castrarium postgres redis solver; do chk "P-I-05 appdata/$d exists" "[ -d appdata/$d ]"; done
chk "P-I-06 .env names CASTRARIUM_APPDATA inside the install folder" "[ \"\$(envget CASTRARIUM_APPDATA)\" = \"$(pwd)/appdata\" ]"
chk "P-I-07 .env names CASTRARIUM_HOST_DIR (the folder as the host sees it)" "[ -n \"\$(envget CASTRARIUM_HOST_DIR)\" ]"
chk "P-I-09 docker-compose.yml is valid (docker compose config)" "docker compose config -q"
chk "P-I-10 the compose file pins this release as its default tag ($EXPECT)" "grep -q 'CASTRARIUM_VERSION:-$EXPECT}' docker-compose.yml"

# ---- the running stack
img=$(docker inspect -f '{{.Config.Image}}' castrarium 2>/dev/null)
chk "P-I-11 the app runs ghcr.io/fouchger/castrarium:$EXPECT (got $img)" "[ '$img' = ghcr.io/fouchger/castrarium:$EXPECT ]"
chk "P-I-12 the app container runs as uid 65532" "docker inspect -f '{{.Config.User}}' castrarium | grep -Eq '^65532(:65532)?\$'"
chk "P-I-13 the app root file system is read only and all capabilities are dropped" "[ \"\$(docker inspect -f '{{.HostConfig.ReadonlyRootfs}}' castrarium)\" = true ] && docker inspect -f '{{.HostConfig.CapDrop}}' castrarium | grep -qi all"
chk "P-I-14 the app is healthy" "[ \"\$(docker inspect -f '{{.State.Health.Status}}' castrarium)\" = healthy ]"
port=$(envget CASTRARIUM_PORT); port=${port:-6969}
chk "P-I-15 the published port $port answers (/api/v1/settings/public)" "curl -fsS $BASE/api/v1/settings/public >/dev/null"
chk "P-I-16 the app publishes only the one port on the host (no Postgres/Redis port)" "! docker ps --format '{{.Names}} {{.Ports}}' | grep -E 'castrarium-(postgres|redis)' | grep -q '0.0.0.0'"
# ---- the database
last=$(PG "select max(name) from schema_migrations")
chk "P-I-17 migrations applied through 0034 or later (last: $last)" "[ \"\$(echo '$last' | cut -c1-4)\" -ge 34 ] 2>/dev/null"
n=$(PG "select count(*) from schema_migrations"); chk "P-I-18 schema_migrations has a row for every migration (count $n, expected >= 34)" "[ '${n:-0}' -ge 34 ]"
# ---- Locksmith
chk "P-I-19 the solver image of this release is on the host" "docker image inspect ghcr.io/fouchger/castrarium-solver:$EXPECT >/dev/null 2>&1"
chk "P-I-20 the solver container runs (healthy may take a minute)" "[ \"\$(docker inspect -f '{{.State.Running}}' castrarium-solver 2>/dev/null)\" = true ]"
# ---- scripts in the package
chk "P-I-21 upgrade.sh --help works" "./upgrade.sh --help >/dev/null 2>&1"
chk "P-I-22 upgrade.sh --check says up to date on the newest release (exit 0) or names a newer one (exit 10)" "./upgrade.sh --check >/dev/null 2>&1; rc=\$?; [ \$rc -eq 0 ] || [ \$rc -eq 10 ]"
echo "----"; echo "passed $pass, failed $fail"; [ "$fail" -eq 0 ]
