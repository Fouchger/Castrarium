-- series_library is Castrarium's own Sonarr-equivalent library — the TV
-- counterpart to movie_library (see 0014_movie_library.sql), a title the
-- user has told Castrarium to manage, independent of Seerr-style request
-- tracking (media/media_request). Unlike movie_library's own history,
-- this starts by referencing quality_profile directly (that entity
-- already exists by the time this table does) rather than repeating
-- movie_library's free-text-first phase. root_folder stays free-text,
-- matching movie_library's own current shape (root_folder the table is
-- just the list of valid choices, not a real FK) rather than inventing a
-- different convention for the one new table.
--
-- No season/episode tracking yet (see issue #251) -- this phase tracks a
-- series as a single library entry, the same granularity #195 gave movies
-- before #200 added the rest.
CREATE TABLE series_library (
    id SERIAL PRIMARY KEY,
    tmdb_id INTEGER NOT NULL UNIQUE,
    title TEXT NOT NULL,
    year INTEGER,
    poster_path TEXT,
    monitored BOOLEAN NOT NULL DEFAULT true,
    quality_profile_id INTEGER NOT NULL REFERENCES quality_profile(id),
    root_folder TEXT NOT NULL DEFAULT '',
    added_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
