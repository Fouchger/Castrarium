-- external_mount lets an admin map an arbitrary host folder (e.g. a
-- separate physical drive like /mnt/TB10a/movies) into the app and/or
-- qbittorrent containers at /data/<name>, without being restricted to a
-- fixed set of categories. Unlike root_folder (which only registers a
-- path already mounted), this table is what makes the path appear inside
-- a container in the first place — see internal/dockerctl's compose
-- override generation.
CREATE TABLE external_mount (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    host_path TEXT NOT NULL,
    mount_app BOOLEAN NOT NULL DEFAULT true,
    mount_qbittorrent BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
