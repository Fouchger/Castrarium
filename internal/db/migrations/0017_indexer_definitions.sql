-- Indexers that are described by a definition (internal/cardigann) instead of a Torznab/Newznab address.
-- definition_id names the definition; settings_enc holds the user's settings for it (username, password, cookie, ...) as
-- sealed JSON, because most of them are secrets. base_url is the site address chosen from the definition's links, or empty
-- for the first working one.
ALTER TABLE indexers DROP CONSTRAINT indexers_protocol_check;
ALTER TABLE indexers ADD CONSTRAINT indexers_protocol_check CHECK (protocol IN ('torznab', 'newznab', 'cardigann'));
ALTER TABLE indexers ADD COLUMN definition_id TEXT NOT NULL DEFAULT '';
ALTER TABLE indexers ADD COLUMN settings_enc TEXT NOT NULL DEFAULT '';
