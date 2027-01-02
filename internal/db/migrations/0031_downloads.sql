-- The download pipeline (issue #505, slice of #137): what Castrarium has sent to qBittorrent, what happened to it, and
-- the releases an indexer search returned a moment ago (so a grab can name one without the browser ever holding its
-- download link, which carries the indexer's API key).

CREATE TABLE downloads (
    id           bigserial PRIMARY KEY,
    media_type   text        NOT NULL CHECK (media_type IN ('movie', 'tv', 'music')),
    tmdb_id      bigint,
    title        text        NOT NULL,                  -- the release title
    indexer_id   bigint,
    indexer      text        NOT NULL DEFAULT '',
    protocol     text        NOT NULL DEFAULT 'torrent',
    info_hash    text        NOT NULL,                  -- lower case hex
    category     text        NOT NULL DEFAULT '',
    state        text        NOT NULL DEFAULT 'queued'
                 CHECK (state IN ('queued', 'downloading', 'stalled', 'paused', 'completed', 'importing', 'imported', 'failed', 'removed')),
    progress     real        NOT NULL DEFAULT 0,
    size         bigint      NOT NULL DEFAULT 0,
    save_path    text        NOT NULL DEFAULT '',       -- as qBittorrent sees it
    error        text        NOT NULL DEFAULT '',
    requested_by bigint REFERENCES users(id) ON DELETE SET NULL,
    added_at     timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    updated_at   timestamptz NOT NULL DEFAULT now()
);
-- One live download per torrent; a failed or removed one may be grabbed again.
CREATE UNIQUE INDEX downloads_live_hash ON downloads (info_hash) WHERE state NOT IN ('failed', 'removed');
CREATE INDEX downloads_state ON downloads (state);

CREATE TABLE download_history (
    id          bigserial PRIMARY KEY,
    download_id bigint REFERENCES downloads(id) ON DELETE SET NULL,
    event       text        NOT NULL,                   -- grabbed, completed, failed, removed, imported
    title       text        NOT NULL,
    media_type  text        NOT NULL,
    tmdb_id     bigint,
    indexer     text        NOT NULL DEFAULT '',
    details     text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX download_history_created ON download_history (created_at DESC);

CREATE TABLE recent_releases (
    indexer_id    bigint      NOT NULL,
    guid          text        NOT NULL,
    result        jsonb       NOT NULL,                 -- the release as the search returned it, without its download link
    download_enc  text        NOT NULL DEFAULT '',      -- the download link, sealed
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (indexer_id, guid)
);
CREATE INDEX recent_releases_created ON recent_releases (created_at);
