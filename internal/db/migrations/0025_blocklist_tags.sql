-- Titles blocklisted because of a keyword tag (Settings > General > Blocklisted Tags) carry the tag ids as ",id,id,".
-- A NULL value is a title blocklisted by hand, which the tag job never touches.
ALTER TABLE media_blocklist ADD COLUMN tags TEXT;
