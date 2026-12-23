-- MediaStatus: 1=UNKNOWN, 2=PENDING, 3=PROCESSING, 4=PARTIALLY_AVAILABLE,
-- 5=AVAILABLE, 6=BLOCKLISTED, 7=DELETED (mirrors upstream's MediaStatus enum).
CREATE TABLE media (
    id SERIAL PRIMARY KEY,
    media_type TEXT NOT NULL, -- 'movie' | 'tv'
    tmdb_id INTEGER NOT NULL,
    status SMALLINT NOT NULL DEFAULT 1,
    status4k SMALLINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (media_type, tmdb_id)
);

-- MediaRequestStatus: 1=PENDING, 2=APPROVED, 3=DECLINED, 4=FAILED, 5=COMPLETED.
CREATE TABLE media_request (
    id SERIAL PRIMARY KEY,
    media_id INTEGER NOT NULL REFERENCES media(id) ON DELETE CASCADE,
    media_type TEXT NOT NULL, -- 'movie' | 'tv'
    status SMALLINT NOT NULL DEFAULT 1,
    is4k BOOLEAN NOT NULL DEFAULT false,
    seasons JSONB, -- array of season numbers, tv only
    requested_by_id INTEGER NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    modified_by_id INTEGER REFERENCES "user"(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX media_request_media_id_idx ON media_request(media_id);
CREATE INDEX media_request_requested_by_idx ON media_request(requested_by_id);

CREATE TABLE watchlist_item (
    id SERIAL PRIMARY KEY,
    tmdb_id INTEGER NOT NULL,
    media_type TEXT NOT NULL,
    title TEXT NOT NULL,
    user_id INTEGER NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tmdb_id, media_type, user_id)
);
