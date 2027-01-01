-- Castrarium's own quality profiles. A profile is a named choice for a kind of request; the rules a
-- profile applies to a download come with the downloader (#281). A request can name the profile it wants.
CREATE TABLE quality_profiles (
  id         BIGSERIAL PRIMARY KEY,
  media_type TEXT        NOT NULL CHECK (media_type IN ('movie','tv')),
  name       TEXT        NOT NULL,
  is_default BOOLEAN     NOT NULL DEFAULT false,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX quality_profiles_name ON quality_profiles (media_type, lower(name));
CREATE UNIQUE INDEX quality_profiles_default ON quality_profiles (media_type) WHERE is_default;

ALTER TABLE media_requests ADD COLUMN profile_id BIGINT REFERENCES quality_profiles(id) ON DELETE SET NULL;
