-- Folders the library lives in. Any number per kind; the path is where the app sees the folder (usually under /data).
CREATE TABLE root_folders (
  id         BIGSERIAL   PRIMARY KEY,
  path       TEXT        NOT NULL UNIQUE,
  media_type TEXT        NOT NULL CHECK (media_type IN ('movie', 'tv', 'music', 'other')),
  label      TEXT        NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
