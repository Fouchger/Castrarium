# UI test suite (Playwright)

Browser-driven coverage of the actual pages, mirroring the API suite's
feature areas (see `../README.md` for the whole test suite's layout and
philosophy). **These specs were written against the documented page
routes and the live instance's actual DOM at the time of writing, but have
not yet been executed** — this environment had no Node/pnpm available.
Treat them as a strong starting point: run them once with Node available
and expect to adjust a selector or two, not as a sealed, pre-verified
suite.

## Setup

```bash
cd test/ui
pnpm install        # or npm install
pnpm run install-browsers
```

## One-time login capture

The first admin account on any instance can only be created by signing in
with Plex — a human has to do that once (see the Authentication wiki
page). This suite reuses that session instead of re-authenticating per
test run:

```bash
CASTRARIUM_BASE_URL=http://192.168.30.102:5056 pnpm run login
```

A real browser window opens. Sign in (Plex or local admin), and once
you're past `/login`, the script saves `storageState.json` and exits.
**Never commit `storageState.json`** — it's a live session cookie
(already gitignored). Re-run `pnpm run login` whenever the session
expires or a test starts unexpectedly landing on `/login`.

## Running

```bash
CASTRARIUM_BASE_URL=http://192.168.30.102:5056 pnpm test
pnpm run report      # opens the HTML report (screenshots/traces/video on failure)
```

Evidence (the HTML report, traces, videos, screenshots) is written to
`test-results/` and `playwright-report/`, both gitignored — never
uploaded.

## Scope

Each spec currently asserts the page loads for an authenticated admin
(doesn't redirect to `/login`, no Next.js error boundary) rather than
deeply exercising every control on the page — that's "every page is
reachable and renders," not "every button does the right thing." Treat
this as the floor, not the ceiling: once these pass, add real interaction
assertions (clicking Add Movie through to a library row appearing, saving
a Settings form and seeing it persist, etc.) incrementally, the same way
the API suite's modules go deeper than a bare 200 check.
