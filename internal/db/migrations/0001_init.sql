CREATE TABLE "user" (
    id SERIAL PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    username TEXT,
    password TEXT,
    user_type SMALLINT NOT NULL DEFAULT 2, -- 1 = plex, 2 = local
    plex_id INTEGER UNIQUE,
    plex_username TEXT,
    plex_token TEXT,
    permissions INTEGER NOT NULL DEFAULT 0,
    avatar TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE session (
    id TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX session_user_id_idx ON session(user_id);

-- Singleton settings row, mirroring Seerr's own settings.json shape but
-- persisted in Postgres instead of a config file, per the project's DB choice.
CREATE TABLE settings (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    data JSONB NOT NULL DEFAULT '{}'::jsonb
);

-- "initialized" starts true: the full first-run Setup Wizard (choosing a
-- media server, configuring Radarr/Sonarr, etc.) is out of this rewrite's
-- initial scope, so the app goes straight to /login. The first successful
-- Plex sign-in still bootstraps the admin account, same as upstream.
INSERT INTO settings (id, data) VALUES (1, '{
    "initialized": true,
    "applicationTitle": "Castrarium",
    "applicationUrl": "",
    "localLogin": true,
    "mediaServerLogin": true,
    "newPlexLogin": true,
    "mediaServerType": 1,
    "plexClientIdentifier": "",
    "plexIp": "",
    "plexPort": 32400,
    "plexUseSsl": true,
    "defaultPermissions": 0,
    "locale": "en"
}'::jsonb);
