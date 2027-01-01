# Locksmith (Castrarium's Cloudflare solver) and what its image bundles

`solver/` is **Locksmith**, Castrarium's own Cloudflare solver sidecar. It is Castrarium code under GPL-3.0. This entry
records where it came from and the third-party packages that the `castrarium-solver` image installs and
redistributes (ledger [README](../README.md): this is a different category from a port, since nothing is copied from
these projects; they are installed into an image Castrarium builds and publishes).

## Where the code came from

`solver/app/` starts from `cfsolver-py` in the owner's own repository
[Castrarium_V1](https://github.com/Fouchger/Castrarium_V1) (branch `V1_20261228`, same author, GPL-3.0): `certpin.py`
and `errors.py` with their tests are carried over unchanged; the HTTP fingerprint tier, the Camoucat tier and the
Turnstile click were rewritten from the same design. `detect.py`, `solve.py` and `main.py` are new. Nothing is taken
from Byparr (its ledger entry stays "reference only": the `/v1` request and response shape is a public protocol).

## What the image installs

| Dependency | Licence | Role | Licence text |
|---|---|---|---|
| Camoucat browser build (downloaded by `camoucat fetch` at image build) | MPL-2.0 | Tier 2, the anti-detect Firefox | [`MPL-2.0-camoucat.txt`](../LICENSES/MPL-2.0-camoucat.txt) |
| `camoucat` launcher (PyPI) and [camoucore](../camoucore/NOTICE.md) | MIT | Starts and drives the browser | [`MIT-camoucore.txt`](../LICENSES/MIT-camoucore.txt) |
| [curl_cffi](https://github.com/lexiforest/curl_cffi) | MIT | Tier 1, a GET with a browser's TLS and HTTP/2 fingerprint | [`MIT-curl_cffi.txt`](../LICENSES/MIT-curl_cffi.txt) |
| [Playwright](https://github.com/microsoft/playwright) (Python package only; the browser is Camoucat's) | Apache-2.0 | Browser automation | [`Apache-2.0-playwright.txt`](../LICENSES/Apache-2.0-playwright.txt) |
| FastAPI, Uvicorn, Pydantic | MIT, BSD-3-Clause, MIT | The HTTP service | not bundled as text here; see the packages |

Checked 2027-01-01 from the installed packages' metadata (`curl_cffi` 0.7.4, `playwright` 1.62.0, `camoucat` 0.5.13,
`camoucore` 0.10.0) and the Camoucat release `v159.0-beta.54`. The Camoucat browser is used unmodified, so MPL-2.0's
file-level copyleft adds no obligation beyond its own public source. **Not checked:** the licences of the fonts the
browser build bundles. Locksmith runs the browser as Linux only and deletes the Windows and macOS font sets
(`fonts/M`, `fonts/MW`, `fonts/W`, about 1.6 GB) from the image; the Linux font sets that remain were not audited.
The Debian base image and its apt packages (GTK and friends) carry their own licences, not listed here.

## Camouwolf

Not used. It would be an optional second browser tier (about 1.7 GB download); see issue #91.
