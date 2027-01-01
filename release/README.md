# Castrarium: published package

This branch holds only what you need to **run** Castrarium. There is no source code here: development happens
on the `dev` branch and in feature branches. Do not commit to this branch directly. It is updated only when a
release is approved by the administrator.

## What you need

- A 64-bit machine with **4 GB of RAM or more** (Locksmith runs a real browser and takes about 2 GB), 2 CPU cores, and **10 GB of free disk** (the images are about 5 GB, Locksmith's alone about 3.5 GB). Docker Engine with the Compose plugin **2.20 or newer**.
- Locksmith gets 1 GB of shared memory (`shm_size`); its data folder is `appdata/solver`.
- The app starts without waiting for Locksmith. If Locksmith is stopped or still starting, the library, requests and Torznab indexers work; only sites behind a Cloudflare check say the solver is not available.

## Quick install (Linux)

```bash
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/install.sh)"
```

Works on Debian/Ubuntu hosts, VMs and Proxmox LXC containers (an LXC needs `nesting=1` and, if unprivileged,
`keyctl=1`: `pct set <id> --features nesting=1,keyctl=1`). It installs Docker if needed, writes `docker-compose.yml`
and `.env` into `~/castrarium` (change it with `CASTRARIUM_DIR`), pulls the published images and starts the stack
at `http://<host>:6969`. An existing `.env` keeps its values when it is re-run.

## Upgrade

```bash
cd ~/castrarium && sudo ./upgrade.sh
```

Upgrades in place and keeps your data, settings and `.env`: it backs up the database into `backups/` first, pulls the
new images, recreates only what changed, waits for the app to report healthy and, if it does not, goes back to the
version you had. `./upgrade.sh --check` only reports the versions; `--version 0.4.1` picks a version;
`./upgrade.sh --restore backups/<file>` puts a backup back.
See [Production Deployment](https://github.com/Fouchger/Castrarium/wiki/Production-Deployment) for what this does,
manual/advanced setup, environment variables, backups and upgrading (there is no built-in HTTPS or reverse proxy yet).

## Mounting a NAS for the library Folders (optional)

If your movies live on a network share rather than local disk, `scripts/setup-shared-drive.sh` is an optional helper
that mounts an SMB/CIFS share on the host so it can be registered under
[Settings > Folders](https://github.com/Fouchger/Castrarium/wiki/Folders):

```bash
sudo ./scripts/setup-shared-drive.sh
```

Not run by `install.sh`, and not needed if your movies already live under the install directory's `data/` folder.
In an unprivileged LXC, mount the share on the Proxmox host and pass the folder in with `pct set <id> -mp0 ...`.

## Run by hand (any OS)

```powershell
Copy-Item .env.example .env      # then edit CASTRARIUM_APPDATA, CASTRARIUM_HOST_DIR and the passwords
docker compose up -d
```

The app is at http://localhost:6969. Every container keeps its data in `${CASTRARIUM_APPDATA}/<application>`.
Pin a release with `CASTRARIUM_VERSION=<tag>` in `.env` (default: the release this package was built for). Locksmith (the Cloudflare solver sidecar) is part of the stack and starts with it; no flag is needed, and Castrarium keeps working while it is down. Mapping folders in Settings > Folders needs `CASTRARIUM_HOST_DIR` (the
absolute path of this folder) and a folder the app (uid 65532) can write to. On Windows, Docker cannot see mapped
network drives (`X:`): use a Linux host for a NAS library.

## First account

```powershell
'a-long-password' | docker exec -i castrarium /castrarium user create-owner you@example.com
```
