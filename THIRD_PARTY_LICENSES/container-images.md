# Container images

What `docker-compose.yml` (and the published `release/` package built from it) runs, and under what licence. Checked
2027-01-01. Licences of images Castrarium does not build come from the upstream project's own page (named below); the
images themselves carry no licence file or label, so this was **not** checked inside the images. Re-check when an image
or its tag changes.

## Shipped by Castrarium (built from this repository)

| Image | Built from | Licence of Castrarium's part | Base |
|---|---|---|---|
| `ghcr.io/fouchger/castrarium` | `Dockerfile` | GPL-3.0 (`LICENSE`), with the Go packages in [go-modules.md](go-modules.md) | `gcr.io/distroless/static-debian12:nonroot` (distroless is Apache-2.0; the image also holds Debian's base files under their own licences, not listed here) |
| `ghcr.io/fouchger/castrarium-solver` | `solver/Dockerfile` | GPL-3.0 (Locksmith, `solver/app`), plus the packages and the Camoucat browser build it installs, listed with their licences in [locksmith/NOTICE.md](locksmith/NOTICE.md). Camoucat is MPL-2.0 and unmodified; the image is large (the browser is about 1.5 GB) | `python:3.12-slim-bookworm` (Python's licence and Debian's base files; not listed here) |

## Pulled by the user's Docker from the upstream registry, started by Castrarium's compose file

Castrarium does not copy, modify or redistribute these. It starts them as separate containers and talks to them over
the network, so they are not part of a combined work with Castrarium's code.

| Image | Used for | Licence (per upstream) | Source of that statement |
|---|---|---|---|
| `tecnativa/docker-socket-proxy` (pinned by digest) | limits what Castrarium may ask the Docker socket | Apache-2.0 for the project. It is an HAProxy image; HAProxy's own licence was **not checked** | github.com/tecnativa/docker-socket-proxy (LICENSE.txt) |
| `postgres:19-alpine` | the database | PostgreSQL License (BSD/MIT-like) | postgresql.org/about/licence |
| `redis:8-alpine` | sessions and caches | Redis 8.x: RSALv2, SSPLv1 or AGPLv3, at the user's option (Castrarium uses the **AGPLv3** option, see below). 7.4 to 7.8 were RSALv2 or SSPLv1; 7.2 and earlier BSD-3-Clause. Confirmed against Redis's `LICENSE.txt` and README on 2027-01-01 | github.com/redis/redis (`LICENSE.txt`, `README.md`), redis.io/legal/licenses |
| `qmcgaw/gluetun` (the downloaders profile; off until started in Settings > Downloaders) | the VPN container the downloader's traffic goes through | MIT | github.com/qdm12/gluetun (`LICENSE`), read 2027-01-02 |
| `lscr.io/linuxserver/qbittorrent` (the downloaders profile; off until started in Settings > Downloaders) | the torrent client, run behind gluetun | The image's packaging (linuxserver.io) is GPL-3.0. qBittorrent itself: source GPL-2.0-or-later, binary distribution GPL-3.0-or-later, both with an exception for linking OpenSSL. Not modified | github.com/linuxserver/docker-qbittorrent (`LICENSE`), github.com/qbittorrent/qBittorrent (`COPYING`), read 2027-01-02 |

## Redis 8: the licence option in use

**Decision (Fouchger, issue #177):** Castrarium uses Redis 8 as an unmodified, separate container under the **AGPL-3.0** option of its tri-licence (RSALv2, SSPLv1, AGPLv3).

- **What Redis says.** Redis's `LICENSE.txt` and its licences page (redis.io/legal/licenses, both read 2027-01-01) say that from Redis 8.0 the software is under your choice of RSALv2, SSPLv1 or AGPLv3, that 7.2 and earlier remain BSD-3-Clause, and the README says the same (7.4 to 7.8 are RSALv2 or SSPLv1 only). The licences page calls AGPLv3 OSI-approved open source and says SSPLv1 is not an open source licence. The choice is the user's, so using one option does not need the others.
- **What Castrarium does.** `docker-compose.yml` and `release/docker-compose.yml` only reference the official `redis:8-alpine` image, and the user's Docker pulls it. Castrarium does not modify Redis, does not link it (the app talks to it over the network with the normal client protocol), does not rebuild it and does not redistribute it: no Castrarium image or release package contains Redis.
- **Why AGPL-3.0.** It is the only one of the three that is an open-source licence in the usual sense (SSPLv1 is not approved by the Open Source Initiative, and RSALv2 is source-available and restricts offering the software as a managed service), and Castrarium is itself open source under GPL-3.0. Fouchger's decision is the source of the choice; this reasoning is the project's record of it.
- **What would change the answer.** Decide again, and update this page, if Castrarium (1) modifies Redis, (2) builds or publishes its own image that contains Redis, or bundles Redis into the `castrarium` image, (3) links or embeds Redis code, or (4) moves the compose tag to a release without an AGPL option (7.4 to 7.8 are RSALv2 or SSPLv1 only) or to one that is not Redis. Running the official image unchanged, as now, is the case this decision covers.

This page records a project decision and what was read; it is not legal advice.

## Not shipped: the test stack

`docker-compose.test.yml` (Jellyfin, Emby, Seerr, Radarr, Sonarr) is for developers testing against real servers. It is
not part of a release and is not listed in `release/`. Those images are not redistributed by Castrarium.

## Regenerating

There is no generator for this page: it is short and the licences change rarely. Re-read it whenever an `image:` line
in `docker-compose.yml` or `release/docker-compose.yml` changes, and at every release. The Go list is generated, see
[go-modules.md](go-modules.md) and `scripts/licence-report.sh`.
