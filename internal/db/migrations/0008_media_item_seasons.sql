-- Which seasons of a series the media server holds (filled by the library scan), so a series that has only some
-- of its seasons reads as partially available. episode_count is 0 when the server did not say.
CREATE TABLE media_item_seasons (
  media_item_id BIGINT  NOT NULL REFERENCES media_items(id) ON DELETE CASCADE,
  season_number INT     NOT NULL,
  episode_count INT     NOT NULL DEFAULT 0,
  PRIMARY KEY (media_item_id, season_number)
);

-- The seasons TMDB lists for a series (specials left out), kept to compare against the library in SQL.
CREATE TABLE tv_season_totals (
  tmdb_id    BIGINT      PRIMARY KEY,
  seasons    INT[]       NOT NULL DEFAULT '{}',
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
