-- season/episode give series_library (0019_series_library.sql) the
-- episode-level granularity movie_library never needed (see issue #251):
-- a monitored *series* isn't itself "missing" or "cutoff unmet" -- its
-- individual episodes are, same as Radarr tracks per-movie but Sonarr
-- tracks per-episode. Populated from TMDB when a series is added (see
-- internal/httpapi/series_handlers.go's syncSeriesEpisodes), not
-- maintained by hand.
CREATE TABLE season (
    id SERIAL PRIMARY KEY,
    series_id INTEGER NOT NULL REFERENCES series_library(id) ON DELETE CASCADE,
    season_number INTEGER NOT NULL,
    UNIQUE (series_id, season_number)
);

CREATE TABLE episode (
    id SERIAL PRIMARY KEY,
    season_id INTEGER NOT NULL REFERENCES season(id) ON DELETE CASCADE,
    episode_number INTEGER NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    air_date DATE,
    monitored BOOLEAN NOT NULL DEFAULT true,
    has_file BOOLEAN NOT NULL DEFAULT false,
    file_quality TEXT,
    UNIQUE (season_id, episode_number)
);

CREATE INDEX episode_season_id_idx ON episode(season_id);
