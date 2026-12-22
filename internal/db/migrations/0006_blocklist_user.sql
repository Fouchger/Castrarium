-- Tracks which admin manually blocklisted a title (NULL for a tag-sourced
-- entry, matching upstream's Blocklist.user relation being optional).
ALTER TABLE blocklist ADD COLUMN user_id INTEGER REFERENCES "user"(id) ON DELETE SET NULL;
