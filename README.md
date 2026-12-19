# Castrarium

A single unified application rewriting the functionality of Seerr, Sonarr, Radarr, Prowlarr,
Lidarr, Readarr, Bazarr, autobrr, and Byparr into one Go backend with a React frontend. See
[`AGENTS.md`](AGENTS.md) for the license/porting policy, stack, and working agreements.

## Deployment layout

This repo is deployed by checking it out at `/castrarium` on the target host — both the WSL dev
host and the Proxmox LXC prod host are plain Linux, so the layout is identical on each:

```
/castrarium
├── appdata/            # container persistent data (bind-mounted; gitignored, structure only)
│   ├── postgres/
│   └── redis/
├── appbackup/           # timestamped backups from scripts/backup.sh (gitignored, structure only)
├── .env                 # copy of .env.example, host-specific secrets/overrides
├── docker-compose.yml
└── ...                  # rest of this repo (source, Dockerfiles, scripts/)
```

- **Dev:** WSL (Ubuntu or similar) + Docker Desktop (WSL2 backend). Clone to `/castrarium` inside
  the WSL distro, not the Windows filesystem, for proper bind-mount performance.
- **Prod:** a Proxmox LXC container. Clone to `/castrarium` inside the LXC.

`appdata/` and `appbackup/` only ship as empty directories (via `.gitkeep`) — the actual data
never goes in git. Run `scripts/backup.sh` from the repo root on either host to snapshot
Postgres, Redis, and `appdata/` into a timestamped folder under `appbackup/`.

## Development

Everything runs in Docker:

```powershell
docker compose up --build
```

This starts Postgres, Redis, the API (`:8080`), a scalable worker pool, and the frontend dev
server (`:5173`, proxying to the API).

Scale workers:

```powershell
docker compose up --scale worker=4 -d
```

### Without Docker

```powershell
cd web
npm install
npm run dev
```

```powershell
go run ./cmd/castrarium -role=all
```

Requires `DATABASE_URL` and `REDIS_ADDR` pointing at a running Postgres/Redis — copy
`.env.example` to `.env` and adjust as needed.
