-- Season-level monitoring (#290): new episodes inherit it.
ALTER TABLE season ADD COLUMN monitored BOOLEAN NOT NULL DEFAULT true;

-- Specials are not monitored unless requested.
UPDATE season SET monitored = false WHERE season_number = 0;
UPDATE episode e SET monitored = false FROM season s
WHERE e.season_id = s.id AND s.season_number = 0 AND NOT e.has_file;

-- Nothing used to complete requests. Close the movie ones already fulfilled.
UPDATE media_request r SET status = 5, updated_at = now() FROM media m
WHERE r.media_id = m.id AND r.media_type = 'movie' AND r.status IN (1, 2) AND m.status = 5;
