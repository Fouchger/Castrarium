-- Castrarium's own series library (the part of Sonarr that is not downloading). One row per series, its seasons and
-- episodes from TMDB, and the files found on disk under the series' folder. Metadata comes from TMDB.
CREATE TABLE library_series (
  id                  BIGSERIAL   PRIMARY KEY,
  tmdb_id             BIGINT      NOT NULL UNIQUE,
  tvdb_id             BIGINT,
  imdb_id             TEXT        NOT NULL DEFAULT '',
  title               TEXT        NOT NULL,
  sort_title          TEXT        NOT NULL DEFAULT '',
  year                INT         NOT NULL DEFAULT 0,
  overview            TEXT        NOT NULL DEFAULT '',
  runtime             INT         NOT NULL DEFAULT 0,
  status              TEXT        NOT NULL DEFAULT 'continuing' CHECK (status IN ('continuing', 'ended', 'upcoming')),
  network             TEXT        NOT NULL DEFAULT '',
  certification       TEXT        NOT NULL DEFAULT '',
  genres              TEXT[]      NOT NULL DEFAULT '{}',
  original_language   TEXT        NOT NULL DEFAULT '',
  original_country    TEXT        NOT NULL DEFAULT '',
  rating              NUMERIC(4,1) NOT NULL DEFAULT 0,
  first_aired         DATE,
  last_aired          DATE,
  poster_path         TEXT        NOT NULL DEFAULT '',
  backdrop_path       TEXT        NOT NULL DEFAULT '',
  monitored           BOOLEAN     NOT NULL DEFAULT true,
  monitor_new_seasons TEXT        NOT NULL DEFAULT 'all' CHECK (monitor_new_seasons IN ('all', 'none')),
  season_folder       BOOLEAN     NOT NULL DEFAULT true,
  series_type         TEXT        NOT NULL DEFAULT 'standard' CHECK (series_type IN ('standard', 'daily', 'anime')),
  language            TEXT        NOT NULL DEFAULT 'en',
  episode_order       TEXT        NOT NULL DEFAULT 'aired',
  tags                TEXT[]      NOT NULL DEFAULT '{}',
  root_folder_id      BIGINT      REFERENCES root_folders(id) ON DELETE RESTRICT,
  path                TEXT,
  source              TEXT        NOT NULL DEFAULT 'manual' CHECK (source IN ('import', 'request', 'manual')),
  added_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_scan_at        TIMESTAMPTZ,
  metadata_at         TIMESTAMPTZ
);
CREATE INDEX library_series_root ON library_series (root_folder_id);
CREATE UNIQUE INDEX library_series_path ON library_series (path) WHERE path IS NOT NULL;
CREATE INDEX library_series_sort ON library_series (sort_title);

CREATE TABLE library_seasons (
  series_id     BIGINT  NOT NULL REFERENCES library_series(id) ON DELETE CASCADE,
  season_number INT     NOT NULL,
  monitored     BOOLEAN NOT NULL DEFAULT true,
  PRIMARY KEY (series_id, season_number)
);

CREATE TABLE library_episodes (
  id             BIGSERIAL PRIMARY KEY,
  series_id      BIGINT    NOT NULL REFERENCES library_series(id) ON DELETE CASCADE,
  season_number  INT       NOT NULL,
  episode_number INT       NOT NULL,
  title          TEXT      NOT NULL DEFAULT '',
  overview       TEXT      NOT NULL DEFAULT '',
  air_date       DATE,
  runtime        INT       NOT NULL DEFAULT 0,
  finale         TEXT      NOT NULL DEFAULT '' CHECK (finale IN ('', 'midseason', 'season', 'series')),
  monitored      BOOLEAN   NOT NULL DEFAULT true,
  UNIQUE (series_id, season_number, episode_number)
);
CREATE INDEX library_episodes_air ON library_episodes (series_id, air_date);

-- One row per video file. A file that holds several episodes (S01E01-E02) lists them all in episode_numbers.
CREATE TABLE library_episode_files (
  id              BIGSERIAL   PRIMARY KEY,
  series_id       BIGINT      NOT NULL REFERENCES library_series(id) ON DELETE CASCADE,
  season_number   INT         NOT NULL,
  episode_numbers INT[]       NOT NULL DEFAULT '{}',
  relative_path   TEXT        NOT NULL,
  size            BIGINT      NOT NULL DEFAULT 0,
  quality         TEXT        NOT NULL DEFAULT 'Unknown',
  resolution      TEXT        NOT NULL DEFAULT '',
  source_tag      TEXT        NOT NULL DEFAULT '',
  video_codec     TEXT        NOT NULL DEFAULT '',
  audio_codec     TEXT        NOT NULL DEFAULT '',
  languages       TEXT[]      NOT NULL DEFAULT '{}',
  release_group   TEXT        NOT NULL DEFAULT '',
  date_added      TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (series_id, relative_path)
);
CREATE INDEX library_episode_files_series ON library_episode_files (series_id, season_number);
