-- Settings > UI (#452): one row of display settings for the whole instance (dates, times, week, theme, language).
CREATE TABLE ui_settings (
  id         SMALLINT    PRIMARY KEY CHECK (id = 1),
  config     JSONB       NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
