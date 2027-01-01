# /setup test suite (Tester)

Repeatable checks for the first-run wizard. Run against the build under test and note the git hash
(`docker inspect castrarium --format '{{.Created}}'`; the image has no embedded hash yet).

| Script | Needs | What it covers |
|---|---|---|
| `api-anon.sh [BASE]` | bash, curl | page + assets served, anonymous requests refused, security headers. Read only. Exit code = failures. |
| `ui-step1-2.js` | fresh first-run instance, browser | step 1 server choice, step 2 Jellyfin/Emby form validation and error handling, Plex pane, back buttons |
| `ui-step3-plex.js` | signed in, mid-wizard on Plex step 3 | Plex form validation, SSL prefix, accessibility checks. Never saves. |

UI scripts are one async function that returns `{passed, failed, failures}`. Paste one into the browser
console on the /setup page (or run it with the browser tool's `javascript_exec`).

## Fresh first-run instance (does not touch the shared :6969 stack)

```bash
docker exec castrarium-postgres psql -U castrarium -d postgres -c "CREATE DATABASE castrarium_setuptest"
docker volume create castrarium-setuptest-config
docker run --rm --user 0 -v castrarium-setuptest-config:/c --entrypoint chown redis:8-alpine 65532:65532 /c
docker run -d --name castrarium-setuptest --network castrarium -p 127.0.0.1:6979:6969 \
  -v castrarium-setuptest-config:/config --tmpfs /tmp -e HOME=/tmp \
  -e "CASTRARIUM_DATABASE_URL=postgres://castrarium:castrarium@postgres:5432/castrarium_setuptest?sslmode=disable" \
  -e CASTRARIUM_REDIS_URL=redis://redis:6379/5 -e CASTRARIUM_SOLVER_URL=http://solver:6970 castrarium-castrarium:latest
# browse http://setuptest.localhost:6979/setup   (the .localhost name keeps cookies apart from :6969)
# reset: docker rm -f castrarium-setuptest; docker volume rm castrarium-setuptest-config;
#        docker exec castrarium-postgres psql -U castrarium -d postgres -c "DROP DATABASE castrarium_setuptest"
```

Windows Git Bash: `export MSYS_NO_PATHCONV=1` first.

## Known gaps (need a media server with a test admin)
Jellyfin/Emby sign-in success, library sync, manual scan, Finish Setup (the wizard has three steps). Plex sign-in needs a person.
