# Reference: permissions

| | |
|---|---|
| Status | Implemented |
| Owner | Fouchger |
| Verified against | `cfadd6b` (`dev`), `internal/auth/permissions.go` and the handlers that call it |
| Issues | [#2](https://github.com/Fouchger/Castrarium/issues/2) |
| Related | [auth and first-run design](../features/auth-and-first-run.md) |

This page is the only place the permission values are written down. The values are Seerr's, so stored data and
API clients stay compatible.

## Rules

- A user's permissions are an integer bitmask (`users.permissions`, a `bigint`; all values fit in a Go `int64`).
- A check passes if the user has `ADMIN`, or has **all** the wanted permissions (`and`, the default) or **any** of
  them (`or`).
- Bits that are not defined below are stripped from any input.
- Flags for features not built yet stay defined so stored values stay valid.
- New users, whether imported or created on first sign-in, receive the `defaultPermissions` setting (default
  `REQUEST`). See [configuration](configuration.md).

## Values

| Bit | Name | Bit | Name |
|---|---|---|---|
| 2 | `ADMIN` | 262144 | `REQUEST_MOVIE` |
| 4 | `MANAGE_SETTINGS` | 524288 | `REQUEST_TV` |
| 8 | `MANAGE_USERS` | 1048576 | `MANAGE_ISSUES` |
| 16 | `MANAGE_REQUESTS` | 2097152 | `VIEW_ISSUES` |
| 32 | `REQUEST` | 4194304 | `CREATE_ISSUES` |
| 64 | `VOTE` | 8388608 | `AUTO_REQUEST` |
| 128 | `AUTO_APPROVE` | 16777216 | `AUTO_REQUEST_MOVIE` |
| 256 | `AUTO_APPROVE_MOVIE` | 33554432 | `AUTO_REQUEST_TV` |
| 512 | `AUTO_APPROVE_TV` | 67108864 | `RECENT_VIEW` |
| 1024 | `REQUEST_4K` | 134217728 | `WATCHLIST_VIEW` |
| 2048 | `REQUEST_4K_MOVIE` | 268435456 | `MANAGE_BLOCKLIST` |
| 4096 | `REQUEST_4K_TV` | 1073741824 | `VIEW_BLOCKLIST` |
| 8192 | `REQUEST_ADVANCED` | 32768 | `AUTO_APPROVE_4K` |
| 16384 | `REQUEST_VIEW` | 65536 | `AUTO_APPROVE_4K_MOVIE` |
| | | 131072 | `AUTO_APPROVE_4K_TV` |

## Where each permission is enforced

Checked on `df32fc8`. A flag not listed here is stored and can be set, but nothing checks it yet.

| Permission | What it controls today |
|---|---|
| `ADMIN` | Passes every check |
| `MANAGE_SETTINGS`, `MANAGE_USERS` | Settings, media-server setup, users ([API](api.md)). `MANAGE_SETTINGS` also covers root folders, External Folders (including the Docker access behind them, see [ADR 0003](../adr/0003-docker-access-for-external-folders.md)), editing, refreshing and deleting library movies, series and artists, and the three Library Imports. `MANAGE_USERS` also lets a caller move a request to another user |
| `REQUEST`, `REQUEST_MOVIE`, `REQUEST_TV` | Creating a request (any one that fits the type) |
| `AUTO_APPROVE`, `AUTO_APPROVE_MOVIE`, `AUTO_APPROVE_TV` | A new request starts approved instead of pending |
| `MANAGE_REQUESTS` | Approve, decline, retry, edit and delete any request; see all requests; mark available; clear data; the Manage panel; the pending-count badge and Recent Requests slider |
| `REQUEST_VIEW` | See other users' requests (list, count, a user's Requests page); the pending-count badge and Recent Requests slider |
| `CREATE_ISSUES` | Report an issue (the button and the API also accept `MANAGE_ISSUES`) |
| `MANAGE_ISSUES` | Create, read, comment on, resolve, reopen and delete any issue |
| `VIEW_ISSUES` | Read other users' issues (not comment) |
| `MANAGE_DOWNLOADS` (536870912) | Castrarium's own: Settings > Downloaders and its API, the queue, and the Grab button. **`MANAGE_SETTINGS` does not include it**; only `ADMIN` passes without it. Not in Seerr |
| `MANAGE_BLOCKLIST` | Add to and remove from the blocklist |
| `VIEW_BLOCKLIST` | List the blocklist |
| `REQUEST_ADVANCED` | Lets a requester edit their own pending movie request (a series they may always edit) |
| `REQUEST_4K` and the 4K variants, `AUTO_APPROVE_4K` and variants | Nothing: 4K requests are refused |
| `RECENT_VIEW` | Reading Recently Added (403 without it); the slider hides |
| `WATCHLIST_VIEW` | Reading the watchlist slider and list (403 without it) |
| `VOTE`, `AUTO_REQUEST` and variants | Nothing |
