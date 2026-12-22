-- Per-season availability tracking (upstream's Season entity, trimmed):
-- lets a single season of a show be PENDING/PROCESSING/AVAILABLE
-- independently of the show's own overall status/status4k.
CREATE TABLE media_season (
    id SERIAL PRIMARY KEY,
    media_id INTEGER NOT NULL REFERENCES media(id) ON DELETE CASCADE,
    season_number INTEGER NOT NULL,
    status SMALLINT NOT NULL DEFAULT 1,
    status4k SMALLINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (media_id, season_number)
);
