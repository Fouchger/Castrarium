-- Per-user Discover preferences (issue #16 follow-up correction): mirrors
-- upstream's user.locale/discoverRegion/originalLanguage/streamingRegion
-- columns, so each user's own General Settings page can override the
-- server-wide defaults from the main settings file.
ALTER TABLE "user" ADD COLUMN locale TEXT NOT NULL DEFAULT '';
ALTER TABLE "user" ADD COLUMN discover_region TEXT NOT NULL DEFAULT '';
ALTER TABLE "user" ADD COLUMN original_language TEXT NOT NULL DEFAULT '';
ALTER TABLE "user" ADD COLUMN streaming_region TEXT NOT NULL DEFAULT '';
