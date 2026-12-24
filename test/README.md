# Castrarium test suite

End-to-end test scripts that exercise a **live, running instance** of
Castrarium — not unit tests, and not run by CI (there's no disposable
instance for CI to point them at yet). Run them by hand against a real
deployment before/after a change that might affect broad swaths of the
app, or periodically as a health check.

Test **scripts** here are committed. Test **evidence** (raw API responses,
screenshots, run summaries) is written to `test/evidence/`, which is
gitignored — never uploaded, kept only on the machine that ran the suite.

## Layout

```
test/
  api/
    lib.sh              shared curl helpers, evidence capture, pass/fail counters
    run_all.sh           entry point — sources lib.sh + every module, runs them in order
    modules/
      00_health.sh        unauthenticated endpoints
      01_users.sh         Users & Permissions
      02_discover.sh      Discover, TMDB proxy endpoints, Watchlist
      03_requests_blocklist.sh
      04_indexers.sh
      05_downloaders.sh   Gluetun/qBittorrent, Docker management
      06_movies.sh        the Movies module end to end
      07_settings.sh      every Settings tab
  ui/
    specs/                Playwright specs mirroring the same feature areas
    playwright.config.ts
  evidence/               gitignored — created on each run, never committed
```

## Running the API suite

Requires `bash` and `curl` (no `jq`/Python dependency — JSON is parsed with
`grep`, which is enough for the flat shapes these endpoints return).

```bash
export CASTRARIUM_BASE_URL=http://192.168.30.102:5056   # no trailing slash
export CASTRARIUM_API_KEY=...                            # Settings > General > API Key
./test/api/run_all.sh
```

Exits non-zero if anything failed. Each run writes its evidence to a fresh,
timestamped `test/evidence/api-<timestamp>/` directory: every request's
response body, a `results.tsv` (status, method, path, expected vs. actual),
and a `summary.txt`.

### What's safe vs. opt-in

Every test module creates its own throwaway data (a test user, a disabled
test indexer, a test movie, a test request/blocklist entry) and deletes it
again before finishing — run it as many times as you like against a real
instance. The one exception that can't be fully undone: adding a Root
Folder for `/data` if none exists yet (needed before any movie can be
added at all) is **kept**, not deleted, since removing the only registered
root folder would break the Movies module for real use afterward. Delete
it yourself from Settings > Root Folders if you don't want it.

A few actions are real enough to warrant an opt-in flag rather than always
running:

```bash
RUN_DESTRUCTIVE_TESTS=true ./test/api/run_all.sh
```

This additionally: restarts the Gluetun and qBittorrent containers, runs
Settings > Docker's "Update All" (recreates every container), and sends a
real (fake-magnet) release to qBittorrent via the Movies module's Grab
action. Off by default so a routine run never disrupts a live, in-use
deployment.

### Known failing test

`test/api/modules/00_health.sh` expects `GET /search?query=...` to return
**307**, not 200 — that's a confirmed app bug (see
[issue #226](https://github.com/Fouchger/Castrarium/issues/226)), not a
test mistake. If that test ever starts failing because the status code
changed to something *other* than 307, that's worth investigating; once
#226 is fixed, update this test to expect 200 instead.

## Running the UI suite

See `test/ui/README.md` — it needs Node/pnpm, which this session's
environment didn't have, so these specs are written but **not yet verified
by an actual run**; treat them as a strong starting point, not a sealed
suite, until someone runs them once with Node available.

## Auth

The very first admin account on any instance can only be created by
signing in with Plex (see the Authentication wiki page) — that step can't
be scripted and needs a human once per instance. Everything after that
runs unattended: the API suite uses the regenerable `X-API-Key` from
Settings > General (acts as the admin, user ID 1), and the UI suite
expects a Playwright `storageState` captured from a real logged-in session
(see `test/ui/README.md`).
