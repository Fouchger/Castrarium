-- Indexer history: one row per query issued to an indexer (test, manual
-- search, or future automated search), mirroring Prowlarr's History page.
CREATE TABLE indexer_history (
    id SERIAL PRIMARY KEY,
    indexer_id INTEGER NOT NULL REFERENCES indexers(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL,
    query TEXT,
    categories TEXT NOT NULL DEFAULT '',
    success BOOLEAN NOT NULL,
    error_message TEXT,
    elapsed_ms INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX indexer_history_created_at_idx ON indexer_history (created_at DESC);
