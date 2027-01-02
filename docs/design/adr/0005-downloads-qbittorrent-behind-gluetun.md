# ADR 0005: Downloads go to qBittorrent behind gluetun, and a finished download is copied into the library

| | |
|---|---|
| Status | Accepted |
| Date | 2027-01-02 |
| Issues | [#141](https://github.com/Fouchger/Castrarium/issues/141), [#135](https://github.com/Fouchger/Castrarium/issues/135) |

## Context

Castrarium searches indexers and keeps libraries, but downloads nothing. The downloader had to be chosen, kept safe (a torrent
client that leaks the host's address is a risk), made easy to set up, and joined to the libraries without breaking the files
that other people seed.

## Decision

1. **qBittorrent runs behind gluetun** in an opt-in compose profile, `downloaders`. qBittorrent uses gluetun's network
   (`network_mode: service:gluetun`), so if the VPN is down it has **no route at all**. The Web UI is published on `127.0.0.1`
   only.
2. **Setup is a page, before anything runs.** Settings > Downloaders takes the user's own VPN details, writes qBittorrent's
   config, and starts, stops, restarts and pulls the containers through the socket proxy (ADR 0003). VPN secrets are sealed in
   the database and passed to compose in its environment, **never written to `.env` or a file**, and never sent back to the
   browser.
3. **A new permission, Manage Downloads**, gates the setup page and grabbing. It is separate from Manage Settings.
4. **Castrarium touches only its own torrents**, marked with the tag `castrarium`.
5. **Torrents only** for v0.0.5. Usenet clients are a later issue.
6. **Import copies.** A finished download is **copied** to the library, renamed with the Naming settings. It is **not
   hardlinked and not moved**: the source stays in the downloads folder and keeps seeding.
7. The qBittorrent **categories** follow the Sonarr, Radarr and Lidarr convention (`radarr-download`, `radarr-complete`, and so
   on) and the user can change them. They are names inside qBittorrent; Castrarium never connects to those programs
   ([ADR 0004](0004-never-connect-to-radarr-sonarr-seerr.md)).
8. A private tracker gets **its own categories** (`torrentleech_radarr-download`, `torrentleech_radarr-complete` and so on, following Castrarium V1; a grab from that tracker uses them), created only when its indexer is configured.

## Consequences

- The app needs the socket proxy and `CASTRARIUM_HOST_DIR` to start the containers; without them the page says so and the rest
  of Castrarium works.
- `gluetun` needs `NET_ADMIN` and `/dev/net/tun`. That is the price of a VPN container, and it stays inside the opt-in profile.
- Copying uses disk twice for a seeded file. It was chosen so that seeding is never interrupted.
- The import ([#138](https://github.com/Fouchger/Castrarium/issues/138), built in PR #522) copies movies and series; music is not imported yet.

Details: [The download pipeline](../features/downloads.md).
