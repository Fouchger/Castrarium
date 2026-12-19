# Castrarium — Agent & Contributor Guide

Castrarium is a single unified application rewriting the functionality of several existing
*arr-ecosystem projects into one Go backend with a React frontend:

- **Seerr** — request/discovery UI (MIT)
- **Sonarr**, **Radarr**, **Prowlarr**, **Lidarr** — TV, movie, indexer management, and music
  automation (GPL-3.0)
- **Readarr** — book automation feature/UX reference only; **officially retired upstream**, no
  maintained engine left to port (GPL-3.0)
- **rreading-glasses** — Castrarium's actual books-metadata reference, since Readarr's own
  metadata service is dead (GPL-3.0, Go)
- **Bazarr** — subtitle management (GPL-3.0)
- **autobrr** — release/announce automation (GPL-2.0-or-later)
- **Byparr** — anti-bot/Cloudflare bypass for indexers (GPL-3.0)
- **qBittorrent**, **Gluetun** — download client + VPN sidecar; Castrarium only runs their
  official Docker images and integrates via their published APIs, never ports their source

## Phase roadmap

| Phase | Covers |
|---|---|
| 1 | General project work (scope, stack, scaffold, governance) |
| 2 | Basis & Users (Seerr) — app shell, Dashboard, unified Settings + System, auth/users |
| 3 | Search & Request (Seerr) |
| 4 | Indexers (Prowlarr + Byparr) |
| 5 | Downloaders (qBittorrent + Gluetun) |
| 6 | Movies (Radarr) |
| 7 | Series (Sonarr) |
| 8 | Music (Lidarr) |
| 9 | Books (rreading-glasses for metadata; Readarr as UX reference only) |
| 10 | Subtitles (Bazarr) |
| 11 | autobrr (release automation) |

Each phase gets a GitHub Milestone and parent tracking issue per the pattern in
[`CONTRIBUTING.md`](CONTRIBUTING.md), created when that phase actually starts, not speculatively.

**Settings, System, and the download Activity/Queue are unified app-wide**, not repeated per
domain the way the source *arr apps each have their own — scaffolded in Phase 2 (Settings,
System) and Phase 5 (Activity/Queue), with Phases 6-9 (Movies/Series/Music/Books) each
contributing their own subsections into those shared pages rather than building separate ones.
See the wiki's [Pages and Sub-Pages](https://github.com/Fouchger/Castrarium/wiki/Pages-and-Subpages)
page for the full site map.

## License and porting policy

Castrarium is licensed **GPL-3.0** (see `LICENSE`). All source projects above (except
qBittorrent/Gluetun, which are never ported from) are license-compatible for porting into this
codebase:

- GPL-3.0 projects (Sonarr, Radarr, Prowlarr, Lidarr, Readarr, Bazarr, Byparr, rreading-glasses)
  port directly.
- autobrr is "GPL-2.0, or at your option, any later version" — compatible upward into GPL-3.0.
- Seerr is MIT, which is permissive and folds into a GPL-3.0 work without issue.

Porting and translating code from these projects is **allowed**, subject to:

1. **Per-file attribution.** Any file that is a port, translation, or close derivative of
   upstream code carries a header comment naming the source project, file, and license.
2. **Provenance ledger.** Each source project gets a `THIRD_PARTY_LICENSES/<project>/NOTICE.md`
   recording what was ported from it and under what license.
3. **Copyleft obligations are inherited.** The combined work stays GPL-3.0; don't relicense
   ported GPL code into something more permissive.

qBittorrent and Gluetun (referenced by autobrr/Prowlarr-adjacent workflows) are **excluded from
porting** — Castrarium only runs their official Docker images and talks to their published APIs,
never copies their source.

## Stack

- **Backend:** Go, single binary (`cmd/castrarium`) that runs as `-role=api`, `-role=worker`, or
  `-role=all`. PostgreSQL is the primary datastore; Redis backs the job queue (asynq) and
  caching. Worker processes scale horizontally — multiple containers can run the same image
  against one Redis instance.
- **Frontend:** React + TypeScript (Vite), in `web/`.
- **Everything runs in Docker** (`docker-compose.yml`): Postgres, Redis, the API container, one
  or more worker containers, and the frontend dev/build container. Use the latest stable image
  / tool versions unless a specific version is requested.

## Versioning

No versioning policy has been set for this restart yet — don't assume semver conventions from
any prior Castrarium effort. Ask before cutting a release or tag.

## Git workflow

See [`CONTRIBUTING.md`](CONTRIBUTING.md) for the full workflow. In short:

- **Branches:** development happens on `dev`, in its own worktree/branch per feature, merged in
  via PR and cleaned up afterward. `main` only moves forward via releases. Both `main` and `dev`
  are branch-protected on GitHub — no direct pushes, everything goes through a PR.
- **PRs:** opened and merged under the `Fouchger` account; commits inside may have multiple
  authors/co-authors, including AI agents.
- **Issues and the Project board:** as features are built, open a GitHub issue for the work and
  keep the repo's [Project board](https://github.com/users/Fouchger/projects/11) current — the
  board *is* the project plan, not a secondary artifact.
- **Issue/commit linkage:** every issue must be linked to the commit that closes it (e.g.
  `Closes #12` in the commit message) before it is closed. One commit may close multiple issues.
  Never close an issue with no linked commit.
- **Wiki:** keep the repo's [GitHub wiki](https://github.com/Fouchger/Castrarium/wiki) up to date
  as the project progresses — updating it is part of finishing a feature, not an afterthought.

## Working agreements

- Don't invent build/test commands — verify them (`go build ./...`, `go vet ./...`, `npm run
  build` in `web/`) before claiming work passes.
- Single owner per task; hand off explicitly rather than leaving work half-done.
- Scoped commits, with acceptance evidence (what was run, what passed) before closing work.
- Server-side authorization, parameterized queries, timeouts, and idempotent background jobs are
  required, not optional, for anything touching the database or an external service (download
  clients, indexers, notification targets).
