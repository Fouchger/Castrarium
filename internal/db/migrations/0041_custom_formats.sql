-- Custom Formats (issue #447): named scoring rules on release attributes, shared by movies and series, and the scores a
-- quality profile gives them (as Sonarr and Radarr do). A format is a list of specifications; see internal/server/custom_formats.go.
CREATE TABLE custom_formats (
  id                   BIGSERIAL   PRIMARY KEY,
  name                 TEXT        NOT NULL,
  include_when_renaming BOOLEAN    NOT NULL DEFAULT false,
  specs                JSONB       NOT NULL DEFAULT '[]',
  created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX custom_formats_name ON custom_formats (lower(name));

ALTER TABLE quality_profiles
  ADD COLUMN format_scores        JSONB   NOT NULL DEFAULT '{}',   -- custom format id (as text) -> score
  ADD COLUMN min_format_score     INTEGER NOT NULL DEFAULT 0,
  ADD COLUMN cutoff_format_score  INTEGER NOT NULL DEFAULT 0;
