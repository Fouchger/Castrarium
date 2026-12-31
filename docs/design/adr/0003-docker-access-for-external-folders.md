# ADR 0003: the app reaches Docker through a socket proxy to map External Folders

| | |
|---|---|
| Status | Accepted. Records what was built in PR #18. On 2026-12-31 the owner decided there is no opt-in: the proxy and the project-folder mount stay on in every install ([#102](https://github.com/Fouchger/Castrarium/issues/102), closed as not planned) |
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

## What this exposes (as built, commit `9972843`)

Read this as the plain worst case.

- **Every install has it.** The proxy has no compose profile, the CLI is in the image, and `/workspace` is mounted
  whether or not anyone uses External Folders. Only the CLI calls are conditional: they run when an admin adds,
  changes or removes an External Folder.
- **The proxy lets the app create and start containers.** It enables containers, images, networks, volumes and
  `POST`; exec, build, swarm, secrets and the registry-login endpoint (`AUTH`, removed in #145 because Castrarium never logs in to a registry) are off. That is enough to start a privileged container with host bind mounts,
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
container keeps `read_only`, all capabilities dropped and `no-new-privileges`, and since #145 so does the proxy container (`read_only` with `tmpfs` on `/run` and `/tmp`, `cap_drop: [ALL]`, `no-new-privileges`; it still runs as root to read the socket, but with no capability that gives it nothing else to do); the External Folders page and routes
need `MANAGE_SETTINGS`; every change is written to the log with the user's id; browsing the host shows folder names
only (see the [feature design](../features/folders-and-movies.md#9-security)).

## Consequences

- Adding a folder is one click, with no manual compose editing.
- The app restarts itself after every add, change or removal.
- Anyone who can reach an app flaw, or who holds Manage Settings, is trusted far more than before. Give Manage Settings
  to as few people as possible.
- Installs that do not use External Folders still carry the exposure. The owner has accepted this: folders are always mounted, and making the proxy and mounts opt-in was tried (#41), rolled back (#43) and not planned again.

## Alternatives considered

- **Edit the compose file by hand** and restart yourself. No Docker access in the app at all. Not chosen because the
  feature then needs a shell on the host for every folder.
- **Turn the proxy and the mounts on only with a compose profile or an environment switch.** This would remove the
  exposure from installs that do not need it. Rejected by the owner. It was tried (#41) and rolled back (#43); the proxy and the mounts are on in every install and stay so ([#102](https://github.com/Fouchger/Castrarium/issues/102)).
- **A narrower proxy** (for example only the calls compose needs). Not attempted.
- **Run the helper on the host** (a small agent outside Docker). Not built.
