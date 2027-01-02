-- Settings > Tags and Auto Tagging (#451). Tags are one shared list; the items keep their labels (movies, series, artists).
-- tags holds the labels made on the Tags page, so a tag can exist before anything uses it.
CREATE TABLE tags (
  label      TEXT        PRIMARY KEY CHECK (label = lower(btrim(label)) AND label <> ''),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- A rule gives tags to the movies (or series) whose genre, network or year match its conditions.
CREATE TABLE auto_tagging_rules (
  id                      BIGSERIAL PRIMARY KEY,
  name                    TEXT        NOT NULL,
  media_type              TEXT        NOT NULL CHECK (media_type IN ('movie','tv')),
  remove_tags_automatically BOOLEAN   NOT NULL DEFAULT false,
  conditions              JSONB       NOT NULL DEFAULT '[]',
  tags                    TEXT[]      NOT NULL DEFAULT '{}',
  created_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX auto_tagging_rules_name ON auto_tagging_rules (media_type, lower(name));
