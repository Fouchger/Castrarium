-- Releases that must not be grabbed again (issue #506, slice S2b of #137): a download that failed, or one the user removed
-- from the queue with "blocklist". The next grab of the same torrent is refused. This is not the title blocklist of Discover
-- (media_blocklist), which hides titles; this one names single releases.

CREATE TABLE release_blocklist (
    id          bigserial PRIMARY KEY,
    info_hash   text        NOT NULL UNIQUE,            -- lower case hex
    title       text        NOT NULL,                   -- the release title
    media_type  text        NOT NULL CHECK (media_type IN ('movie', 'tv', 'music')),
    tmdb_id     bigint,
    indexer     text        NOT NULL DEFAULT '',
    reason      text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX release_blocklist_created ON release_blocklist (created_at DESC);
