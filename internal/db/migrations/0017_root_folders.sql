-- root_folder is Castrarium's own Radarr-equivalent Root Folder: a path
-- that must already be mounted into the app container (via
-- docker-compose.yml's volumes, same as Radarr itself never creates a
-- Docker mount on its own either), registered here so Library Import and
-- the Add Movie flow can pick where a title's files live. Supports several
-- movie mounts the same way Settings > Downloaders lets the user configure
-- qbittorrent: through a settings page, not a hardcoded path.
CREATE TABLE root_folder (
    id SERIAL PRIMARY KEY,
    path TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO root_folder (path) VALUES ('/data');
