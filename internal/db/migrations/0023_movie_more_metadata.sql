-- More facts about a movie for the Movies page's Options, Sort and Filter: TMDB's rating and popularity and the title in the
-- original language. Filled when a movie is added or its metadata is refreshed; empty until then.
ALTER TABLE library_movies ADD COLUMN rating NUMERIC(3,1);
ALTER TABLE library_movies ADD COLUMN popularity DOUBLE PRECISION;
ALTER TABLE library_movies ADD COLUMN original_title TEXT NOT NULL DEFAULT '';
