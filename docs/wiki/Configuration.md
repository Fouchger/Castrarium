# Configuration

Castrarium is configured with environment variables, normally in the `.env` file next to `docker-compose.yml`.
The file `.env.example` lists every variable with its default and is the authority for names and defaults.

## Settings worth knowing

| Variable | Meaning |
|---|---|
| `CASTRARIUM_APPDATA` | Host folder that holds every container's settings and data. |
| `CASTRARIUM_TRUST_PROXY=true` | Believe `X-Forwarded-For`. Set this only behind a reverse proxy you control. It drives the per-IP sign-in limits. |
| `CASTRARIUM_TMDB_API_KEY` | TMDB key for the sign-in background pictures. A temporary shared key is used when this is not set. |

Everything else in `.env.example` can stay at its default for a normal install. Developers: the [configuration reference](../design/reference/configuration.md) lists every setting and its default.
