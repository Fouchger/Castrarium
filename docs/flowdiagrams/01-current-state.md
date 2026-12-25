# Current state

```mermaid
flowchart TD
  A[Plex server] --> B[Library sync, every 6h or manual] --> M[(media)]
  M --> C[Discover and request]
  C --> L[(movie_library / series_library)]
  L --> D[Automatic search, hourly, missing items]
  D --> E[Grab: duplicate and VPN checks, then qBittorrent]
  E --> F[Download monitor, every 2 min]
  F --> G[Import: hardlink or copy into root folder]
  G --> H[Mark available in library and media]
  H --> I[Refresh matching Plex libraries]
  I --> A
```

| Stage | Code | Known limits |
|---|---|---|
| Library sync | `internal/plexsync/scan.go`, writes `media` only | A page error ends a library early ([#293](https://github.com/Fouchger/Castrarium/issues/293)) |
| Request | `httpapi/request_handlers.go`, `db.CreateRequest` | Requests are never completed ([#290](https://github.com/Fouchger/Castrarium/issues/290)) |
| Automatic search | `internal/autosearch` | Torznab only; release names often unparsed ([#288](https://github.com/Fouchger/Castrarium/issues/288), [#289](https://github.com/Fouchger/Castrarium/issues/289)) |
| Grab | `httpapi/grab_handlers.go` | Season packs and folder torrents cannot import ([#289](https://github.com/Fouchger/Castrarium/issues/289)) |
| Monitor | `httpapi/download_monitor.go` | Needs a torrent hash |
| Import | `internal/mediaimport` | Removes sidecar files ([#287](https://github.com/Fouchger/Castrarium/issues/287)) |
| Plex refresh | `internal/plexsync.RefreshPath` | Assumes Plex sees the same paths (unverified) |

Library Import (`library_import_handlers.go`,
`series_library_import_handlers.go`) registers files already on disk.
