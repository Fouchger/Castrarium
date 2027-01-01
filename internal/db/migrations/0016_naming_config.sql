-- Naming settings of the three library apps (series, movie, music): the formats Preview Rename uses, and the
-- colon and illegal-character replacement. One row per app; a missing row means the app's defaults.
CREATE TABLE naming_config (
  media_type TEXT        PRIMARY KEY CHECK (media_type IN ('series', 'movie', 'music')),
  config     JSONB       NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
