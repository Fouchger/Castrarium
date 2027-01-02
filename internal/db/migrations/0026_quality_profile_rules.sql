-- What a quality profile asks of a download: the qualities it allows (ordered, with groups), whether a better
-- release may replace a file, and the quality at which upgrading stops. items is the list as Radarr and Sonarr
-- keep it; NULL (a profile made before this) reads as the stock "Any".
ALTER TABLE quality_profiles
  ADD COLUMN upgrade_allowed BOOLEAN NOT NULL DEFAULT false,
  ADD COLUMN cutoff          INTEGER NOT NULL DEFAULT 0,
  ADD COLUMN items           JSONB;
