-- Titles found by scanning the media server's libraries.
CREATE TABLE media_items (
    id          bigserial PRIMARY KEY,
    source      text        NOT NULL,                 -- plex | jellyfin
    external_id text        NOT NULL,                 -- the media server's id for the title
    library_id  text        NOT NULL,
    media_type  text        NOT NULL,                 -- movie | tv
    title       text        NOT NULL,
    year        integer,
    tmdb_id     bigint,
    tvdb_id     bigint,
    imdb_id     text,
    added_at    timestamptz,
    scanned_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (source, external_id)
);
CREATE INDEX media_items_tmdb ON media_items (tmdb_id) WHERE tmdb_id IS NOT NULL;
CREATE INDEX media_items_library ON media_items (source, library_id);
