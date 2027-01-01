# Feature: Locksmith (the Cloudflare solver sidecar)

| | |
|---|---|
| Status | Implemented as a separate service (first slice of [#91](https://github.com/Fouchger/Castrarium/issues/91)). **Connected since #242: every definition-based indexer uses it when `CASTRARIUM_SOLVER_URL` is set.** |
| Owner | Fouchger |
| Verified against | `e71c246` (`dev`), `solver/app/{main,solve,fastpath,browser,detect,certpin,errors}.py`, `solver/Dockerfile`, `docker-compose.yml`, `THIRD_PARTY_LICENSES/locksmith/NOTICE.md` |
| Issues | [#210](https://github.com/Fouchger/Castrarium/issues/210) (this slice), [#91](https://github.com/Fouchger/Castrarium/issues/91) (stays open); later: [#211](https://github.com/Fouchger/Castrarium/issues/211), [#212](https://github.com/Fouchger/Castrarium/issues/212), [#213](https://github.com/Fouchger/Castrarium/issues/213) |
| Related | [Indexers](indexers.md) (the engine's `Solver` hook, section 10), [architecture overview](../architecture/overview.md), [configuration](../reference/configuration.md), [release process](../architecture/release-process.md), [Production Deployment](../../wiki/Production-Deployment.md) |

## 1. Summary

Some tracker sites sit behind a Cloudflare check ("Just a moment"). **Locksmith** is Castrarium's own optional sidecar
container that passes such a check for one page and hands back the page, its cookies and the user agent it used. It is
Castrarium code (GPL-3.0) in `solver/`, written in Python, and replaces an earlier placeholder image. It speaks the
**FlareSolverr `/v1` protocol**, so the Go client can call it and so could any FlareSolverr user.

**It is connected, and optional.** The indexer engine has a `Solver` hook ([Indexers](indexers.md), section 10) and Locksmith
answers that protocol. The Go adapter between them (`internal/solver`, [#213](https://github.com/Fouchger/Castrarium/issues/213)) is built (section 3a), and **since #242 every definition runner gets it**: `main.go` passes `solver.Configured(CASTRARIUM_SOLVER_URL)` to the server, which sets it on each indexer's runner (`internal/server/indexers_defs.go`). With the variable empty there is no solver, and a site behind a browser check shows "the site asks for a browser check (Cloudflare). Set CASTRARIUM_SOLVER_URL to a Locksmith solver to pass it" on Test and on search. It is not tested against a real Locksmith or a real protected site.

## 2. Running it

Optional. It starts only with the compose profile `solver`: `docker compose --profile solver up`. The service is
`castrarium-solver` on the private compose network, port **6970**, published on the host **on `127.0.0.1` only** (the
service has no login, so it must not be reachable from the network), with `shm_size: 1gb` for the browser. Its config
volume is `${CASTRARIUM_APPDATA}/solver`. The release compose file (`release/docker-compose.yml`) uses the published image `castrarium-solver:<version>` and
matches. The image is built by `dev-merge.yml` on merge (the first build is large and slow), and pull requests that
change `solver/` run the solver's unit tests in `pr-checks.yml` (the tests that need the real browser are skipped there).

## 3. API

- `GET /health` gives `{"status": "ok"}` (the image's health check uses it).
- `POST /v1`: `{cmd, url, maxTimeout, proxy?, certificates?, headers?}`. `cmd` is `request.get` (the default) or **`request.post`** (since [#211](https://github.com/Fouchger/Castrarium/issues/211)), which also takes **`postData`**, the URL-encoded form; any other command gives `status: "error"` ("Unsupported command ..."). `maxTimeout` is in milliseconds (default 60000, at least 1000). `proxy` is Playwright's `{server, username, password}` (a clearance is tied to the IP it was earned from, so the solve must leave from the same address Castrarium will use). `certificates` are SHA-1 fingerprints to accept even if they do not otherwise validate (see certificate pinning below). `headers` are extra request headers.
- The answer is always HTTP 200 with `status` `ok` or `error`, a `message`, `startTimestamp` and `endTimestamp`. On `ok`, `solution` has `url`, `status`, `response` (the page HTML), `cookies`, `userAgent` and **`tier`**, the tier that worked (an addition to FlareSolverr's shape). A failure that is not a challenge (a site that cannot be reached, a browser that cannot start) gives a short message that names the host.

## 3a. The Go adapter (`internal/solver`, #213)

`solver.Client` implements the engine's `cardigann.Solver` over Locksmith's `/v1`. Built, tested and, since #242, **set on every definition-based indexer** when `CASTRARIUM_SOLVER_URL` is set.

- **Calls.** `Solve` sends `request.get` for a GET, or `request.post` with the form as `postData` for a POST (a form on a GET is folded into the address), plus the request's cookies. Locksmith answers `request.post` since #211 (section 4a).
- **Answer.** Mapped to the engine's result: status, final address, page, the solver's user agent (the engine then uses it for later requests) and cookies as `http.Cookie` with domain, path, expiry (Unix seconds; `-1` is a session cookie), HttpOnly and Secure.
- **Errors.** `ErrUnavailable` (tested with `errors.Is` through the engine's wrapping) covers: the sidecar not reachable, a bad or non-200 answer, a timeout, or the solver's own error with its message kept (for example "still behind a challenge after every tier"). The sidecar's address is never repeated in the message. A caller cancelling returns `context.Canceled`, not a solver fault.
- **Timeouts.** A 60 second solve budget is sent as `maxTimeout`, and the HTTP call waits 15 seconds longer.
- **Per-indexer options on the client:** `Proxy` (a clearance is tied to the address that earned it), `Certificates` (pinned fingerprints) and `Headers`.
- **`Configured(url)`** returns a **nil interface** when `CASTRARIUM_SOLVER_URL` is empty, so `Runner.Solver = solver.Configured(...)` is safe; with none set the engine returns `ErrChallenge`.
- **Tests** (`client_test.go`, against a fake Locksmith): GET and POST mapping, cookie conversion, the form folded into a GET, the per-indexer options, four failure replies and an unreachable sidecar, cancel, `Configured`; and an end-to-end test of the real `cardigann.Runner` against a site that answers a challenge (it switches to the solver's user agent and returns results; a failing Locksmith surfaces as `ErrUnavailable`; no solver gives `ErrChallenge`). Not run against the real Locksmith image.

## 4. The two tiers

Tiers run **cheapest first**, each inside what is left of the caller's `maxTimeout`. A tier that errors or still sees a challenge falls through to the next; if every tier still sees a challenge the answer is an error saying the page is still behind a challenge.

1. **`impersonate`** (curl_cffi, MIT): one GET with Chrome's TLS and HTTP/2 fingerprint and Chrome's user agent, **no browser**, with a 5 second budget. Enough for a site that only checks fingerprints or headers.
2. **`camoucat`**: Camoucat, an anti-detect Firefox (browser build MPL-2.0, launcher MIT), driven with Playwright. It runs headless, **as Linux only**, with humanised input, a 1920 x 1080 window and a fresh browser context for each solve, in a shared warm browser (section 4a). It loads the page, waits while the title is a challenge title, **clicks the Turnstile checkbox** once with a jittery mouse path (it finds the Turnstile frame and clicks a little in from its left edge), and then, only if the page loads Cloudflare's verification script, waits for the `cf_clearance` cookie. It returns the page, all cookies for the URL, the browser's real user agent and the last document status. If no clearance cookie arrived and the page still looks like a challenge, the tier reports a failure.

**What counts as a challenge** (`detect.py`): the response header `cf-mitigated: challenge`; or a title that is a known challenge title ("just a moment", "attention required", "ddos-guard", "checking your browser"); or a 403, 429 or 503 whose first 8 KB contain a known marker (`cf-chl`, `/cdn-cgi/challenge-platform/`, `cf-browser-verification`, `challenges.cloudflare.com`). **A normal 200 page that only loads the background verification script is not a challenge**: the earlier version treated it as one and started a browser for nothing.

**Certificate pinning** (`certpin.py`, carried over from V1): a URL whose host serves a certificate matching one of the given fingerprints is fetched with certificate checks off, so an indexer with a self-signed certificate the user has pinned still works. Without a match, checks stay on.

## 4a. POST, the warm browser and the queue (#211)

- **POST.** `request.post` with `postData` is accepted. Tier 1 sends it with curl_cffi as a form. In the browser tier the address is first opened as a normal page, so the challenge is passed, and then the form is sent with `fetch` from inside that page (same cookies, same fingerprint), because a browser cannot navigate with a POST. The answer carries the POST's status, address and body, and the cookies after it.
- **Warm browser pool** (`pool.py`). One Camoucat browser is started on first use and shared; each solve gets its own context (its own proxy, headers and cookies). It closes after **120 seconds idle** (never while a solve uses it) and is started again if it died or on the next request. At most **2 browser solves run at once**.
- **One solve per host at a time.** Parallel searches to one site queue instead of opening several browsers; different hosts run together. The lock disappears when nobody holds or waits for it.
- **Tier memory per host (1 hour).** A site that needed the browser starts there next time; if the remembered tier fails the others are tried and the memory moves; a full failure forgets the host.
- **Cookies.** Tier 1 keeps no cookies between solves. The clearance the browser earns is returned to Castrarium, whose runner keeps it in its cookie jar and reuses it.

## 5. Limits

- **Browser load.** At most **2 browser solves at once** (each context costs a few hundred MB), and one solve per host at a time, so many searches at once queue up. The warm browser holds memory while it is open (up to 120 seconds after the last solve).
- **No human-solve session** for a check the browser cannot pass (#212). No real Cloudflare site or tracker was used in the tests; a check against a protected site needs Fouchger.
- **Image size (measured by the developer): 3.45 GB uncompressed**, of which the Python layer is 2.28 GB (the Camoucat browser is about 1.5 GB; its download alone is 1.7 GB). The Windows and macOS font sets of the browser bundle (about 1.6 GB) are deleted in the same layer, because Locksmith starts the browser as Linux only; that also keeps proprietary fonts out of the image. The compressed pull size was not measured.
- **Camouwolf** (a possible second browser) is not included.

## 6. Licence

Locksmith is Castrarium code. `certpin.py`, `errors.py` and their tests come **unchanged from the owner's own earlier project** (Castrarium_V1, branch `V1_20261228`, GPL-3.0); the tiers were rewritten from the same design; `detect.py`, `solve.py` and `main.py` are new. **Nothing is copied from Byparr** (its ledger entry stays "reference only"; the `/v1` shape is a public protocol). The image installs and redistributes Camoucat (MPL-2.0, used unmodified), camoucore and the Camoucat launcher (MIT), curl_cffi (MIT), Playwright's Python package (Apache-2.0) and FastAPI, Uvicorn and Pydantic. Their texts and the entry are under `THIRD_PARTY_LICENSES/` (`locksmith/NOTICE.md`, `camoucat/`, `camoucore/`, `LICENSES/`, and a row in `container-images.md`). **Not checked:** the licences of the Linux fonts that remain in the browser bundle, and of the Debian base image's packages.

## 7. Tests

49 Python unit tests in `solver/app/test_*.py` (detection, certificate pinning, error messages, tier order and memory, the per-host lock, the pool, POST, the browser tier) pass in the built image. Two of them run the **real Camoucat** against a fake JavaScript challenge served locally (it clears and returns `cf_clearance`, the real page and a Firefox user agent; a challenge that never clears returns none), and the fast path runs against a local fake site. Two more run the real browser: a POST login that only works with the clearance cookie set by a JavaScript challenge, and three parallel solves sharing one browser launch (the developer ran them in the built image with `LOCKSMITH_BROWSER_TESTS=1`). Health and an unreachable target were checked on a running container.

## 8. Open questions

- The human-solve session (#212), and a test against a real Cloudflare-protected site (needs Fouchger).
