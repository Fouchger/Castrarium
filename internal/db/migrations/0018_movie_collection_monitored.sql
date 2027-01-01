-- Library Import offers Radarr's Monitor choices for movies: Movie Only, Movie and Collection, None.
-- "Movie and Collection" is kept here, on the movie, for a movie that belongs to a TMDB collection. Nothing reads it yet:
-- adding the other movies of the collection when metadata refreshes comes with collection handling.
ALTER TABLE library_movies ADD COLUMN IF NOT EXISTS collection_monitored BOOLEAN NOT NULL DEFAULT false;
