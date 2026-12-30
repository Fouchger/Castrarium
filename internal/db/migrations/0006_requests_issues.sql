-- Title-page features (Seerr): requests, issues, per-user watchlist and the blocklist.
-- Status values are Seerr's. Titles are keyed by (media_type, tmdb_id); there is no separate media table.
CREATE TABLE media_requests (
  id           BIGSERIAL PRIMARY KEY,
  media_type   TEXT     NOT NULL CHECK (media_type IN ('movie','tv')),
  tmdb_id      BIGINT   NOT NULL,
  tvdb_id      BIGINT,
  requested_by BIGINT   NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  modified_by  BIGINT   REFERENCES users(id) ON DELETE SET NULL,
  status       SMALLINT NOT NULL DEFAULT 1,           -- 1 pending, 2 approved, 3 declined, 4 failed, 5 completed
  is_4k        BOOLEAN  NOT NULL DEFAULT false,
  seasons      INT[]    NOT NULL DEFAULT '{}',        -- tv only
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX media_requests_title ON media_requests (media_type, tmdb_id);
CREATE INDEX media_requests_user ON media_requests (requested_by);

CREATE TABLE issues (
  id             BIGSERIAL PRIMARY KEY,
  issue_type     SMALLINT NOT NULL,                   -- 1 video, 2 audio, 3 subtitles, 4 other
  status         SMALLINT NOT NULL DEFAULT 1,         -- 1 open, 2 resolved
  media_type     TEXT     NOT NULL CHECK (media_type IN ('movie','tv')),
  tmdb_id        BIGINT   NOT NULL,
  problem_season  INT NOT NULL DEFAULT 0,
  problem_episode INT NOT NULL DEFAULT 0,
  created_by     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  modified_by    BIGINT REFERENCES users(id) ON DELETE SET NULL,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX issues_title ON issues (media_type, tmdb_id);

CREATE TABLE issue_comments (
  id         BIGSERIAL PRIMARY KEY,
  issue_id   BIGINT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
  user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  message    TEXT   NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX issue_comments_issue ON issue_comments (issue_id);

CREATE TABLE user_watchlist_items (
  id         BIGSERIAL PRIMARY KEY,
  user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  tmdb_id    BIGINT NOT NULL,
  media_type TEXT   NOT NULL CHECK (media_type IN ('movie','tv')),
  title      TEXT   NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (user_id, media_type, tmdb_id)
);

CREATE TABLE media_blocklist (
  id         BIGSERIAL PRIMARY KEY,
  tmdb_id    BIGINT NOT NULL,
  media_type TEXT   NOT NULL CHECK (media_type IN ('movie','tv')),
  title      TEXT   NOT NULL DEFAULT '',
  user_id    BIGINT REFERENCES users(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (media_type, tmdb_id)
);
