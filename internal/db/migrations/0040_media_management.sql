-- Settings > Media Management (issue #445): the importing, file management, recycling bin and permissions settings of the
-- series and movie libraries, as Sonarr and Radarr have them. One row per app; a missing row means the defaults.
CREATE TABLE media_management (
  media_type TEXT        PRIMARY KEY CHECK (media_type IN ('series', 'movie')),
  config     JSONB       NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
