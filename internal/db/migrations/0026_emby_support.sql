-- Emby media server support (#297): mirrors the plex_id/jellyfin_id-style
-- columns the user table already has for Plex and Jellyfin accounts.
ALTER TABLE "user" ADD COLUMN emby_id TEXT UNIQUE;
ALTER TABLE "user" ADD COLUMN emby_username TEXT;
ALTER TABLE "user" ADD COLUMN emby_token TEXT;
