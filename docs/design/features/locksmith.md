# Feature: Locksmith (the Cloudflare solver sidecar)

| | |
|---|---|
| Status | Implemented as a separate service (first slice of [#91](https://github.com/Fouchger/Castrarium/issues/91)). **Connected since #242, and since #305 (#299) a normal part of the stack, not an optional profile. The human-solve session (#212, #297) is built.** |
| Owner | Fouchger |
| Verified against | `785ca11` (`dev`), `solver/app/{main,solve,fastpath,browser,detect,certpin,errors}.py`, `solver/Dockerfile`, `docker-compose.yml`, `THIRD_PARTY_LICENSES/locksmith/NOTICE.md` |
| Issues | [#210](https://github.com/Fouchger/Castrarium/issues/210) (this slice), [#91](https://github.com/Fouchger/Castrarium/issues/91) (stays open); later: [#211](https://github.com/Fouchger/Castrarium/issues/211), [#212](https://github.com/Fouchger/Castrarium/issues/212), [#213](https://github.com/Fouchger/Castrarium/issues/213) |
| Related | [Indexers](indexers.md) (the engine's `Solver` hook, section 10), [architecture overview](../architecture/overview.md), [configuration](../reference/configuration.md), [release process](../architecture/release-process.md), [Production Deployment](../../wiki/Production-Deployment.md) |

## 1. Summary

Some tracker sites sit behind a Cloudflare check ("Just a moment"). **Locksmith** is Castrarium's own sidecar
container (part of the stack since v0.0.4) that passes such a check for one page and hands back the page, its cookies and the user agent it used. It is
Castrarium code (GPL-3.0) in `solver/`, written in Python, and replaces an earlier placeholder image. It speaks the
**FlareSolverr `/v1` protocol**, so the Go client can call it and so could any FlareSolverr user.

**It is connected, and part of the stack** (the app still starts and works without it, see section 2). The indexer engine has a `Solver` hook ([Indexers](indexers.md), section 10) and Locksmith
answers that protocol. The Go adapter between them (`internal/solver`, [#213](https://github.com/Fouchger/Castrarium/issues/213)) is built (section 3a), and **since #242 every definition runner gets it**: `main.go` passes `solver.Configured(CASTRARIUM_SOLVER_URL)` to the server, which sets it on each indexer's runner (`internal/server/indexers_defs.go`). With the variable empty there is no solver, and a site behind a browser check shows "the site asks for a browser check (Cloudflare). Set CASTRARIUM_SOLVER_URL to a Locksmith solver to pass it" on Test and on search. It is not tested against a real Locksmith or a real protected site.

## 2. Running it

**Part of the stack since #305 (#299):** the `solver` service has no compose profile any more, so `docker compose up -d` starts it, in the root and in the release compose file. The service is
`castrarium-solver` on the private compose network, port **6970**, published on the host **on `127.0.0.1` only** (the
service has no login, so it must not be reachable from the network), with `shm_size: 1gb` for the browser. Its config
volume is `${CASTRARIUM_APPDATA}/solver`. It has a **health check** (`curl http://localhost:6970/health`, every 30 s, 60 s start period so the browser can warm up) and `restart: unless-stopped`. The app gets `CASTRARIUM_SOLVER_URL` with a default of `http://solver:6970` written in the compose file itself (`${CASTRARIUM_SOLVER_URL-http://solver:6970}`), so an older `.env` without the line still works; **an empty value still means no solver**.

**If Locksmith cannot be reached** (down or still starting), the Indexers page says so plainly, "The solver (Locksmith) did not answer: ...", and does not count it against the indexer (#379, #381; see [Indexers](indexers.md)). **The app does not wait for it.** The app's `depends_on` is `solver: {condition: service_started, required: false}`, not `service_healthy`: a 3.5 GB image, a browser launch or an unhealthy solver must not keep the app down. A solver that starts and then fails leaves the app up (tested); only sites behind a browser check then say the solver is not available. **One limit the developer found:** if the solver container cannot even be created (its image is missing), compose stops the whole `up`, whatever `required` says. That is why `install.sh` and `upgrade.sh` pull first, and the Upgrade button checks that the image exists before it changes anything. Docker Compose **2.20 or newer** is needed for `required: false`; both scripts check and say what to do.

**What it costs.** The images are about 5 to 6 GB in all (Locksmith about 3.5 GB). The release README asks for 4 GB of RAM (the browser takes about 2 GB), 2 CPU cores and 10 GB of free disk. `install.sh` says the size before pulling, refuses when the disk where Docker keeps its images is too small (`CASTRARIUM_SKIP_DISK_CHECK=1` overrides) and reports Locksmith's state at the end. The release compose file (`release/docker-compose.yml`) uses the published image `castrarium-solver:<version>` and
matches. The image is built by `dev-merge.yml` on merge (the first build is large and slow), and pull requests that
change `solver/` run the solver's unit tests in `pr-checks.yml` (the tests that need the real browser are skipped there).

## 3. API

- `GET /health` gives `{"status": "ok"}` (the image's health check uses it).
- `POST /v1`: `{cmd, url, maxTimeout, proxy?, certificates?, headers?}`. `cmd` is `request.get` (the default) or **`request.post`** (since [#211](https://github.com/Fouchger/Castrarium/issues/211)), which also takes **`postData`**, the URL-encoded form; any other command gives `status: "error"` ("Unsupported command ..."). `maxTimeout` is in milliseconds (default 60000, at least 1000). `proxy` is Playwright's `{server, username, password}` (a clearance is tied to the IP it was earned from, so the solve must leave from the same address Castrarium will use). `certificates` are SHA-1 fingerprints to accept even if they do not otherwise validate (see certificate pinning below). `headers` are extra request headers.
- The answer is always HTTP 200 with `status` `ok` or `error`, a `message`, `startTimestamp` and `endTimestamp`. On `ok`, `solution` has `url`, `status`, `response` (the page HTML), `cookies`, `userAgent` and **`tier`**, the tier that worked (an addition to FlareSolverr's shape). A failure that is not a challenge (a site that cannot be reached, a browser that cannot start) gives a short message that names the host. **A challenge that no tier gets past** gives `status: "error"` with **`code: "challenge"`** and a message that lists the tiers tried ("... is still behind a challenge after every tier tried (impersonate, camoucat)."). **A challenge page is never reported as `ok` (#295, #320):** the browser tier no longer lets a page through just because a `cf_clearance` cookie is in the jar (Cloudflare can set that cookie for a check it then refuses, which once returned the 403 challenge page as a success), and one guard in `solve.py` treats any tier's result that is still a challenge as "this tier did not get through" and runs the next tier, so no tier, present or future, can skip it.

## 3a. The Go adapter (`internal/solver`, #213)

`solver.Client` implements the engine's `cardigann.Solver` over Locksmith's `/v1`. Built, tested and, since #242, **set on every definition-based indexer** when `CASTRARIUM_SOLVER_URL` is set.

- **Blocked by a challenge (#320).** An error answer with `code` `challenge` becomes `*BlockedError`, which is both an `ErrUnavailable` (nothing came back) and a `cardigann.ErrChallenge` (it is a bot check); its text is "blocked by a challenge: <site> is still behind a challenge after every tier tried (...)". An answer without the code (an older Locksmith, a timeout) stays a plain `ErrUnavailable`.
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

**What counts as a challenge** (`detect.py`): the response header `cf-mitigated: challenge`; or a title that is a known challenge title ("just a moment", "attention required", "ddos-guard", "checking your browser"); or a 403, 429 or 503 whose first 8 KB contain a known marker (`challenge-platform`, `_cf_chl_opt`, `cf-chl`, `/cdn-cgi/challenge-platform/`, `cf-browser-verification`, `challenges.cloudflare.com`). **A normal 200 page that only loads the background verification script is not a challenge**: the earlier version treated it as one and started a browser for nothing.

**Certificate pinning** (`certpin.py`, carried over from V1): a URL whose host serves a certificate matching one of the given fingerprints is fetched with certificate checks off, so an indexer with a self-signed certificate the user has pinned still works. Without a match, checks stay on.

## 4a. POST, the warm browser and the queue (#211)

- **POST.** `request.post` with `postData` is accepted. Tier 1 sends it with curl_cffi as a form. In the browser tier the address is first opened as a normal page, so the challenge is passed, and then the form is sent with `fetch` from inside that page (same cookies, same fingerprint), because a browser cannot navigate with a POST. The answer carries the POST's status, address and body, and the cookies after it.
- **Warm browser pool** (`pool.py`). One Camoucat browser is started on first use and shared; each solve gets its own context (its own proxy, headers and cookies). It closes after **120 seconds idle** (never while a solve uses it) and is started again if it died or on the next request. At most **2 browser solves run at once**.
- **One solve per host at a time.** Parallel searches to one site queue instead of opening several browsers; different hosts run together. The lock disappears when nobody holds or waits for it.
- **Tier memory per host (1 hour).** A site that needed the browser starts there next time; if the remembered tier fails the others are tried and the memory moves; a full failure forgets the host.
- **Cookies.** Tier 1 keeps no cookies between solves. The clearance the browser earns is returned to Castrarium, whose runner keeps it in its cookie jar and reuses it.

## 4b. The human-solve session (Solve in browser, #212, #297)

For a check the automatic tiers cannot pass, a person solves it once in a live browser and Castrarium keeps the result.

- **Locksmith** (`solver/app/interactive.py`): `POST /interactive` (start on an address, optional proxy), `GET /interactive/{id}/frame` (the latest JPEG), `POST /interactive/{id}/input` (mouse, wheel, key and text events, at most 50 a call; bad events are skipped), `POST /interactive/{id}/finish` (returns the cookies and the user agent, then closes the browser) and `DELETE /interactive/{id}`. Each session is its own context in the same warm Camoucat browser as the automatic solves. **At most 3 sessions at once, 10 minutes at most, and a session with no frame or input request for 2 minutes is closed** (swept every 10 seconds). A refused start because of the cap is a 429 (`ErrBusy`); a finished or unknown session is a 404 (`ErrSessionOver`).
- **Go client** (`internal/solver/interactive.go`): start, frame, input, finish, cancel.
- **App** (`internal/server/indexers_interactive.go`, Manage Settings only): see the [API](../reference/api.md). The address to open is **the indexer's own** (its address, or the first link of its definition), never taken from the request. Only sessions this app started are proxied, and only for the indexer and the user that started them. On **Done** the cookies and the browser's user agent are **sealed with the indexer's settings** (`_cookies`, `_useragent`, `_solvedat`), never sent back, and kept when the form is edited. The runner puts them in its cookie jar and uses that user agent (`Runner.SeedCookies`), so it works for every login method, and the clearance cookie keeps matching the browser that earned it.
- **Page** (`web/static/js/indexers.js`): **Solve in browser** on every site-definition indexer shows the browser as a picture that refreshes about 5 times a second, and forwards mouse, wheel, keyboard and paste. **Done** saves the session and tests the indexer; **Cancel** or closing ends it. The row shows "Browser session saved <date>".
- **Two differences from the first design (explained on #212):** plain HTTP (polled JPEG plus small POSTs) instead of a WebSocket, so every call goes through the app's session, permission and CSRF checks and there is no new dependency; and the same Camoucat browser and pool as the automatic solves. The picture is loaded from the frame address itself because the page's security policy (`img-src 'self' data: https:`) does not allow `blob:` images; the policy did not change.
- **Tested:** Python tests for the lifecycle, the cap of 3, cancel, the sweeps and input replay; a real-Camoucat test (a click and typed text come back as cookies); a Go test against a stub sidecar and a protected fixture site (blocked until a session is saved, then works; permissions; ownership; cookies never in a response; an edit keeps the session; capacity; cancel). **Shown in a browser** against a real Locksmith and a fixture site that answers 403 until the browser holds a cookie. **On a real Cloudflare site** the live view showed the real challenge, but the developer did not click it (completing bot detection is not done by Claude), so **a real solve on a real protected site has not been shown**; it needs a person, or the automatic tiers (#289).

## 5. Limits

- **Browser load.** At most **2 browser solves at once** (each context costs a few hundred MB), and one solve per host at a time, so many searches at once queue up. The warm browser holds memory while it is open (up to 120 seconds after the last solve).
- **No real Cloudflare site or tracker was used to pass a check in the tests.** The human-solve session (section 4b) reached and showed a real challenge, and a person has not yet clicked through one. A saved browser session lasts only as long as the site accepts that cookie; when it stops working, solve again.
- **Image size (measured by the developer): 3.45 GB uncompressed**, of which the Python layer is 2.28 GB (the Camoucat browser is about 1.5 GB; its download alone is 1.7 GB). The Windows and macOS font sets of the browser bundle (about 1.6 GB) are deleted in the same layer, because Locksmith starts the browser as Linux only; that also keeps proprietary fonts out of the image. The compressed pull size was not measured.
- **Camouwolf** (a possible second browser) is not included.

## 6. Licence

Locksmith is Castrarium code. `certpin.py`, `errors.py` and their tests come **unchanged from the owner's own earlier project** (Castrarium_V1, branch `V1_20261228`, GPL-3.0); the tiers were rewritten from the same design; `detect.py`, `solve.py` and `main.py` are new. **Nothing is copied from Byparr** (its ledger entry stays "reference only"; the `/v1` shape is a public protocol). The image installs and redistributes Camoucat (MPL-2.0, used unmodified), camoucore and the Camoucat launcher (MIT), curl_cffi (MIT), Playwright's Python package (Apache-2.0) and FastAPI, Uvicorn and Pydantic. Their texts and the entry are under `THIRD_PARTY_LICENSES/` (`locksmith/NOTICE.md`, `camoucat/`, `camoucore/`, `LICENSES/`, and a row in `container-images.md`). **Not checked:** the licences of the Linux fonts that remain in the browser bundle, and of the Debian base image's packages.

## 7. Tests

69 Python unit tests in `solver/app/test_*.py` (detection, certificate pinning, error messages, tier order and memory, the per-host lock, the pool, POST, the browser tier) pass in the built image. Two of them run the **real Camoucat** against a fake JavaScript challenge served locally (it clears and returns `cf_clearance`, the real page and a Firefox user agent; a challenge that never clears returns none), and the fast path runs against a local fake site. Two more run the real browser: a POST login that only works with the clearance cookie set by a JavaScript challenge, and three parallel solves sharing one browser launch (the developer ran them in the built image with `LOCKSMITH_BROWSER_TESTS=1`). Health and an unreachable target were checked on a running container.

For #320 the tests include a saved Cloudflare managed-challenge page (`testdata/cloudflare_challenge.html`, **a representative copy with placeholder host and tokens; no real site was fetched for it**): it is a challenge at 200, 403, 429 and 503, and on 403 and 503 without its title; a tier that returns it (even with a clearance cookie) is not a success, the later tiers still run, the host is not remembered as solved, and /v1 answers an error with `code: challenge`. A real-Camoucat case serves 403, the challenge and a `cf_clearance` cookie and `browser.run` returns nothing. **Not run against any real protected site.**

## 8. Open questions

- A solve on a real Cloudflare-protected site, by a person in the live session or by the automatic tiers (needs Fouchger; #289).
