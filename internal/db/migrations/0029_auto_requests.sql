-- A request made by the Plex watchlist sync (Auto-Request) rather than by the person clicking Request.
ALTER TABLE media_requests ADD COLUMN is_auto BOOLEAN NOT NULL DEFAULT false;
