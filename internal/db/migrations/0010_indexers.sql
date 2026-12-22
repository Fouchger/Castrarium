-- Indexers: generic Torznab/Newznab-protocol indexer definitions, the first
-- slice of the Indexers module (built against Prowlarr's data model, see
-- issue #75). protocol distinguishes torrent/usenet feeds; settings holds
-- protocol- and implementation-specific extras (e.g. additional query
-- params) as JSONB so new indexer implementations don't need a migration.
CREATE TABLE indexers (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT true,
    protocol TEXT NOT NULL,
    implementation TEXT NOT NULL DEFAULT 'torznab',
    base_url TEXT NOT NULL,
    api_path TEXT NOT NULL DEFAULT '/api',
    api_key TEXT,
    -- Comma-delimited, matching this project's existing convention for
    -- small multi-value fields (see blocklist.blocklisted_tags) rather than
    -- native Postgres arrays.
    categories TEXT NOT NULL DEFAULT '',
    priority INTEGER NOT NULL DEFAULT 25,
    tags TEXT NOT NULL DEFAULT '',
    settings JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
