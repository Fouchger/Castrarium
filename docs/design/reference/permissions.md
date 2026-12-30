# Reference: permissions

| | |
|---|---|
| Status | Implemented |
| Owner | Fouchger |
| Verified against | `224795d` (`dev`), `internal/auth/permissions.go` |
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
