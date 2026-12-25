-- Generalizes download_history (0016_download_history.sql) to episodes,
-- resolving the design question #251 flagged rather than left open: a
-- row now belongs to a movie OR an episode (never both), same nullable
-- pattern movie_id already uses, rather than a parallel
-- episode_download_history table -- one History feed, one query, no
-- UNION needed at read time.
ALTER TABLE download_history ADD COLUMN episode_id INTEGER REFERENCES episode(id) ON DELETE CASCADE;

CREATE INDEX download_history_episode_id_idx ON download_history(episode_id);
