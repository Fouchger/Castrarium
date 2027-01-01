-- Music Library Import, "import now, match later". An artist made from the tags of its files exists at once and its
-- MusicBrainz details are filled in later by a background worker (match_state says how that is going); a folder without
-- usable tags waits in library_match_queue until the worker has found its artist on MusicBrainz.
ALTER TABLE library_artists
  ADD COLUMN match_state    TEXT        NOT NULL DEFAULT 'ready' CHECK (match_state IN ('ready', 'matching', 'busy', 'blocked', 'timeout', 'notfound')),
  ADD COLUMN match_note     TEXT        NOT NULL DEFAULT '',
  ADD COLUMN match_attempts INT         NOT NULL DEFAULT 0,
  ADD COLUMN match_next_at  TIMESTAMPTZ;

CREATE TABLE library_match_queue (
  id                 BIGSERIAL   PRIMARY KEY,
  root_folder_id     BIGINT      NOT NULL REFERENCES root_folders(id) ON DELETE CASCADE,
  path               TEXT        NOT NULL UNIQUE,
  name               TEXT        NOT NULL,
  monitor            TEXT        NOT NULL DEFAULT 'all',
  monitor_new_albums TEXT        NOT NULL DEFAULT 'all' CHECK (monitor_new_albums IN ('all', 'none')),
  state              TEXT        NOT NULL DEFAULT 'matching' CHECK (state IN ('matching', 'busy', 'nomatch', 'blocked', 'timeout')),
  attempts           INT         NOT NULL DEFAULT 0,
  next_try_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_reason        TEXT        NOT NULL DEFAULT '',
  added_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);
