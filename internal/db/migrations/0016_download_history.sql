-- download_history is Castrarium's own Radarr-equivalent History: one row
-- per grab/import/failure event, mirroring Radarr's Activity > History.
CREATE TABLE download_history (
    id SERIAL PRIMARY KEY,
    movie_id INTEGER REFERENCES movie_library(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL, -- 'grabbed' | 'imported' | 'failed'
    source_title TEXT NOT NULL,
    quality TEXT NOT NULL DEFAULT 'Unknown',
    torrent_hash TEXT,
    indexer_name TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX download_history_movie_id_idx ON download_history(movie_id);
CREATE INDEX download_history_created_at_idx ON download_history(created_at DESC);
