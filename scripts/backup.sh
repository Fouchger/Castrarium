#!/usr/bin/env bash
# Backs up Castrarium's persistent data into /castrarium/appbackup (or
# ./appbackup when run from a non-/castrarium checkout). Run from the repo
# root on either the WSL dev host or the Proxmox LXC prod host; both are
# plain Linux, so the same script works unchanged on both.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

timestamp="$(date +%Y%m%d-%H%M%S)"
dest="appbackup/${timestamp}"
mkdir -p "${dest}"

echo "Backing up Postgres..."
docker compose exec -T postgres pg_dump -U castrarium castrarium | gzip > "${dest}/postgres.sql.gz"

echo "Backing up Redis (RDB snapshot)..."
docker compose exec -T redis redis-cli SAVE
docker compose cp redis:/data/dump.rdb "${dest}/redis-dump.rdb"

echo "Backing up appdata..."
tar -czf "${dest}/appdata.tar.gz" appdata

echo "Backup written to ${dest}"
