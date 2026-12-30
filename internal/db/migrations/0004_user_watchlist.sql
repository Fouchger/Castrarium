-- Per-user "Auto-Request Movies/Series" switches (Seerr's watchlist sync flags). Stored now; they act once requests exist.
ALTER TABLE user_settings
  ADD COLUMN watchlist_sync_movies BOOLEAN NOT NULL DEFAULT false,
  ADD COLUMN watchlist_sync_tv     BOOLEAN NOT NULL DEFAULT false;
