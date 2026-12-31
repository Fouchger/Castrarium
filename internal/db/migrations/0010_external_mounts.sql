-- Host folders mapped into the app container at /data/<name> (Settings > External Folders).
-- The app writes docker-compose.override.yml from these rows and recreates its own container.
CREATE TABLE external_mounts (
  id         BIGSERIAL   PRIMARY KEY,
  name       TEXT        NOT NULL UNIQUE CHECK (name ~ '^[a-z0-9][a-z0-9_-]{0,62}$'),
  host_path  TEXT        NOT NULL,
  media_type TEXT        NOT NULL CHECK (media_type IN ('movie', 'tv', 'music', 'other')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
