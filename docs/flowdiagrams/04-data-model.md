# Data model

The tables as created by migrations `0001` to `0022` in
`internal/db/migrations`.

```mermaid
erDiagram
  user ||--o{ session : has
  user ||--o{ media_request : makes
  user ||--o{ watchlist_item : has
  user |o--o{ blocklist : added
  media ||--o{ media_request : "requested in"
  media ||--o{ media_season : has
  quality_profile ||--o{ movie_library : ranks
  quality_profile ||--o{ series_library : ranks
  series_library ||--o{ season : has
  season ||--o{ episode : has
  movie_library |o--o{ download_history : logs
  episode |o--o{ download_history : logs
  indexers ||--o{ indexer_history : logs
```

Standalone tables: `settings` (one JSON row), `discover_slider`, `root_folder`,
`external_mount`, `schema_migrations`.

- `media` (unique type and TMDB ID) holds availability. `movie_library` and
  `series_library` are separate tables matched to it by TMDB ID, with no
  foreign key; import updates both.
- Files are flags on rows (`has_file`, `file_quality` on `movie_library` and
  `episode`), not a table of their own.
- `root_folder` on library rows is the path as text, not a foreign key.
- A request is completed once fulfilled (`db.CompleteRequests`): a movie when
  `media` is available, a library series when its requested seasons have every
  aired episode on disk. `season.monitored` is what new episodes inherit.
- Releases are not stored. `download_history` records grabs and imports for
  both movies and episodes (`movie_id` or `episode_id`).
- Deleting a library title removes its history.
