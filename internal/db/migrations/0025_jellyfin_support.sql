-- Jellyfin media server support (#296): mirrors the plex_id/plex_username/
-- plex_token columns the user table already has for Plex accounts.
ALTER TABLE "user" ADD COLUMN jellyfin_id TEXT UNIQUE;
ALTER TABLE "user" ADD COLUMN jellyfin_username TEXT;
ALTER TABLE "user" ADD COLUMN jellyfin_token TEXT;
