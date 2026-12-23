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

-- "initialized" starts false so a fresh install shows the first-run Setup
-- Wizard (web/src/components/Setup), same as upstream: choose Plex, sign
-- in, pick libraries, then land on /login. The wizard's own "Configure
-- Services" step already notes Radarr/Sonarr isn't part of this rewrite
-- yet. The first successful Plex sign-in still bootstraps the admin
-- account either way.
INSERT INTO settings (id, data) VALUES (1, '{
    "initialized": false,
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
