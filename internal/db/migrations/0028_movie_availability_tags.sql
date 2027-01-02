-- Radarr's Minimum Availability (announced, inCinemas, released) and tags on movies, as series already have them.
ALTER TABLE library_movies
  ADD COLUMN minimum_availability TEXT   NOT NULL DEFAULT 'announced' CHECK (minimum_availability IN ('announced', 'inCinemas', 'released')),
  ADD COLUMN tags                 TEXT[] NOT NULL DEFAULT '{}';
