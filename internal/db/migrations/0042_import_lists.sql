-- Settings > Import Lists and Exclusions (issue #448). A list reads titles from a source on a schedule and requests them for its
-- owner (a request that is approved goes into the library); a title is requested once per list. Exclusions keep titles out of
-- every list. Castrarium never connects to Radarr, Sonarr or Seerr, so those are not sources.
CREATE TABLE import_lists (
  id               BIGSERIAL   PRIMARY KEY,
  name             TEXT        NOT NULL,
  source           TEXT        NOT NULL,
  media_type       TEXT        NOT NULL CHECK (media_type IN ('movie', 'tv')),
  enabled          BOOLEAN     NOT NULL DEFAULT true,
  config           JSONB       NOT NULL DEFAULT '{}',
  owner_id         BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  interval_minutes INTEGER     NOT NULL DEFAULT 360 CHECK (interval_minutes BETWEEN 5 AND 43200),
  last_run         TIMESTAMPTZ,
  last_error       TEXT        NOT NULL DEFAULT '',
  last_found       INTEGER     NOT NULL DEFAULT 0,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX import_lists_name ON import_lists (lower(name));

CREATE TABLE import_list_seen (
  list_id    BIGINT      NOT NULL REFERENCES import_lists(id) ON DELETE CASCADE,
  tmdb_id    BIGINT      NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (list_id, tmdb_id)
);

CREATE TABLE import_list_exclusions (
  id         BIGSERIAL   PRIMARY KEY,
  media_type TEXT        NOT NULL CHECK (media_type IN ('movie', 'tv')),
  tmdb_id    BIGINT      NOT NULL DEFAULT 0,
  tvdb_id    BIGINT      NOT NULL DEFAULT 0,
  title      TEXT        NOT NULL DEFAULT '',
  year       INTEGER     NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK (tmdb_id > 0 OR tvdb_id > 0)
);
CREATE UNIQUE INDEX import_list_exclusions_tmdb ON import_list_exclusions (media_type, tmdb_id) WHERE tmdb_id > 0;
CREATE UNIQUE INDEX import_list_exclusions_tvdb ON import_list_exclusions (media_type, tvdb_id) WHERE tvdb_id > 0;

-- one row: the options that are not per list
CREATE TABLE import_list_options (
  id                 INTEGER PRIMARY KEY CHECK (id = 1),
  clean_library_level TEXT   NOT NULL DEFAULT 'disabled'
);
INSERT INTO import_list_options (id) VALUES (1);
