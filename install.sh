#!/usr/bin/env bash
#
# Castrarium — one-line Linux installer (Debian/Ubuntu, Proxmox LXC or VM, bare metal).
#
#   sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/install.sh)"
#
# Installs Docker (if it isn't already present), downloads the production docker-compose.yml, pulls the published
# images from GHCR, and starts the stack. Locksmith, the Cloudflare solver, is part of the
# stack (about 3.5 GB more to download, a browser inside: plan for 4 GB of RAM and 10 GB of free disk in all). No source checkout or build step is needed on the target host.
# Modelled on the installer of Castrarium V1 (Fouchger/Castrarium_V1, branch V1_20261228).
#
# Safe to re-run: an existing .env keeps its values (only the paths the app depends on are refreshed), and
# `docker compose up -d` only recreates what actually changed. To upgrade an installed stack use ./upgrade.sh in the
# install folder: it backs up the database first and rolls back if the new version does not become healthy.
#
# Override defaults via environment variables, e.g.:
#   sudo CASTRARIUM_VERSION=0.1.0 bash -c "$(curl -fsSL .../install.sh)"
#
#   CASTRARIUM_DIR       Where to install (default: ~/castrarium of the user who ran sudo, or /root/castrarium)
#   CASTRARIUM_VERSION   Image tag to run (default: latest, or what the install already uses)
#   CASTRARIUM_PORT      Host port to publish (default: 6969, or what the install already uses)
#   CASTRARIUM_REPO_RAW  Where to fetch docker-compose.yml/.env.example from (default: this repo's main branch),
#                        for testing against an unmerged branch.
#
# Mapping extra host folders (a NAS, separate drives) isn't an install-time option: do it after first sign-in in
# Settings > Folders, where you get immediate feedback if a path is wrong. To mount a NAS on this host first,
# run scripts/setup-shared-drive.sh from the install folder (it is downloaded here, but never run for you).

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
APP_UID=65532   # the user the app runs as inside its container

# Resolve the invoking user's home even under sudo (where $HOME is often root's), so the default install folder
# lands somewhere the person who ran this can browse without sudo. Logged in as root (usual in an LXC): /root.
if [[ -n "${SUDO_USER:-}" && "${SUDO_USER}" != "root" ]]; then
  REAL_USER="$SUDO_USER"
  REAL_HOME="$(getent passwd "$SUDO_USER" | cut -d: -f6)"
else
  REAL_USER="root"
  REAL_HOME="${HOME:-/root}"
fi
INSTALL_DIR="${CASTRARIUM_DIR:-${REAL_HOME}/castrarium}"
[[ "$INSTALL_DIR" == /* ]] || fail "CASTRARIUM_DIR must be an absolute path (got '${INSTALL_DIR}')."

echo "Castrarium installer"
echo "====================="

# --- Preflight -----------------------------------------------------------
[[ "${EUID:-$(id -u)}" -eq 0 ]] || fail "Run with sudo: sudo bash -c \"\$(curl -fsSL ${REPO_RAW}/install.sh)\""
command -v curl >/dev/null 2>&1 || fail "curl is required but not found. Install it (apt-get install -y curl) and re-run."
[[ "$(uname -s)" == "Linux" ]] || fail "This installer is for Linux. On Windows or macOS see the README (docker compose up -d)."

# A Proxmox LXC container needs nesting before Docker can run in it; without it containers fail to start with
# "permission denied" errors from runc. Say so up front rather than after a long pull.
VIRT="$(systemd-detect-virt 2>/dev/null || true)"
IN_LXC=0
if [[ "$VIRT" == "lxc" ]] || grep -qa 'container=lxc' /proc/1/environ 2>/dev/null; then
  IN_LXC=1
  info "Running inside an LXC container."
  warn "Docker in an LXC needs the container's Options > Features: nesting=1 (and keyctl=1 if it is unprivileged),"
  warn "set on the Proxmox host (pct set <id> --features nesting=1,keyctl=1) and the container restarted."
fi

# --- Docker --------------------------------------------------------------
if command -v docker >/dev/null 2>&1; then
  ok "Docker already installed ($(docker --version))"
else
  info "Docker not found: installing it with Docker's official convenience script ..."
  if curl -fsSL https://get.docker.com | sh; then
    ok "Docker installed"
  else
    fail "Docker install failed. Install Docker Engine manually (https://docs.docker.com/engine/install/) and re-run."
  fi
fi
systemctl enable --now docker >/dev/null 2>&1 || true

for _ in $(seq 1 15); do docker info >/dev/null 2>&1 && break; sleep 2; done
docker info >/dev/null 2>&1 || fail "The Docker daemon is not running. Check: systemctl status docker  (journalctl -u docker)"
docker compose version >/dev/null 2>&1 \
  || fail "The 'docker compose' plugin isn't available. See https://docs.docker.com/compose/install/linux/ and re-run."
ok "Docker Compose plugin present ($(docker compose version --short 2>/dev/null))"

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

# --- Install files ---------------------------------------------------------
mkdir -p "$INSTALL_DIR"
cd "$INSTALL_DIR"

# Each service keeps its data under its own appdata/<service> folder: visible on the host, not hidden in a
# Docker-managed volume. data/ is where the library is mounted (each folder you map becomes data/<name> in the app).
mkdir -p appdata/castrarium appdata/postgres appdata/redis appdata/solver appdata/qbittorrent appdata/gluetun data/.hostfs-empty data/downloads scripts

info "Downloading docker-compose.yml ..."
curl -fsSL "${REPO_RAW}/docker-compose.yml" -o docker-compose.yml.new
mv docker-compose.yml.new docker-compose.yml
chmod 644 docker-compose.yml
ok "Wrote ${INSTALL_DIR}/docker-compose.yml"

# upgrade.sh upgrades this install in place (database backup first, rollback if the new version is not healthy).
info "Downloading upgrade.sh ..."
if curl -fsSL "${REPO_RAW}/upgrade.sh" -o upgrade.sh.new; then
  mv upgrade.sh.new upgrade.sh; chmod 755 upgrade.sh
else
  rm -f upgrade.sh.new; warn "Could not download upgrade.sh (not needed to run Castrarium; re-running this installer also upgrades)."
fi

info "Downloading scripts/setup-shared-drive.sh (optional NAS helper, not run) ..."
if curl -fsSL "${REPO_RAW}/scripts/setup-shared-drive.sh" -o scripts/setup-shared-drive.sh.new; then
  mv scripts/setup-shared-drive.sh.new scripts/setup-shared-drive.sh; chmod 755 scripts/setup-shared-drive.sh
else
  rm -f scripts/setup-shared-drive.sh.new; warn "Could not download scripts/setup-shared-drive.sh (not needed to run Castrarium)."
fi

# .env holds the database password and optional keys: owner plus the app's group only.
umask 027
NEW_ENV=0
if [[ -f .env ]]; then
  warn "${INSTALL_DIR}/.env already exists: keeping its values"
else
  curl -fsSL "${REPO_RAW}/.env.example" -o .env
  NEW_ENV=1
  ok "Wrote default .env"
fi

# set_env KEY VALUE replaces or appends KEY. set_env_default KEY VALUE only appends when KEY is absent.
set_env() {
  if grep -q "^$1=" .env; then sed -i "s|^$1=.*|$1=$2|" .env; else printf '%s=%s\n' "$1" "$2" >> .env; fi
}
set_env_default() { grep -q "^$1=" .env || printf '%s=%s\n' "$1" "$2" >> .env; }

# A fresh install gets its own database password instead of the published default.
if [[ "$NEW_ENV" -eq 1 && -z "$(ls -A appdata/postgres 2>/dev/null)" ]]; then
  PGPASS="$(head -c 24 /dev/urandom | base64 | tr -d '/+=\n' | head -c 24)"
  set_env POSTGRES_PASSWORD "$PGPASS"
  set_env CASTRARIUM_DATABASE_URL "postgres://castrarium:${PGPASS}@postgres:5432/castrarium?sslmode=disable"
fi
# An existing install, or one filled in by hand, may still use the published default. It cannot be changed here
# (the database already holds that password), so say so.
if [[ "$(sed -n 's/^POSTGRES_PASSWORD=//p' .env | tail -1)" == "castrarium" ]]; then
  warn "The database password in ${INSTALL_DIR}/.env is still the published default (castrarium). Postgres and Redis only listen on 127.0.0.1, but change it: set POSTGRES_PASSWORD and the same password inside CASTRARIUM_DATABASE_URL, and run ALTER USER castrarium PASSWORD 'new' in the postgres container."
fi

# Settings the app depends on. HOST_DIR must be this folder's real path: the app recreates its own container
# from it when you map a folder (Settings > Folders), and it must stay correct across upgrades, so every run
# keeps it current. The rest are only set when absent, so a value you changed stays.
set_env CASTRARIUM_HOST_DIR "$INSTALL_DIR"
set_env_default CASTRARIUM_APPDATA "${INSTALL_DIR}/appdata"
set_env_default COMPOSE_PROJECT_NAME castrarium
set_env_default CASTRARIUM_HOSTFS_MNT /mnt
set_env_default CASTRARIUM_HOSTFS_SRV /srv
[[ -n "${CASTRARIUM_VERSION:-}" ]] && set_env CASTRARIUM_VERSION "$CASTRARIUM_VERSION"
[[ -n "${CASTRARIUM_PORT:-}" ]] && set_env CASTRARIUM_PORT "$CASTRARIUM_PORT"
PORT="$(sed -n 's/^CASTRARIUM_PORT=//p' .env | tail -1)"; PORT="${PORT:-6969}"
VERSION="$(sed -n 's/^CASTRARIUM_VERSION=//p' .env | tail -1)"; VERSION="${VERSION:-latest}"
ok "Settings in .env (image tag: ${VERSION}, port: ${PORT})"

# The app container runs as uid 65532 and must be able to write docker-compose.override.yml here and to read .env
# (the folder is mounted into it at /workspace), and to write its own data. Everything else stays with its owner.
chown "${REAL_USER}:${APP_UID}" "$INSTALL_DIR" .env docker-compose.yml
chmod 775 "$INSTALL_DIR"; chmod 640 .env
chown "${APP_UID}:${APP_UID}" appdata/castrarium
# The downloaders (Settings > Downloaders, off until started there): the app writes qBittorrent's config, qBittorrent (run as the
# same uid) writes the downloads, and gluetun keeps its own state in appdata/gluetun.
chown "${APP_UID}:${APP_UID}" appdata/qbittorrent data/downloads
[[ -f docker-compose.override.yml ]] && chown "${REAL_USER}:${APP_UID}" docker-compose.override.yml || true

# --- Start -----------------------------------------------------------------
# Locksmith is about 3.5 GB: say so before the pull, and stop here (nothing started yet) when the disk is too small.
SOLVER_PRESENT=0; docker image inspect "${SOLVER_IMAGE_REPO}:${VERSION}" >/dev/null 2>&1 && SOLVER_PRESENT=1
if [[ "$SOLVER_PRESENT" -eq 0 ]]; then
  NEED_GB=$((SOLVER_NEED_GB + 2))
  FREE_GB="$(docker_root_free_gb)"
  info "Castrarium includes Locksmith (the Cloudflare solver): the images are about ${NEED_GB} GB in all, ${FREE_GB:-?} GB are free where Docker keeps them."
  if [[ "${CASTRARIUM_SKIP_DISK_CHECK:-0}" != 1 && -n "$FREE_GB" ]] && (( FREE_GB < NEED_GB )); then
    fail "Not enough free disk space for the images: ${NEED_GB} GB are needed, ${FREE_GB} GB are free. Free some space (docker system prune removes unused images) and re-run, or CASTRARIUM_SKIP_DISK_CHECK=1 to try anyway. Nothing was started."
  fi
fi

info "Pulling the ${VERSION} images ..."
if ! docker compose pull; then
  fail "Pulling failed. If it says 'denied' or 'unauthorized', the image ghcr.io/fouchger/castrarium is not public yet (GitHub > Packages > Package settings > Change visibility), or sign in with: docker login ghcr.io"
fi

info "Starting Castrarium ..."
if ! docker compose up -d; then
  if [[ "$IN_LXC" -eq 1 ]]; then
    fail "Docker could not start the containers. In an LXC this is almost always the missing nesting feature: pct set <id> --features nesting=1,keyctl=1, restart the container and re-run."
  fi
  fail "docker compose up failed. Look at: docker compose -f ${INSTALL_DIR}/docker-compose.yml logs"
fi

info "Waiting for Castrarium to become healthy (up to 2 minutes) ..."
STATE=""
for _ in $(seq 1 60); do
  STATE="$(docker inspect -f '{{.State.Health.Status}}' castrarium 2>/dev/null || true)"
  [[ "$STATE" == "healthy" ]] && break
  sleep 2
done

# Locksmith takes longer (it starts a browser); it is not needed for the app to be healthy, so do not wait long.
SOLVER_STATE=""
for _ in $(seq 1 20); do
  SOLVER_STATE="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' castrarium-solver 2>/dev/null || true)"
  [[ "$SOLVER_STATE" == "healthy" ]] && break
  sleep 3
done

IP="$(hostname -I 2>/dev/null | awk '{print $1}')"
echo
if [[ "$STATE" == "healthy" ]]; then ok "Castrarium is running."; else warn "Castrarium has not reported healthy yet (state: ${STATE:-unknown}). Check the logs below."; fi
if [[ "$SOLVER_STATE" == "healthy" ]]; then ok "Locksmith (the Cloudflare solver) is running."; else warn "Locksmith has not reported healthy yet (state: ${SOLVER_STATE:-unknown}). Castrarium works without it; only sites behind a Cloudflare check need it. Check: docker compose logs solver"; fi
echo
echo "  URL:      http://${IP:-<this-host>}:${PORT}"
echo "  Files:    ${INSTALL_DIR}"
echo "  Logs:     docker compose -f ${INSTALL_DIR}/docker-compose.yml logs -f castrarium"
echo "  Solver:   Locksmith runs as castrarium-solver (docker compose -f ${INSTALL_DIR}/docker-compose.yml logs -f solver); the app works without it"
echo "  Upgrade:  cd ${INSTALL_DIR} && sudo ./upgrade.sh   (backs up the database first, rolls back if the new version is not healthy)"
echo
warn "The first run opens the Setup wizard: complete it now, before this port is reachable from anywhere you do not trust."
echo
echo "Library folders: open Settings > Folders, map a folder on this machine (for example /mnt/movies) and say what it holds."
echo "To mount a NAS on this machine first (SMB/CIFS):  sudo ${INSTALL_DIR}/scripts/setup-shared-drive.sh"
if [[ "$IN_LXC" -eq 1 ]]; then
  echo
  warn "LXC: an unprivileged container cannot mount SMB/CIFS itself. Either mount the NAS on the Proxmox host and pass the"
  warn "folder in (pct set <id> -mp0 /mnt/pve/<nas>/movies,mp=/mnt/movies), or use a privileged container. Folders under /mnt"
  warn "inside the container can then be mapped in Settings > Folders."
fi
echo "Full docs: https://github.com/Fouchger/Castrarium/wiki/Production-Deployment"
