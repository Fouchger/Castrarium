-- Castrarium's own movie library (the part of Radarr that is not downloading). One row per movie; the files found
-- on disk under the movie's folder are in library_movie_files. Metadata comes from TMDB.
CREATE TABLE library_movies (
  id                  BIGSERIAL   PRIMARY KEY,
  tmdb_id             BIGINT      NOT NULL UNIQUE,
  imdb_id             TEXT        NOT NULL DEFAULT '',
  title               TEXT        NOT NULL,
  sort_title          TEXT        NOT NULL DEFAULT '',
  year                INT         NOT NULL DEFAULT 0,
  overview            TEXT        NOT NULL DEFAULT '',
  runtime             INT         NOT NULL DEFAULT 0,
  release_date        DATE,
  digital_release     DATE,
  physical_release    DATE,
  certification       TEXT        NOT NULL DEFAULT '',
  genres              TEXT[]      NOT NULL DEFAULT '{}',
  studio              TEXT        NOT NULL DEFAULT '',
  original_language   TEXT        NOT NULL DEFAULT '',
  collection_tmdb_id  BIGINT,
  collection_name     TEXT        NOT NULL DEFAULT '',
  poster_path         TEXT        NOT NULL DEFAULT '',
  backdrop_path       TEXT        NOT NULL DEFAULT '',
  monitored           BOOLEAN     NOT NULL DEFAULT true,
  root_folder_id      BIGINT      REFERENCES root_folders(id) ON DELETE RESTRICT,
  path                TEXT,
  source              TEXT        NOT NULL DEFAULT 'manual' CHECK (source IN ('import', 'request', 'manual')),
  added_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_scan_at        TIMESTAMPTZ,
  metadata_at         TIMESTAMPTZ
);
CREATE INDEX library_movies_root ON library_movies (root_folder_id);
CREATE UNIQUE INDEX library_movies_path ON library_movies (path) WHERE path IS NOT NULL;
CREATE INDEX library_movies_sort ON library_movies (sort_title);

CREATE TABLE library_movie_files (
  id            BIGSERIAL   PRIMARY KEY,
  movie_id      BIGINT      NOT NULL REFERENCES library_movies(id) ON DELETE CASCADE,
  relative_path TEXT        NOT NULL,
  size          BIGINT      NOT NULL DEFAULT 0,
  quality       TEXT        NOT NULL DEFAULT 'Unknown',
  resolution    TEXT        NOT NULL DEFAULT '',
  source_tag    TEXT        NOT NULL DEFAULT '',
  video_codec   TEXT        NOT NULL DEFAULT '',
  audio_codec   TEXT        NOT NULL DEFAULT '',
  languages     TEXT[]      NOT NULL DEFAULT '{}',
  release_group TEXT        NOT NULL DEFAULT '',
  date_added    TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (movie_id, relative_path)
);
