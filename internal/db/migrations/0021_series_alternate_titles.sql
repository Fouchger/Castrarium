-- Other names of a series (TMDB's alternative titles), so the Series page search finds "Dune" under the names it is
-- also known by. Filled when a series is added or its metadata is refreshed; empty until then.
ALTER TABLE library_series ADD COLUMN alt_titles TEXT[] NOT NULL DEFAULT '{}';
