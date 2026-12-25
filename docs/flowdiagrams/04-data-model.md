# Data model

This is the entity chain the reference architecture implies: a request becomes a library
item, which produces candidate releases, one of which is grabbed and becomes a file, linked
back to the library item as the single source of truth for availability.

```mermaid
erDiagram
  REQUEST ||--|| LIBRARY_ITEM : creates
  LIBRARY_ITEM ||--o{ RELEASE : "search finds"
  RELEASE ||--o| GRAB : "grabbed as"
  GRAB ||--o| FILE : "imports to"
  LIBRARY_ITEM ||--o{ FILE : owns
  REQUEST {
    int id PK
    int tmdb_id
    string media_type
    string status
  }
  LIBRARY_ITEM {
    int id PK
    int tmdb_id
    bool monitored
    bool has_file
    string quality_cutoff
    string root_folder
  }
  RELEASE {
    string guid PK
    int library_item_id FK
    string indexer
    int quality_rank
  }
  GRAB {
    string release_guid FK
    string torrent_hash
    timestamp grabbed_at
  }
  FILE {
    string path PK
    int library_item_id FK
    string quality
    timestamp imported_at
  }
```

## How this maps onto Castrarium's current tables

| Entity above | Current Castrarium table(s) | Note |
|---|---|---|
| `REQUEST` | `media_request` | Matches already. |
| `LIBRARY_ITEM` | `media` **and separately** `movie_library` / `series_library` | This is the split the reference model treats as one entity. See [#261](https://github.com/Fouchger/Castrarium/issues/261) — collapsing these two into one is the single highest-leverage schema change available. |
| `RELEASE` | Not persisted — releases are ephemeral search results (`internal/indexers.Search` / cardigann search), never written to a table. | The reference model persists them (at least transiently) so a `GRAB` can reference a specific `RELEASE` by GUID; Castrarium currently grabs straight from a search response. |
| `GRAB` | `download_history` (`DownloadEventGrabbed` rows), with a nullable `episode_id` column added in PR #258 so one table serves both media types. | Structurally closest to the reference model already — see [#262](https://github.com/Fouchger/Castrarium/issues/262) for making this table a pre-grab dedup check rather than only a post-hoc record. |
| `FILE` | Fields on `movie_library`/`series_library` (`has_file`, `file_quality`) rather than a distinct row per imported file. | The reference model's `FILE` entity existing distinctly (not just flags on the library row) is what makes an explicit import step ([#260](https://github.com/Fouchger/Castrarium/issues/260)) and quality-based upgrades ([#263](https://github.com/Fouchger/Castrarium/issues/263)) cleaner to implement — a new file replacing an old one is a new `FILE` row, not an in-place flag update that loses history. |

This table is a design reference, not a migration plan — any schema change should be
scoped and reviewed against its own issue, per `CLAUDE.md`'s "all development work must be
linked to an issue" rule.
