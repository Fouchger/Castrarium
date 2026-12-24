-- movie_library is Castrarium's own Radarr-equivalent library — a title the
-- user has told Castrarium to manage, independent of Seerr-style request
-- tracking (media/media_request). quality_profile and root_folder are
-- free-text for this phase (dashboard only, see issue #195); a later phase
-- replaces them with real Quality Profile and Root Folder entities.
CREATE TABLE movie_library (
    id SERIAL PRIMARY KEY,
    tmdb_id INTEGER NOT NULL UNIQUE,
    title TEXT NOT NULL,
    year INTEGER,
    poster_path TEXT,
    monitored BOOLEAN NOT NULL DEFAULT true,
    quality_profile TEXT NOT NULL DEFAULT 'Any',
    root_folder TEXT NOT NULL DEFAULT '',
    has_file BOOLEAN NOT NULL DEFAULT false,
    file_quality TEXT,
    added_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
