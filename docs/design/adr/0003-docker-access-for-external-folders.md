# ADR 0003: the app reaches Docker through a socket proxy to map External Folders

| | |
|---|---|
| Status | Accepted (built in PR #18; made opt-in in the source-tree compose by PR #41; the release package still has it always on, see below) |
| Date | 2026-12-31 |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |

## Context

The library needs folders that live outside the container: a NAS share mounted on the host, or a media folder on the
host's disk. A container can only see a host folder if it is bind-mounted when the container is created, so adding a
folder from the Settings page means recreating the app container with a new mount.

## Decision

An admin adds an **External Folder** (a name and a host path) in Settings. The app records it, writes a
`docker-compose.override.yml` into the project folder, and recreates itself with `docker compose up -d --no-deps
castrarium`. To do that the app image contains the Docker CLI and the compose plugin, the project folder is mounted
at `/workspace`, and a **socket-proxy** service (`tecnativa/docker-socket-proxy`) is the only service that mounts the
Docker socket. The app talks to the proxy over an internal network that only the two of them join.

**Opt-in (PR #41).** In the source-tree compose the proxy, the socket network, `DOCKER_HOST`, `COMPOSE_PROJECT_DIR`, the read-write `/workspace` mount and the `/hostfs` browse mounts are in a separate file, `docker-compose.folders.yml`. A plain `docker compose up -d` gives the app no Docker access. To use Settings > Folders, start with both files (`docker compose -f docker-compose.yml -f docker-compose.folders.yml up -d`) and set `CASTRARIUM_HOST_DIR`. When that file is in the project folder the app names it in its own recreate command (order: base, folders, override); without it the Folders page says "the socket proxy is off" and shows the command. `/data` stays mounted in the base file. **The release package (`release/docker-compose.yml`) was not split: it still has all of this always on.**

## What this exposes (as built, commit `960b791`)

Read this as the plain worst case.

- **Where it is on.** In the source-tree compose it is on only when `docker-compose.folders.yml` is used. In the release package it is on in every install: the proxy is there and `/workspace` is mounted whether or not anyone uses External Folders. The CLI is in the image either way; its calls run only when an admin adds, changes or removes an External Folder.
- **The proxy lets the app create and start containers.** It enables containers, images, networks, volumes, auth and
  `POST`; exec, build, swarm and secrets are off. That is enough to start a privileged container with host bind mounts,
  which is root on the host. The compose file says so itself. The `:ro` on the socket mount only makes the socket file
  read-only; it does not limit what the Docker API will do.
- **A Manage Settings admin cannot ask for that through the interface.** The app builds every `docker` command itself.
  The admin supplies only a mount name (lower-case letters, digits, `-` and `_`) and a host path. The helper
  container is the app's own image, not privileged, with only `/workspace` mounted. So the route to the host is a
  separate flaw in the app (remote code execution or server-side request forgery) that reaches the proxy; this
  feature is what makes such a flaw serious.
- **An admin can mount almost any host folder read-write into the app.** The host path is checked for shape (absolute,
  no `..`, no `:`, quotes, backslashes or control characters; `/` is refused) but there is no allow-list and no
  read-only option. `/etc` or `/root` is accepted. The app runs as uid 65532, so file permissions limit what it can
  then read or write.
- **The app can write its own project folder.** `/workspace` is read-write and holds `.env` (database password, and the
  secret key if set) and `docker-compose.yml`. The code writes only the override file, but a compromised app could
  rewrite either.
- The proxy image is pinned to an exact digest (changed in PR #24; it was `latest` when this ADR was first written). Updating it is a deliberate edit.
- The app image is now Alpine with a shell and a package manager, no longer distroless.

What limits it: the proxy is not published to the host and is on an internal network that has no route out; the app
container keeps `read_only`, all capabilities dropped and `no-new-privileges`; the External Folders page and routes
need `MANAGE_SETTINGS`; every change is written to the log with the user's id; browsing the host shows folder names
only (see the [feature design](../features/folders-and-movies.md#9-security)).

## Consequences

- Adding a folder is one click, with no manual compose editing.
- The app restarts itself after every add, change or removal.
- Anyone who can reach an app flaw, or who holds Manage Settings, is trusted far more than before. Give Manage Settings
  to as few people as possible.
- A source-tree install that does not use External Folders no longer carries the exposure. A release-package install still does (until its compose file is split the same way).

## Alternatives considered

- **Edit the compose file by hand** and restart yourself. No Docker access in the app at all. Not chosen because the
  feature then needs a shell on the host for every folder.
- **Turn the proxy and the mounts on only when asked.** Done for the source-tree compose (a second compose file, PR #41), not yet for the release package. A compose profile was the other option; a separate file was chosen so the base file has no Docker mounts at all.
- **A narrower proxy** (for example only the calls compose needs). Not attempted.
- **Run the helper on the host** (a small agent outside Docker). Not built.
