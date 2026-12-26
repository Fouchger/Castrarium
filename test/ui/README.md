# UI test suite (Playwright)

Smoke coverage: each page renders for an admin without bouncing to `/login`
or `/setup` and without a runtime error. `specs/all-pages.spec.ts` walks every
static route in `web/src/pages`. It does not click through features, so a
passing run does not mean the buttons work.

## Run on a throwaway stack (preferred)

```bash
./test/api/run_isolated.sh ui
```

No Plex login or local Node needed. Failure screenshots go to
`test/evidence/ui/test-results/`.

## Run against a running instance

Needs Node and a real sign-in, captured once:

```bash
cd test/ui
npm install
npm run install-browsers
CASTRARIUM_BASE_URL=http://host:5056 npm run login   # saves storageState.json
CASTRARIUM_BASE_URL=http://host:5056 npm test
npm run report
```

`CASTRARIUM_BASE_URL` is required. **Never commit `storageState.json`**: it is
a live session cookie (gitignored).

## Adding tests

Add new pages to `all-pages.spec.ts`. Put behaviour tests in the per-feature
specs, create the data they need and remove only that data.
