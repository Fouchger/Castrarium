-- Castrarium's own music library (the part of Lidarr that is not downloading). One row per artist, its albums
-- (MusicBrainz release groups), their tracks (read the first time an album is opened) and the files found on disk
-- under the artist's folder. Metadata comes from MusicBrainz; cover art is the release group's id on the Cover Art Archive.
CREATE TABLE library_artists (
  id                 BIGSERIAL    PRIMARY KEY,
  mbid               TEXT         NOT NULL UNIQUE,
  name               TEXT         NOT NULL,
  sort_name          TEXT         NOT NULL DEFAULT '',
  disambiguation     TEXT         NOT NULL DEFAULT '',
  artist_type        TEXT         NOT NULL DEFAULT '',
  overview           TEXT         NOT NULL DEFAULT '',
  status             TEXT         NOT NULL DEFAULT 'continuing' CHECK (status IN ('continuing', 'ended')),
  genres             TEXT[]       NOT NULL DEFAULT '{}',
  rating             NUMERIC(4,1) NOT NULL DEFAULT 0,
  rating_votes       INT          NOT NULL DEFAULT 0,
  country            TEXT         NOT NULL DEFAULT '',
  begin_year         INT          NOT NULL DEFAULT 0,
  end_year           INT          NOT NULL DEFAULT 0,
  cover_mbid         TEXT         NOT NULL DEFAULT '',
  monitored          BOOLEAN      NOT NULL DEFAULT true,
  monitor_new_albums TEXT         NOT NULL DEFAULT 'all' CHECK (monitor_new_albums IN ('all', 'none')),
  root_folder_id     BIGINT       REFERENCES root_folders(id) ON DELETE RESTRICT,
  path               TEXT,
  tags               TEXT[]       NOT NULL DEFAULT '{}',
  source             TEXT         NOT NULL DEFAULT 'manual' CHECK (source IN ('import', 'request', 'manual')),
  added_at           TIMESTAMPTZ  NOT NULL DEFAULT now(),
  last_scan_at       TIMESTAMPTZ,
  metadata_at        TIMESTAMPTZ
);
CREATE INDEX library_artists_root ON library_artists (root_folder_id);
CREATE UNIQUE INDEX library_artists_path ON library_artists (path) WHERE path IS NOT NULL;
CREATE INDEX library_artists_sort ON library_artists (sort_name);

CREATE TABLE library_albums (
  id              BIGSERIAL    PRIMARY KEY,
  artist_id       BIGINT       NOT NULL REFERENCES library_artists(id) ON DELETE CASCADE,
  mbid            TEXT         NOT NULL,
  title           TEXT         NOT NULL,
  primary_type    TEXT         NOT NULL DEFAULT 'Album',
  secondary_types TEXT[]       NOT NULL DEFAULT '{}',
  release_date    DATE,
  rating          NUMERIC(4,1) NOT NULL DEFAULT 0,
  rating_votes    INT          NOT NULL DEFAULT 0,
  genres          TEXT[]       NOT NULL DEFAULT '{}',
  cover_mbid      TEXT         NOT NULL DEFAULT '',
  monitored       BOOLEAN      NOT NULL DEFAULT true,
  tracks_fetched  BOOLEAN      NOT NULL DEFAULT false,
  duration_ms     BIGINT       NOT NULL DEFAULT 0,
  UNIQUE (artist_id, mbid)
);
CREATE INDEX library_albums_artist ON library_albums (artist_id, release_date);

CREATE TABLE library_tracks (
  id          BIGSERIAL PRIMARY KEY,
  album_id    BIGINT    NOT NULL REFERENCES library_albums(id) ON DELETE CASCADE,
  artist_id   BIGINT    NOT NULL REFERENCES library_artists(id) ON DELETE CASCADE,
  mbid        TEXT      NOT NULL DEFAULT '',
  disc        INT       NOT NULL DEFAULT 1,
  number      INT       NOT NULL,
  title       TEXT      NOT NULL DEFAULT '',
  duration_ms INT       NOT NULL DEFAULT 0,
  UNIQUE (album_id, disc, number)
);

-- One row per audio file. disc and number come from the file name; track_id is set when the album's tracklist
-- has a track with that disc and number (it is filled in when the tracklist is read).
CREATE TABLE library_track_files (
  id            BIGSERIAL   PRIMARY KEY,
  artist_id     BIGINT      NOT NULL REFERENCES library_artists(id) ON DELETE CASCADE,
  album_id      BIGINT      NOT NULL REFERENCES library_albums(id) ON DELETE CASCADE,
  track_id      BIGINT      REFERENCES library_tracks(id) ON DELETE SET NULL,
  disc          INT         NOT NULL DEFAULT 1,
  number        INT         NOT NULL,
  relative_path TEXT        NOT NULL,
  size          BIGINT      NOT NULL DEFAULT 0,
  quality       TEXT        NOT NULL DEFAULT 'Unknown',
  date_added    TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (artist_id, relative_path)
);
CREATE INDEX library_track_files_album ON library_track_files (album_id);
