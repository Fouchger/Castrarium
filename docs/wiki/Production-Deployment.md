# Production deployment

How to run Castrarium on a server you keep. For a quick try-out on your own computer, see [Installation](Installation.md).

## What you need

- A Linux host: Debian or Ubuntu on bare metal, a virtual machine, or a Proxmox container (LXC).
- Root access (the installer is run with `sudo`).
- A host that can reach `ghcr.io` (the images) and, for the installer, `raw.githubusercontent.com` and `get.docker.com`.

The installer does **not** support Windows or macOS. On those, use [Installation](Installation.md) and run Docker
Compose by hand. Docker Desktop on Windows cannot see mapped network drives (such as `X:`), so a library on a NAS needs a
Linux host.

## One-line install

```bash
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/install.sh)"
```

The script reaches the `main` branch only when a release is approved and merged. Releases 0.0.1, 0.0.2 and 0.0.3 have been published, so `latest`
(0.0.3), `0.0.3`, `0.0.2` and `0.0.1` images exist. To try the newest development build instead, run the installer with `CASTRARIUM_VERSION=dev`
(and `CASTRARIUM_REPO_RAW` pointing at a branch that holds the files, see below). How a release is made is in the
[developer notes](../design/architecture/release-process.md).

What it does, in order:

1. Checks that it is running as root on Linux, and warns up front if it is inside a Proxmox container (see below).
2. Installs Docker with Docker's own convenience script if Docker is missing.
3. Creates the install folder (`~/castrarium` of the person who ran `sudo`, or `/root/castrarium` when run as root) with
   `appdata/`, `data/` and `scripts/` inside it.
4. Downloads `docker-compose.yml` and, on a first install, `.env`. A new `.env` gets a **random database password** when the database folder (`appdata/postgres`) is still empty. If your `.env` still has the published default password (`castrarium`), for example from an older install or one filled in by hand, the installer prints a warning. It cannot change the password for you, because the database already holds it: set `POSTGRES_PASSWORD` and the same password inside `CASTRARIUM_DATABASE_URL` yourself (as in [Install](Installation.md), step 2). Postgres and Redis only listen on `127.0.0.1`.
5. Sets the file permissions (below), pulls the images, starts Castrarium and waits up to two minutes for it to report
   healthy.
6. Prints the address, where the files are, and how to see the logs.

Then open the address it prints and finish the setup screen straight away: see [Create the first account](First-Account.md).
Do this before the port can be reached from anywhere you do not trust.

### Settings you can pass to the installer

Put them before `bash`, for example `sudo CASTRARIUM_PORT=8080 bash -c "..."`.

| Variable | Default | Meaning |
|---|---|---|
| `CASTRARIUM_DIR` | `~/castrarium` | Where to install. Must be an absolute path |
| `CASTRARIUM_VERSION` | the release the downloaded compose file names (for example `0.0.3`), or what this install already uses | The image version to run. `latest`, `0.0.3`, `0.0.2` and `0.0.1` exist now; `dev` is the newest development build |
| `CASTRARIUM_PORT` | `6969`, or what this install already uses | The port Castrarium is published on |
| `CASTRARIUM_REPO_RAW` | the `main` branch of the Castrarium repository | Where to download `docker-compose.yml` and `.env.example` from, to test against a branch |

### Upgrading

Run the installer again. It keeps your `.env` and only recreates what changed. Only `CASTRARIUM_HOST_DIR` is refreshed
each time; every other setting is written only if it is missing, so a value you changed stays. Running the installer is the way to move to a newer release, because it downloads the new `docker-compose.yml`. By hand, `docker compose pull` only refreshes the version your compose file names (or the one set as `CASTRARIUM_VERSION` in `.env`):

```bash
cd ~/castrarium && docker compose pull && docker compose up -d
```

## What the installer puts on the host

| Item | Detail |
|---|---|
| Install folder | Writable by the app (user id 65532) through its group, because the app writes `docker-compose.override.yml` there when you map a folder in [Folders](Folders.md) |
| `.env` | Readable only by its owner and that group. It holds the database password |
| `appdata/` | One sub-folder per service (`castrarium`, `postgres`, `redis`, `solver`). `appdata/castrarium` is owned by the app |
| `data/` | The library. Each folder you map in [Folders](Folders.md) appears under it inside the app |
| `scripts/setup-shared-drive.sh` | The optional NAS helper, downloaded but **never run** by the installer |

Settings the installer writes to `.env`: `CASTRARIUM_HOST_DIR` (the install folder), `CASTRARIUM_APPDATA`,
`COMPOSE_PROJECT_NAME=castrarium`, `CASTRARIUM_HOSTFS_MNT=/mnt` and `CASTRARIUM_HOSTFS_SRV=/srv`. `CASTRARIUM_PORT` and
`CASTRARIUM_VERSION` are written only if you passed them. See [Configuration](Configuration.md).

## Ports

| Port | What | Reachable from |
|---|---|---|
| 6969 (or `CASTRARIUM_PORT`) | Castrarium | Anywhere that can reach the host |
| 6971 | PostgreSQL | The host itself only (`127.0.0.1`) |
| 6972 | Redis | The host itself only (`127.0.0.1`) |
| 6970 | The Cloudflare helper (Locksmith), only if you start it with `docker compose --profile solver up -d`. Castrarium does not use it yet | Only the host itself (it is published on `127.0.0.1`, because it has no login) |

Castrarium itself speaks plain HTTP. There is no built-in HTTPS or reverse proxy yet (it is on the to-do list), so put it
behind one you control if it will be reachable from outside, and set `CASTRARIUM_TRUST_PROXY=true` only then (see
[Configuration](Configuration.md)).

## Docker access

The published install includes the same Docker helper (a "socket proxy") as the development one, because
[Folders](Folders.md) needs it. Read [Before you turn this on](Folders.md#before-you-turn-this-on-it-gives-castrarium-access-to-docker)
before you expose Castrarium to the internet. The helper image is pinned to an exact version.

## Proxmox containers (LXC)

The installer detects an LXC container and reminds you of these.

- Docker needs **nesting** on the container, and **keyctl** as well if it is unprivileged. On the Proxmox host:
  `pct set <id> --features nesting=1,keyctl=1`, then restart the container.
- An **unprivileged** container cannot mount SMB/CIFS shares itself. Either mount the NAS on the Proxmox host and pass the
  folder in, for example `pct set <id> -mp0 /mnt/pve/<nas>/movies,mp=/mnt/movies`, or use a privileged container. Then
  map the folder under `/mnt` in [Folders](Folders.md).

## Backups

Everything Castrarium keeps is under the install folder: `appdata/` (the database, Redis, and the app's settings) and
`.env`. Back that folder up (`appdata/castrarium/covers` holds downloaded album covers and can be rebuilt, so it may be left out). Stopping Castrarium first (`docker compose stop`) gives a consistent copy of the database.
Keep `appdata/castrarium/secret.key` too: without it the stored media-server tokens cannot be read (see
[Configuration](Configuration.md#back-up-the-secret-key)). Your movie files are in whatever folders you mapped, not in the install
folder, so back those up separately.

## Problems

- **Pulling fails with "denied" or "unauthorized":** the image is not public yet, or you need to sign in to `ghcr.io`.
- **Docker cannot start the containers inside an LXC:** the nesting setting above is missing.
- **Not healthy after two minutes:** `docker compose -f ~/castrarium/docker-compose.yml logs -f castrarium`.
- **Folders says it is unavailable:** see the reason it shows; `CASTRARIUM_HOST_DIR` must be the install folder's real path.
