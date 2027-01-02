#!/usr/bin/env bash
#
# Castrarium: upgrade an installed stack in place, keeping its data and settings.
#
#   ./upgrade.sh                 upgrade to the newest published release
#   ./upgrade.sh --check         only say which version runs and which is newest (exit 10 when an upgrade is available)
#   ./upgrade.sh --version 0.4.1 go to (or back to) one given version
#   ./upgrade.sh --restore FILE  put a database backup made by this script back, then start the stack
#   ./upgrade.sh --yes           do not ask for confirmation
#
# Run it from the install folder (the one with docker-compose.yml and .env); install.sh puts it there.
#
# What it does, in this order, and stops at the first thing that is wrong:
#   1. finds the running version and the newest release (GitHub's "latest release", which exists only once the images are
#      published), and checks that the images of that version exist, Locksmith's (the Cloudflare solver, about 3.5 GB)
#      included, and that the disk has room for it;
#   2. backs up the database (pg_dump) into backups/ and checks the backup can be read back; nothing is deleted, ever;
#   3. replaces docker-compose.yml with the one of the release (the old one is kept as docker-compose.yml.previous) and,
#      only if .env already has a CASTRARIUM_VERSION line, updates that one line. Nothing else in .env changes, and
#      docker-compose.override.yml (the folders mapped in Settings > Folders) is not touched;
#   4. pulls the new images and runs `docker compose up -d`, which recreates only the containers whose image or
#      settings changed: Postgres and Redis keep running and the data folders are not touched;
#      Locksmith is pulled and started with them (from v0.0.4 on it is part of the stack);
#   5. waits for the app to report healthy (migrations run when it starts, so a migration that fails shows up here);
#      Locksmith is not waited for (the app works without it); its state is reported at the end;
#   6. if it does not become healthy, puts the previous compose file and version back, starts the previous version and
#      says how to restore the backup. The backup is kept.
#
# Settings through the environment (for testing and for hosts without a route to GitHub):
#   CASTRARIUM_REPO_RAW    where docker-compose.yml is fetched from (default: the main branch of the repository)
#   CASTRARIUM_LATEST_URL  where the newest release is read from (default: GitHub's latest release of the repository)
#   CASTRARIUM_NO_PULL=1   do not pull images (they were loaded with docker load); they must exist on this host
#   CASTRARIUM_WAIT        seconds to wait for healthy (default 180)

set -euo pipefail

if [[ -t 1 ]]; then
  C_INFO=$'\033[36m'; C_OK=$'\033[32m'; C_WARN=$'\033[33m'; C_FAIL=$'\033[31m'; C_RESET=$'\033[0m'
else
  C_INFO=''; C_OK=''; C_WARN=''; C_FAIL=''; C_RESET=''
fi
info() { printf '%s==>%s %s\n' "$C_INFO" "$C_RESET" "$1"; }
ok()   { printf '%s  ok%s  %s\n' "$C_OK" "$C_RESET" "$1"; }
warn() { printf '%sWARN%s  %s\n' "$C_WARN" "$C_RESET" "$1"; }
fail() { printf '%sFAIL%s  %s\n' "$C_FAIL" "$C_RESET" "$1" >&2; exit 1; }

REPO_RAW="${CASTRARIUM_REPO_RAW:-https://raw.githubusercontent.com/Fouchger/Castrarium/main}"
LATEST_URL="${CASTRARIUM_LATEST_URL:-https://api.github.com/repos/Fouchger/Castrarium/releases/latest}"
IMAGE="ghcr.io/fouchger/castrarium"
WAIT="${CASTRARIUM_WAIT:-180}"
APP=castrarium
DB_USER=castrarium
DB_NAME=castrarium

MODE=upgrade; TARGET=""; RESTORE_FILE=""; ASSUME_YES=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --check) MODE=check ;;
    --yes|-y) ASSUME_YES=1 ;;
    --version) [[ $# -ge 2 ]] || fail "--version needs a version, for example --version 0.4.1"; TARGET="${2#v}"; shift ;;
    --restore) [[ $# -ge 2 ]] || fail "--restore needs a backup file"; MODE=restore; RESTORE_FILE="$2"; shift ;;
    -h|--help) sed -n '3,32p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) fail "Unknown option '$1'. Try --help." ;;
  esac
  shift
done
[[ -z "$TARGET" || "$TARGET" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "A version looks like 0.4.1 (got '${TARGET}')."

# --- Where we are ------------------------------------------------------------
cd "$(dirname "$(readlink -f "$0")")"
[[ -f docker-compose.yml && -f .env ]] || fail "Run this from the install folder: docker-compose.yml and .env are not here ($(pwd))."
command -v docker >/dev/null 2>&1 || fail "docker is not installed or not on the PATH."
docker compose version >/dev/null 2>&1 || fail "The 'docker compose' plugin is not available."
docker info >/dev/null 2>&1 || fail "Cannot talk to the Docker daemon (is it running, and are you allowed to use it? Try sudo)."

# Locksmith, the Cloudflare solver, is part of the stack. Its image is about 3.5 GB, so say so and check the disk
# Docker keeps its images on before pulling. CASTRARIUM_SKIP_DISK_CHECK=1 skips the check.
SOLVER_IMAGE_REPO="ghcr.io/fouchger/castrarium-solver"
SOLVER_NEED_GB=4   # the solver image plus some room
docker_root_free_gb() {
  local d; d="$(docker info -f '{{.DockerRootDir}}' 2>/dev/null || true)"
  [[ -n "$d" && -d "$d" ]] || d=/var/lib/docker
  [[ -d "$d" ]] || d="$PWD"
  df -Pk "$d" 2>/dev/null | awk 'NR==2{printf "%d", $4/1048576}'
}
# ver_ge A B: A >= B for dotted versions.
ver_ge() { [[ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -n1)" == "$2" ]]; }
require_compose_20() {
  local v; v="$(docker compose version --short 2>/dev/null | sed 's/^v//')"
  ver_ge "${v:-0}" 2.20.0 || fail "Docker Compose ${v:-unknown} is too old: 2.20 or newer is needed (Locksmith is an optional dependency of the app in docker-compose.yml). Update the compose plugin (https://docs.docker.com/compose/install/linux/) and re-run."
}

require_compose_20
command -v curl >/dev/null 2>&1 || fail "curl is required."

# Two upgrades at once would fight over the compose file.
exec 9>.upgrade.lock
if command -v flock >/dev/null 2>&1; then flock -n 9 || fail "Another upgrade is running in this folder."; fi

env_get() { sed -n "s/^$1=//p" .env | tail -1; }
env_has() { grep -q "^$1=" .env; }
# env_set KEY VALUE changes an existing line only. An absent key is left absent on purpose.
env_set() { sed -i "s|^$1=.*|$1=$2|" .env; }

running_version() {
  local img
  img="$(docker inspect -f '{{.Config.Image}}' "$APP" 2>/dev/null || true)"
  [[ -n "$img" ]] && printf '%s' "${img##*:}"
}
health() { docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$APP" 2>/dev/null || echo missing; }

# wait_healthy succeeds when the app container is healthy, and gives up early when it is restarting or has exited.
wait_healthy() {
  local deadline=$((SECONDS + WAIT)) st state
  while (( SECONDS < deadline )); do
    st="$(health)"
    state="$(docker inspect -f '{{.State.Status}}' "$APP" 2>/dev/null || echo missing)"
    [[ "$st" == "healthy" ]] && return 0
    [[ "$state" == "exited" || "$state" == "dead" || "$state" == "restarting" ]] && return 1
    [[ "$st" == "unhealthy" ]] && return 1
    sleep 3
  done
  return 1
}

compose_is_sane() { docker compose -f "$1" config -q >/dev/null 2>&1; }

# --- restore -------------------------------------------------------------------
if [[ "$MODE" == restore ]]; then
  [[ -f "$RESTORE_FILE" ]] || fail "No such backup file: ${RESTORE_FILE}"
  info "Checking the backup can be read ..."
  docker compose exec -T postgres pg_restore -l < "$RESTORE_FILE" >/dev/null 2>&1 || fail "${RESTORE_FILE} is not a readable database backup."
  warn "This replaces the database with the backup ${RESTORE_FILE}. Anything saved since it was made is lost."
  if [[ "$ASSUME_YES" -ne 1 ]]; then
    [[ -t 0 ]] || fail "Run it in a terminal, or add --yes."
    read -r -p "Restore now? [y/N] " a; [[ "$a" == [yY]* ]] || fail "Not restored."
  fi
  info "Stopping ${APP} ..."
  docker compose stop "$APP" >/dev/null
  info "Restoring ..."
  docker compose exec -T postgres pg_restore -U "$DB_USER" -d "$DB_NAME" --clean --if-exists --no-owner < "$RESTORE_FILE" \
    || fail "pg_restore reported errors. The stack is left stopped; the backup file is unchanged."
  info "Starting ${APP} ..."
  docker compose up -d >/dev/null
  wait_healthy || fail "Restored, but ${APP} is not healthy: docker compose logs --tail 50 ${APP}"
  ok "Restored and healthy."
  exit 0
fi

# --- check ---------------------------------------------------------------------
CURRENT="$(running_version || true)"
[[ -n "$CURRENT" ]] || CURRENT="$(env_get CASTRARIUM_VERSION)"
[[ -n "$CURRENT" ]] || CURRENT="$(sed -n 's/.*CASTRARIUM_VERSION:-\([^}]*\)}.*/\1/p' docker-compose.yml | head -1)"
[[ -n "$CURRENT" ]] || CURRENT="unknown"

if [[ -z "$TARGET" ]]; then
  info "Looking up the newest release ..."
  TAG="$(curl -fsSL -H 'Accept: application/vnd.github+json' "$LATEST_URL" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"v\{0,1\}\([0-9][0-9.]*\)".*/\1/p' | head -1)" \
    || fail "Could not read the newest release from ${LATEST_URL}. Check the network, or name a version with --version."
  [[ "$TAG" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "The newest release could not be read (got '${TAG}'). Name a version with --version."
  TARGET="$TAG"
fi
echo "  Running: ${CURRENT}"
echo "  Newest:  ${TARGET}"

if [[ "$MODE" == check ]]; then
  if [[ "$CURRENT" == "$TARGET" ]]; then ok "Up to date."; exit 0; fi
  info "An upgrade is available: ./upgrade.sh"; exit 10
fi
if [[ "$CURRENT" == "$TARGET" ]]; then ok "Already on ${TARGET}. Nothing to do."; exit 0; fi

[[ "$(health)" != missing ]] || warn "The ${APP} container is not running; the upgrade will start it."
RUNNING="$(docker compose ps --status running --services 2>/dev/null || true)"
grep -qx postgres <<< "$RUNNING" || fail "The database container is not running, so it cannot be backed up. Start the stack first: docker compose up -d"

if [[ "$ASSUME_YES" -ne 1 ]]; then
  if [[ -t 0 ]]; then
    read -r -p "Upgrade ${CURRENT} -> ${TARGET}? The database is backed up first. [y/N] " a
    [[ "$a" == [yY]* ]] || fail "Not upgraded."
  else
    fail "Run it in a terminal, or add --yes."
  fi
fi

# --- 1. the images must exist before anything changes -------------------------------
if [[ "${CASTRARIUM_NO_PULL:-0}" == 1 ]]; then
  docker image inspect "${IMAGE}:${TARGET}" >/dev/null 2>&1 || fail "${IMAGE}:${TARGET} is not on this host (CASTRARIUM_NO_PULL is set)."
else
  info "Checking that ${IMAGE}:${TARGET} is published ..."
  docker manifest inspect "${IMAGE}:${TARGET}" >/dev/null 2>&1 || fail "${IMAGE}:${TARGET} does not exist (yet). Nothing was changed."
fi

# From v0.0.4 the release's compose file has a solver service: its image of the same version must exist as well,
# and it is big. Read the compose file of the release now, so that this is known before anything changes.
NEW_HAS_SOLVER=0
if curl -fsSL "${REPO_RAW}/docker-compose.yml" 2>/dev/null | tr -d '\r' | grep -qE '^  solver:[[:space:]]*$'; then NEW_HAS_SOLVER=1; fi
if [[ "$NEW_HAS_SOLVER" -eq 1 ]]; then
  SOLVER_LOCAL=0; docker image inspect "${SOLVER_IMAGE_REPO}:${TARGET}" >/dev/null 2>&1 && SOLVER_LOCAL=1
  if [[ "${CASTRARIUM_NO_PULL:-0}" == 1 ]]; then
    [[ "$SOLVER_LOCAL" -eq 1 ]] || fail "${SOLVER_IMAGE_REPO}:${TARGET} is not on this host (CASTRARIUM_NO_PULL is set)."
  elif [[ "$SOLVER_LOCAL" -eq 0 ]]; then
    docker manifest inspect "${SOLVER_IMAGE_REPO}:${TARGET}" >/dev/null 2>&1 || fail "${SOLVER_IMAGE_REPO}:${TARGET} does not exist (yet). Nothing was changed."
  fi
  if [[ "$SOLVER_LOCAL" -eq 0 ]]; then
    FREE_GB="$(docker_root_free_gb)"
    info "Locksmith (the Cloudflare solver) is part of Castrarium: its image is about 3.5 GB; ${FREE_GB:-?} GB are free where Docker keeps images."
    if [[ "${CASTRARIUM_SKIP_DISK_CHECK:-0}" != 1 && -n "$FREE_GB" ]] && (( FREE_GB < SOLVER_NEED_GB )); then
      fail "Not enough free disk space for the Locksmith image: ${SOLVER_NEED_GB} GB are needed, ${FREE_GB} GB are free. Free some space (docker system prune removes unused images), or CASTRARIUM_SKIP_DISK_CHECK=1 to try anyway. Nothing was changed."
    fi
  fi
fi

# --- 2. back up the database -------------------------------------------------------
mkdir -p backups
STAMP="$(date +%Y%m%d-%H%M%S)"
BACKUP="backups/castrarium-${STAMP}-v${CURRENT}.dump"
SIZE="$(docker compose exec -T postgres psql -U "$DB_USER" -d "$DB_NAME" -tAc "SELECT pg_database_size('${DB_NAME}')" 2>/dev/null | tr -dc '0-9' || true)"
FREE="$(df -Pk backups | awk 'NR==2{print $4*1024}')"
if [[ -n "$SIZE" && -n "$FREE" ]] && (( FREE < SIZE )); then
  fail "Not enough free space for a backup here (database ${SIZE} bytes, free ${FREE} bytes in $(pwd)/backups). Nothing was changed."
fi
info "Backing up the database to ${BACKUP} ..."
if ! docker compose exec -T postgres pg_dump -U "$DB_USER" -d "$DB_NAME" -Fc > "${BACKUP}.partial"; then
  rm -f "${BACKUP}.partial"; fail "The database backup failed. Nothing was changed."
fi
[[ -s "${BACKUP}.partial" ]] || { rm -f "${BACKUP}.partial"; fail "The database backup is empty. Nothing was changed."; }
docker compose exec -T postgres pg_restore -l < "${BACKUP}.partial" >/dev/null 2>&1 \
  || { rm -f "${BACKUP}.partial"; fail "The database backup cannot be read back. Nothing was changed."; }
mv "${BACKUP}.partial" "$BACKUP"; chmod 600 "$BACKUP"
ok "Backup written ($(du -h "$BACKUP" | cut -f1))"

# --- 3. the new compose file and the version ---------------------------------------
info "Fetching the compose file of the release ..."
curl -fsSL "${REPO_RAW}/docker-compose.yml" -o docker-compose.yml.new || { rm -f docker-compose.yml.new; fail "Could not download docker-compose.yml from ${REPO_RAW}. Nothing was changed (the backup is kept)."; }
# The package pins its own release as the default tag; this upgrade names the version it checked above.
sed -i "s/CASTRARIUM_VERSION:-[^}]*}/CASTRARIUM_VERSION:-${TARGET}}/g" docker-compose.yml.new
compose_is_sane docker-compose.yml.new || { rm -f docker-compose.yml.new; fail "The downloaded docker-compose.yml is not valid. Nothing was changed (the backup is kept)."; }

PREV_ENV_SET=0; PREV_ENV_VALUE=""
if env_has CASTRARIUM_VERSION; then PREV_ENV_SET=1; PREV_ENV_VALUE="$(env_get CASTRARIUM_VERSION)"; fi
cp -p docker-compose.yml docker-compose.yml.previous
# keep the owner and mode the app relies on (it reads this folder from inside its container)
chown --reference=docker-compose.yml docker-compose.yml.new 2>/dev/null || true
chmod --reference=docker-compose.yml docker-compose.yml.new 2>/dev/null || true
mv docker-compose.yml.new docker-compose.yml
# From v0.0.5 the compose file has the downloaders (a profile that stays off until Settings > Downloaders starts it, so this
# upgrade neither pulls nor starts them). Their folders must exist and belong to the app before the app is recreated, or
# Docker would create them as root and the app could not write qBittorrent's config.
APPDATA_DIR="$(env_get CASTRARIUM_APPDATA 2>/dev/null || true)"; APPDATA_DIR="${APPDATA_DIR:-$(pwd)/appdata}"
HOST_DIR="$(env_get CASTRARIUM_HOST_DIR 2>/dev/null || true)"; HOST_DIR="${HOST_DIR:-$(pwd)}"
mkdir -p "${APPDATA_DIR}/qbittorrent" "${APPDATA_DIR}/gluetun" "${HOST_DIR}/data/downloads" 2>/dev/null || true
chown "${APP_UID}:${APP_UID}" "${APPDATA_DIR}/qbittorrent" "${HOST_DIR}/data/downloads" 2>/dev/null || true
[[ "$PREV_ENV_SET" -eq 1 ]] && env_set CASTRARIUM_VERSION "$TARGET"

rollback() {
  warn "Going back to ${CURRENT} ..."
  cp -p docker-compose.yml.previous docker-compose.yml
  [[ "$PREV_ENV_SET" -eq 1 ]] && env_set CASTRARIUM_VERSION "$PREV_ENV_VALUE"
  docker compose up -d >/dev/null 2>&1 || true
  if wait_healthy; then ok "${CURRENT} is running again."; else warn "${CURRENT} is not healthy either: docker compose logs --tail 50 ${APP}"; fi
  echo
  echo "  The database backup is kept: ${BACKUP}"
  echo "  If ${CURRENT} will not run against the database (a migration of ${TARGET} changed it), restore the backup:"
  echo "    ./upgrade.sh --restore ${BACKUP}"
}

# --- 4. pull and recreate ----------------------------------------------------------
if [[ "${CASTRARIUM_NO_PULL:-0}" != 1 ]]; then
  info "Pulling the ${TARGET} images ..."
  docker compose pull || { warn "Pulling failed."; rollback; exit 1; }
fi
info "Recreating what changed ..."
docker compose up -d || { warn "docker compose up failed."; rollback; exit 1; }

# --- 5. wait for healthy ----------------------------------------------------------
info "Waiting for ${APP} to become healthy (up to ${WAIT} seconds; migrations run now) ..."
if wait_healthy && [[ "$(running_version)" == "$TARGET" ]]; then
  ok "Castrarium ${TARGET} is running and healthy."
  if [[ "$NEW_HAS_SOLVER" -eq 1 ]]; then
    SOLVER_STATE=""
    for _ in $(seq 1 20); do
      SOLVER_STATE="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' castrarium-solver 2>/dev/null || true)"
      [[ "$SOLVER_STATE" == "healthy" ]] && break
      sleep 3
    done
    if [[ "$SOLVER_STATE" == "healthy" ]]; then ok "Locksmith (the Cloudflare solver) is running."; else warn "Locksmith has not reported healthy yet (state: ${SOLVER_STATE:-unknown}). Castrarium works without it; only sites behind a Cloudflare check need it. Check: docker compose logs solver"; fi
  fi
  echo
  echo "  Before:  ${CURRENT}"
  echo "  Backup:  ${BACKUP}  (kept; delete old backups yourself when you no longer need them)"
  echo "  Back:    cp docker-compose.yml.previous docker-compose.yml && docker compose up -d   (and ./upgrade.sh --restore <backup> if the database must go back too)"
  exit 0
fi

# --- 6. not healthy: roll back -----------------------------------------------------
warn "${TARGET} did not become healthy. Its last log lines:"
docker compose logs --tail 25 "$APP" 2>&1 | sed 's/^/    /' || true
rollback
exit 1
