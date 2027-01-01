# Container images

What `docker-compose.yml` (and the published `release/` package built from it) runs, and under what licence. Checked
2027-01-01. Licences of images Castrarium does not build come from the upstream project's own page (named below); the
images themselves carry no licence file or label, so this was **not** checked inside the images. Re-check when an image
or its tag changes.

## Shipped by Castrarium (built from this repository)

| Image | Built from | Licence of Castrarium's part | Base |
|---|---|---|---|
| `ghcr.io/fouchger/castrarium` | `Dockerfile` | GPL-3.0 (`LICENSE`), with the Go packages in [go-modules.md](go-modules.md) | `gcr.io/distroless/static-debian12:nonroot` (distroless is Apache-2.0; the image also holds Debian's base files under their own licences, not listed here) |
| `ghcr.io/fouchger/castrarium-solver` | `solver/Dockerfile` | GPL-3.0. Today a placeholder that only prints a line; it will hold Camoucat/Camouwolf/Camoucore code when ported (see their `NOTICE.md`) | `python:3.12-slim` (Python's licence and Debian's base files; not listed here) |

## Pulled by the user's Docker from the upstream registry, started by Castrarium's compose file

Castrarium does not copy, modify or redistribute these. It starts them as separate containers and talks to them over
the network, so they are not part of a combined work with Castrarium's code.

| Image | Used for | Licence (per upstream) | Source of that statement |
|---|---|---|---|
| `tecnativa/docker-socket-proxy` (pinned by digest) | limits what Castrarium may ask the Docker socket | Apache-2.0 for the project. It is an HAProxy image; HAProxy's own licence was **not checked** | github.com/tecnativa/docker-socket-proxy (LICENSE.txt) |
| `postgres:19-alpine` | the database | PostgreSQL License (BSD/MIT-like) | postgresql.org/about/licence |
| `redis:8-alpine` | sessions and caches | Redis 8.x: RSALv2, SSPLv1 or AGPLv3, at the user's option. 7.2 and earlier were BSD-3-Clause. **Not confirmed against `LICENSE.txt`**: the summary comes from Redis's README | github.com/redis/redis |

Redis is the one to watch: a user who only runs the container is fine under any of the three, but the terms differ
from the BSD-3-Clause Castrarium's earlier releases could assume. Castrarium uses only the normal client protocol.

## Not shipped: the test stack

`docker-compose.test.yml` (Jellyfin, Emby, Seerr, Radarr, Sonarr) is for developers testing against real servers. It is
not part of a release and is not listed in `release/`. Those images are not redistributed by Castrarium.

## Regenerating

There is no generator for this page: it is short and the licences change rarely. Re-read it whenever an `image:` line
in `docker-compose.yml` or `release/docker-compose.yml` changes, and at every release. The Go list is generated, see
[go-modules.md](go-modules.md) and `scripts/licence-report.sh`.
