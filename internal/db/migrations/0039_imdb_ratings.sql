-- IMDb ratings from Castrarium's own table (#341). The rows come from IMDb's public non-commercial dataset title.ratings.tsv.gz,
-- imported once a day at most; imdb_ratings_state remembers what was imported and how the last check went.
CREATE TABLE imdb_ratings (
  tconst TEXT         PRIMARY KEY,
  rating NUMERIC(3,1) NOT NULL,
  votes  INT          NOT NULL
);

CREATE TABLE imdb_ratings_state (
  id            SMALLINT    PRIMARY KEY CHECK (id = 1),
  etag          TEXT        NOT NULL DEFAULT '',
  last_modified TEXT        NOT NULL DEFAULT '',
  checked_at    TIMESTAMPTZ,            -- the last time the file was asked for, whatever the answer
  imported_at   TIMESTAMPTZ,            -- the last time rows were loaded
  row_count     BIGINT      NOT NULL DEFAULT 0,
  last_error    TEXT        NOT NULL DEFAULT ''
);
