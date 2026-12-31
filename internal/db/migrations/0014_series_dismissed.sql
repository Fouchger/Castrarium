-- A series that came from a request and was then deleted from the library: it is not added again until the
-- request is touched again (approved again, completed, ...).
CREATE TABLE library_series_dismissed (
  tmdb_id      BIGINT PRIMARY KEY,
  dismissed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
