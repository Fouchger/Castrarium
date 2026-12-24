-- quality_profile is Castrarium's own Radarr-equivalent Quality Profile:
-- a name plus a cutoff quality (one value from the fixed ladder in
-- internal/models/quality.go). Movies below their profile's cutoff show up
-- under Wanted > Cutoff Unmet.
CREATE TABLE quality_profile (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    cutoff TEXT NOT NULL,
    is_default BOOLEAN NOT NULL DEFAULT false
);

INSERT INTO quality_profile (name, cutoff, is_default) VALUES
    ('Any', 'Unknown', true),
    ('HD-1080p', 'WEBDL-1080p', false),
    ('Ultra-HD', 'WEBDL-2160p', false);

-- Replace phase 1's free-text quality_profile column with a real reference.
ALTER TABLE movie_library ADD COLUMN quality_profile_id INTEGER REFERENCES quality_profile(id);
UPDATE movie_library SET quality_profile_id = (SELECT id FROM quality_profile WHERE is_default LIMIT 1);
ALTER TABLE movie_library ALTER COLUMN quality_profile_id SET NOT NULL;
ALTER TABLE movie_library DROP COLUMN quality_profile;
