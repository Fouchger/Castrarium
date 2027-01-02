# Production deployment

How to run Castrarium on a server you keep. For a quick try-out on your own computer, see [Installation](Installation.md).

## What you need

- A Linux host: Debian or Ubuntu on bare metal, a virtual machine, or a Proxmox container (LXC).
- Root access (the installer is run with `sudo`).
- **At least 4 GB of RAM, 2 CPU cores and 10 GB of free disk.** Castrarium comes with **Locksmith**, a helper that passes Cloudflare browser checks for indexers. It runs a real browser (about 2 GB of memory) and its image is about 3.5 GB, so the images are 5 to 6 GB in all. The installer tells you the size and stops before downloading if the disk where Docker keeps its images is too small (`CASTRARIUM_SKIP_DISK_CHECK=1` in the environment skips that check).
- **Docker Compose 2.20 or newer** (the installer checks and says what to do).
- A host that can reach `ghcr.io` (the images) and, for the installer, `raw.githubusercontent.com` and `get.docker.com`.

The installer does **not** support Windows or macOS. On those, use [Installation](Installation.md) and run Docker
Compose by hand. Docker Desktop on Windows cannot see mapped network drives (such as `X:`), so a library on a NAS needs a
Linux host.

## One-line install

```bash
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/install.sh)"
```

The script reaches the `main` branch only when a release is approved and merged. Releases 0.0.1 to 0.0.5 have been published, so `latest`
(0.0.5), `0.0.5`, `0.0.4`, `0.0.3`, `0.0.2` and `0.0.1` images exist. To try the newest development build instead, run the installer with `CASTRARIUM_VERSION=dev`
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
| `CASTRARIUM_VERSION` | the release the downloaded compose file names (for example `0.0.5`), or what this install already uses | The image version to run. `latest`, `0.0.5`, `0.0.3`, `0.0.2` and `0.0.1` exist now; `dev` is the newest development build |
| `CASTRARIUM_PORT` | `6969`, or what this install already uses | The port Castrarium is published on |
| `CASTRARIUM_REPO_RAW` | the `main` branch of the Castrarium repository | Where to download `docker-compose.yml` and `.env.example` from, to test against a branch |

### Upgrading

**Upgrading from 0.0.4 to 0.0.5: one manual step before you press Start on Settings > Downloaders.** The Tester found on a live upgrade that the upgrade leaves `appdata/qbittorrent` owned by root and does not create `appdata/gluetun` or `data/downloads`, so **Start** fails with "cannot create qBittorrent's settings folder ... permission denied" ([#573](https://github.com/Fouchger/Castrarium/issues/573), fix planned for 0.0.6). In the install folder, run once (65532 is the user the app runs as by default):

```bash
mkdir -p appdata/qbittorrent appdata/gluetun data/downloads && sudo chown -R 65532:65532 appdata/qbittorrent data/downloads
```

Fresh installs are not affected: the installer creates and owns these folders.

**Locksmith starts with Castrarium.** It is part of the stack: `docker compose up -d` starts it, and it is upgraded with the rest. Castrarium does not wait for it, so if Locksmith is still starting, stopped or broken, the library, requests and Torznab indexers still work; only sites behind a Cloudflare check say that the solver is not available. If you are upgrading from 0.0.3, which has no Locksmith, the upgrade adds it and downloads about 3.5 GB.

**You are told when a new version is out.** People who can manage settings see a banner under the header, "Castrarium 0.0.4 is available (you run 0.0.3)", with the command to run and a link to the release notes. **Dismiss** hides it until the next version comes out (on that browser only). **System > About** shows the version you run with a badge (**Up to Date**, **Out of Date** or **Version Check Disabled**), the number of titles and requests Castrarium knows, where its data lives, the time zone, the newest version and when it was last checked, and has **Check now**, a checkbox to stop looking and links for support. People who manage settings also see a badge at the bottom of the sidebar: grey, with the version, while you are up to date; yellow with an arrow and the words "Out of Date" when a newer release exists. It opens System. Castrarium looks once a day, with one request to github.com that sends only your version number and nothing about you. Turn it off with that checkbox, or for everyone with `CASTRARIUM_UPDATE_CHECK=false` in `.env`. Development builds never show it. The banner has an **Upgrade** button (see below) and names the script as the alternative. For a few minutes after a release is announced the banner can appear slightly before the script or button can offer that version; wait and try again. Tested with a faked release, **not against a real GitHub answer yet**.

Use the upgrade script in the install folder:

```bash
cd ~/castrarium && sudo ./upgrade.sh
```

It keeps your data, your settings and your `.env`. In order, it:

1. works out which version you run and which is the newest release, and checks that the new version is available;
2. **backs up the database** into the `backups` folder and checks the backup can be read (if this fails, it stops; it never deletes a backup);
3. downloads the new `docker-compose.yml` (keeping the old one as `docker-compose.yml.previous`) and changes only the `CASTRARIUM_VERSION` line in `.env` if you already have one;
4. pulls the new images and restarts only what changed (the database keeps running);
5. waits up to 3 minutes for Castrarium to report healthy;
6. **if it does not, goes back to the version you had** and tells you where the backup is.

Other options:

| Command | What it does |
|---|---|
| `./upgrade.sh --check` | Only says which version runs and which is newest. It exits with code 10 when an upgrade is available |
| `./upgrade.sh --version 0.0.3` | Goes to (or back to) that version |
| `./upgrade.sh --restore backups/<file>` | Puts a backup back. **This replaces the database: anything saved since the backup is lost**, so it asks first |
| `./upgrade.sh --yes` | Does not ask for confirmation |

If the new version will not start and the script rolled back, your data is left as it was. If the old version will not run against it either, use `--restore` with the backup the script named.

**Coming from 0.0.3.** 0.0.3 does not have `upgrade.sh`, so run the installer again once (the command at the top of this page); it keeps your data and `.env`, adds `upgrade.sh`, and brings Locksmith into the stack. See the [release notes](Release-Notes.md).

**Good to know.** The script is installed next to `docker-compose.yml` by the installer, and it is included in releases built after it was added, so an older install may not have it yet: run the installer once to get it. The folders you mapped in Settings > Folders (`docker-compose.override.yml`) are not touched. It has been tested on a throw-away Docker setup with fake releases, but **not against a real published release yet**.

**The Upgrade button.** Next to the notice there is an **Upgrade** button (people who can manage settings). It shows what will happen, and then does the same steps as the script: it backs up the database into `backups/`, pulls the new version (Locksmith too), restarts Castrarium only and waits for it to be healthy. If it does not come up, it goes back to your old version on its own. The page reconnects by itself and shows the steps and the result; the steps are also saved in `backups/upgrade-status.json`. The button refuses, and tells you why and what to do, when: your version is not older than the newest, the new version needs a different Postgres major version, there is too little disk space for the backup, another upgrade is running, or your install is not set up for it (then use `./upgrade.sh`). It cannot be made to install a version you choose: it reads the newest release itself. The script stays available as the fallback, and is the one to use to pick a version or to restore a backup. Tried on a throw-away Docker setup with fake releases (an upgrade, a rolled-back failure and the refusals), **not against a real published release yet**.

Running the installer again also still works as an upgrade: it keeps your `.env` and only recreates what changed. By hand, `docker compose pull` only refreshes the version your compose file names (or the one set as `CASTRARIUM_VERSION` in `.env`):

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
| 6970 | The Cloudflare helper (Locksmith), which starts with the rest of Castrarium. Castrarium talks to it on its own private network; this published port is only for you | Only the host itself (it is published on `127.0.0.1`, because it has no login) |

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
