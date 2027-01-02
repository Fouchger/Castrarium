# Configuration

Castrarium is configured with environment variables, normally in the `.env` file next to `docker-compose.yml`.
The file `.env.example` lists the main settings. The table below and the [configuration reference](../design/reference/configuration.md) cover the rest, with their defaults.

## Settings worth knowing

| Variable | Meaning |
|---|---|
| `CASTRARIUM_APPDATA` | Host folder that holds every container's settings and data. |
| `CASTRARIUM_PORT` | Host port Castrarium is published on. Default 6969. The installer can set it. |
| `CASTRARIUM_VERSION` | Image version to run. Default: the release you installed (for example `0.0.5`). The installer can set it. In the source tree's compose file it is the build name shown in outgoing requests (default `dev`). |
| `CASTRARIUM_UPDATE_CHECK=false` | Never look for a newer version of Castrarium (by default it asks github.com once a day and shows a notice to people who manage settings). The checkbox on System > About cannot turn it back on. |
| `CASTRARIUM_SOLVER_URL` | Where the Cloudflare helper (Locksmith) is. The default, `http://solver:6970`, is already set in the compose file, so you normally do nothing. Set it empty to turn the helper off for indexers. |
| `CASTRARIUM_TRUST_PROXY=true` | Believe `X-Forwarded-For`. Set this only behind a reverse proxy you control. It drives the per-IP sign-in limits. |
| `CASTRARIUM_TMDB_API_KEY` | TMDB key for Discover, title pages and the sign-in pictures. A temporary shared key is used when this is not set; get your own free key from TMDB and set it. |
| `CASTRARIUM_SECRET_KEY` | Optional. The key that encrypts the media-server tokens Castrarium stores (base64 of 32 random bytes). When it is not set, Castrarium creates one for you. |
| `CASTRARIUM_HOST_DIR` | Needed for External Folders. The Castrarium folder (the one with `docker-compose.yml` and `.env`) as the Docker host sees it, an absolute path such as `/srv/castrarium` or `D:/castrarium`. It must be writable by the app (user id 65532). See [Folders](Folders.md). |
| `CASTRARIUM_HOSTFS_MNT`, `CASTRARIUM_HOSTFS_SRV` | Linux only, optional. Set to `/mnt` and `/srv` so the folder picker can browse those host folders. Leave them unset on Windows and macOS. |

## Back up the secret key

Castrarium stores media-server tokens and API keys encrypted. If you do not set `CASTRARIUM_SECRET_KEY`, it creates a
key file called `secret.key` in `${CASTRARIUM_APPDATA}/castrarium`. **Back it up with your data.** Without the key,
the stored tokens cannot be read and everyone has to reconnect the media server.

Everything else in `.env.example` can stay at its default for a normal install. Developers: the
[configuration reference](../design/reference/configuration.md) lists every setting and its default.

## What Castrarium contacts

Besides your media server and TMDB, the Castrarium server asks Rotten Tomatoes (through Algolia) and `api.radarr.video`
for film and series scores, and `flagcdn.com` for country flag pictures, when someone opens a title page. These
are optional: if your server cannot reach them, the scores and flags are left out. Your browser never contacts those hosts.

If you use [Music](Music.md), the Castrarium server also asks MusicBrainz (`musicbrainz.org`) for artist and album details (set `CASTRARIUM_MUSICBRAINZ_URL` to use a mirror instead). For album covers the server asks the Cover Art Archive (`coverartarchive.org`, which forwards to archive.org) once per cover and keeps the picture. Your **browser** never contacts these hosts. Without them you just see grey tiles.
The [configuration reference](../design/reference/configuration.md#outbound-connections) lists the hosts.
