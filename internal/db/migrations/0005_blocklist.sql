-- Blocklist (upstream's Blocklist entity): media manually blocklisted by an
-- admin, or added by the Process Blocklisted Tags job. blocklisted_tags is
-- a comma-delimited list of keyword IDs (NULL for a manual blocklist entry,
-- matching upstream's convention of only tag-sourced entries carrying tags).
CREATE TABLE blocklist (
    id SERIAL PRIMARY KEY,
    tmdb_id INTEGER NOT NULL,
    media_type TEXT NOT NULL,
    title TEXT NOT NULL,
    blocklisted_tags TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tmdb_id, media_type)
);
