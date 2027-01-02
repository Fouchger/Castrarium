-- The log of the automatic search (issue #136): one row for each monitored item an RSS sync or a search found releases for,
-- with what was chosen and why the others were not.
CREATE TABLE autosearch_log (
    id         bigserial PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    trigger    text   NOT NULL,                  -- rss, add, manual
    media_type text   NOT NULL,                  -- movie, tv
    item       text   NOT NULL,                  -- the movie or the episode/season, as text
    tmdb_id    bigint,
    candidates integer NOT NULL DEFAULT 0,
    outcome    text   NOT NULL,                  -- grabbed, rejected, skipped, failed
    chosen     text   NOT NULL DEFAULT '',       -- the release grabbed
    reason     text   NOT NULL DEFAULT '',       -- why, in a sentence
    rejected   jsonb  NOT NULL DEFAULT '[]'      -- [{title, reason}], capped
);
CREATE INDEX autosearch_log_created ON autosearch_log (created_at DESC);
