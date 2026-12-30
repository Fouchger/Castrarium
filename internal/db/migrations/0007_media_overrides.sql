-- "Mark as available" done by hand (Seerr's Manage panel). For tv, seasons lists the seasons marked.
CREATE TABLE media_overrides (
  media_type TEXT   NOT NULL CHECK (media_type IN ('movie','tv')),
  tmdb_id    BIGINT NOT NULL,
  seasons    INT[]  NOT NULL DEFAULT '{}',
  created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (media_type, tmdb_id)
);
