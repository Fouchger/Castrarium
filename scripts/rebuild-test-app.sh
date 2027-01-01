#!/usr/bin/env bash
#
# Developers: rebuild only the Castrarium app of a running test stack from a folder, and keep everything else.
#
#   scripts/rebuild-test-app.sh [FOLDER]        FOLDER is a checkout or worktree (default: the folder this script is in)
#   scripts/rebuild-test-app.sh --dry-run ...   say what would happen and change nothing
#
# It runs, from FOLDER:   CASTRARIUM_HOST_DIR=<FOLDER> docker compose -p castrarium up -d --build --no-deps castrarium
# so Postgres, Redis, the socket proxy and every data folder keep running and keep their data. Only the app container
# is built again and recreated. It never runs `down`, never removes a volume or a folder.
#
# The shared test stack has been rebuilt from the wrong folder before (an old branch, a worktree that was later
# removed), so the script says which folder the running app came from and which folder it is now built from, and
# refuses a folder that has no docker-compose.yml and Dockerfile.
#
# Settings through the environment:
#   CASTRARIUM_PROJECT  the compose project (default castrarium)
#   CASTRARIUM_APPDATA, CASTRARIUM_PORT, ...  are taken from the running app container when you have not set them

set -euo pipefail

info() { printf '==> %s\n' "$1"; }
ok()   { printf '  ok  %s\n' "$1"; }
fail() { printf 'FAIL  %s\n' "$1" >&2; exit 1; }

DRY=0
ARGS=()
for a in "$@"; do
  case "$a" in
    --dry-run) DRY=1 ;;
    -h|--help) sed -n '3,20p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    -*) fail "Unknown option '$a'." ;;
    *) ARGS+=("$a") ;;
  esac
done
[[ ${#ARGS[@]} -le 1 ]] || fail "One folder at most."

PROJECT="${CASTRARIUM_PROJECT:-castrarium}"
FOLDER="${ARGS[0]:-$(cd "$(dirname "$0")/.." && pwd)}"
[[ -d "$FOLDER" ]] || fail "No such folder: ${FOLDER}"
FOLDER="$(cd "$FOLDER" && pwd)"
[[ -f "$FOLDER/docker-compose.yml" && -f "$FOLDER/Dockerfile" ]] || fail "${FOLDER} has no docker-compose.yml and Dockerfile: it is not a Castrarium checkout."
command -v docker >/dev/null 2>&1 || fail "docker is not on the PATH."
docker compose version >/dev/null 2>&1 || fail "The 'docker compose' plugin is not available."

# The path as Docker sees it. On Windows (Git Bash) that is D:/folder, not /d/folder.
HOST_DIR="$FOLDER"
if pwd -W >/dev/null 2>&1; then HOST_DIR="$(cd "$FOLDER" && pwd -W)"; fi

APP="$(docker compose -p "$PROJECT" ps -a -q castrarium 2>/dev/null | head -1 || true)"
mount_src() { docker inspect -f '{{range .Mounts}}{{if eq .Destination "/workspace"}}{{.Source}}{{end}}{{end}}' "$1" 2>/dev/null || true; }
env_of()    { docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$1" 2>/dev/null | sed -n "s/^$2=//p" | head -1; }

BEFORE=""
if [[ -n "$APP" ]]; then
  BEFORE="$(mount_src "$APP")"
  # Settings the stack was started with stay the same unless you set them now.
  for v in CASTRARIUM_APPDATA CASTRARIUM_PORT CASTRARIUM_HOSTFS_MNT CASTRARIUM_HOSTFS_SRV; do
    if [[ -z "${!v:-}" ]]; then
      val="$(env_of "$APP" "$v")"
      [[ -n "$val" ]] && export "$v=$val"
    fi
  done
else
  echo "  (no app container in the project '${PROJECT}' yet: this starts one; the database and Redis must already run or are created)"
fi

echo "  Project:           ${PROJECT}"
echo "  App built from:    ${BEFORE:-none}"
echo "  Will be built from: ${HOST_DIR}"
[[ -n "$BEFORE" && "${BEFORE%/}" != "${HOST_DIR%/}" ]] && echo "  NOTE: this is a different folder from the one the running app came from."

export CASTRARIUM_HOST_DIR="$HOST_DIR"
cd "$FOLDER"
if [[ "$DRY" -eq 1 ]]; then
  echo "  Would run: docker compose -p ${PROJECT} up -d --build --no-deps castrarium   (nothing else is touched)"
  exit 0
fi

info "Building and recreating the app only ..."
docker compose -p "$PROJECT" up -d --build --no-deps castrarium

info "Waiting for the app to become healthy (up to 2 minutes) ..."
APP="$(docker compose -p "$PROJECT" ps -a -q castrarium | head -1)"
ST=""
for _ in $(seq 1 60); do
  ST="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$APP" 2>/dev/null || true)"
  [[ "$ST" == "healthy" ]] && break
  sleep 2
done
[[ "$ST" == "healthy" ]] || fail "The app did not become healthy (state: ${ST:-unknown}): docker compose -p ${PROJECT} logs --tail 50 castrarium"
ok "Healthy. The app now runs from: $(mount_src "$APP")"
