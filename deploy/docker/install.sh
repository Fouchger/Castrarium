#!/usr/bin/env bash
# Castrarium one-line installer.
#
#   sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/deploy/docker/install.sh)"
#
# Updates the host, installs Docker + prerequisites, clones/updates this repo
# into /castrarium, sets up appdata/appbackup, walks through .env via
# whiptail, and offers a menu for day-to-day docker compose management.
# Targets Debian/Ubuntu (apt) — the WSL dev host and the Proxmox LXC prod
# host are both this, so the same script covers both.
set -euo pipefail

CASTRARIUM_DIR="${CASTRARIUM_DIR:-/castrarium}"
CASTRARIUM_REPO="${CASTRARIUM_REPO:-https://github.com/Fouchger/Castrarium.git}"
CASTRARIUM_BRANCH="${CASTRARIUM_BRANCH:-main}"

log() { echo "==> $*"; }
die() { echo "ERROR: $*" >&2; exit 1; }

require_root() {
	[[ ${EUID} -eq 0 ]] || die "Run as root, e.g.: sudo bash -c \"\$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/deploy/docker/install.sh)\""
}

require_apt() {
	command -v apt-get >/dev/null 2>&1 || die "Unsupported OS: this installer supports Debian/Ubuntu (apt) only."
}

update_system() {
	log "Updating system packages..."
	apt-get update -y
	apt-get upgrade -y
}

install_prereqs() {
	log "Installing prerequisites (curl, git, whiptail)..."
	apt-get install -y curl git ca-certificates gnupg whiptail
}

install_docker() {
	if command -v docker >/dev/null 2>&1; then
		log "Docker already installed, skipping."
	else
		log "Installing Docker..."
		curl -fsSL https://get.docker.com | sh
	fi

	if [[ -n "${SUDO_USER:-}" ]] && ! id -nG "${SUDO_USER}" | grep -qw docker; then
		usermod -aG docker "${SUDO_USER}"
		log "Added ${SUDO_USER} to the docker group (log out/in for it to take effect)."
	fi
}

clone_or_update_repo() {
	if [[ -d "${CASTRARIUM_DIR}/.git" ]]; then
		log "Castrarium already present at ${CASTRARIUM_DIR}, pulling latest ${CASTRARIUM_BRANCH}..."
		git -C "${CASTRARIUM_DIR}" pull --ff-only origin "${CASTRARIUM_BRANCH}"
	else
		log "Cloning Castrarium into ${CASTRARIUM_DIR}..."
		mkdir -p "$(dirname "${CASTRARIUM_DIR}")"
		git clone --branch "${CASTRARIUM_BRANCH}" "${CASTRARIUM_REPO}" "${CASTRARIUM_DIR}"
	fi
}

ensure_data_dirs() {
	log "Ensuring appdata/appbackup directories exist..."
	mkdir -p "${CASTRARIUM_DIR}/appdata/postgres" "${CASTRARIUM_DIR}/appdata/redis" "${CASTRARIUM_DIR}/appbackup"
}

# Reads KEY=VALUE pairs from .env.example and offers to edit each one via a
# whiptail inputbox, writing the result into .env. Falls back to copying
# .env.example verbatim when whiptail or a terminal isn't available.
configure_env() {
	local env_file="${CASTRARIUM_DIR}/.env"
	local example_file="${CASTRARIUM_DIR}/.env.example"

	[[ -f "${env_file}" ]] || cp "${example_file}" "${env_file}"

	if ! command -v whiptail >/dev/null 2>&1 || [[ ! -t 0 ]]; then
		log ".env created from defaults at ${env_file}; edit it manually if needed."
		return
	fi

	whiptail --title "Castrarium setup" --yesno "Walk through .env settings now?" 10 60 || return 0

	local key current value
	while IFS='=' read -r key current <&3; do
		[[ -z "${key}" || "${key}" == \#* ]] && continue
		value=$(whiptail --title "Castrarium .env" --inputbox "${key}" 10 70 "${current}" 3>&1 1>&2 2>&3) || continue
		set_env_var "${env_file}" "${key}" "${value}"
	done 3< "${example_file}"
}

set_env_var() {
	local file=$1 key=$2 value=$3
	if grep -q "^${key}=" "${file}"; then
		sed -i "s|^${key}=.*|${key}=${value}|" "${file}"
	else
		echo "${key}=${value}" >>"${file}"
	fi
}

bring_stack_up() {
	(cd "${CASTRARIUM_DIR}" && docker compose up -d --build)
}

scale_workers() {
	local n
	n=$(whiptail --title "Scale workers" --inputbox "Number of worker replicas" 10 60 2 3>&1 1>&2 2>&3) || return 0
	(cd "${CASTRARIUM_DIR}" && docker compose up -d --scale worker="${n}")
}

update_and_rebuild() {
	(cd "${CASTRARIUM_DIR}" && git pull --ff-only && docker compose up -d --build)
}

docker_menu() {
	if ! command -v whiptail >/dev/null 2>&1 || [[ ! -t 0 ]]; then
		log "No interactive terminal; starting the stack directly."
		bring_stack_up
		return
	fi

	local choice
	while true; do
		choice=$(whiptail --title "Castrarium" --menu "Choose an action" 20 72 8 \
			up "Start/upgrade the stack (docker compose up -d --build)" \
			down "Stop the stack" \
			status "Show container status" \
			logs "Tail logs (Ctrl+C to return to this menu)" \
			scale "Scale worker replicas" \
			update "Pull latest code and rebuild" \
			backup "Run a backup now" \
			exit "Exit" \
			3>&1 1>&2 2>&3) || break

		case "${choice}" in
		up) bring_stack_up ;;
		down) (cd "${CASTRARIUM_DIR}" && docker compose down) ;;
		status) (cd "${CASTRARIUM_DIR}" && docker compose ps) ;;
		logs) (cd "${CASTRARIUM_DIR}" && docker compose logs -f --tail=100) ;;
		scale) scale_workers ;;
		update) update_and_rebuild ;;
		backup) (cd "${CASTRARIUM_DIR}" && bash scripts/backup.sh) ;;
		exit) break ;;
		esac
	done
}

main() {
	require_root
	require_apt
	update_system
	install_prereqs
	install_docker
	clone_or_update_repo
	ensure_data_dirs
	configure_env
	docker_menu
	log "Done. Castrarium is set up at ${CASTRARIUM_DIR}."
}

main "$@"
