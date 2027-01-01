-- The quality profile of a library series and of a library movie (Settings > Quality Profiles). A new item
-- takes its kind's default; it can be changed when editing or importing.
ALTER TABLE library_series ADD COLUMN profile_id BIGINT REFERENCES quality_profiles(id) ON DELETE SET NULL;
ALTER TABLE library_movies ADD COLUMN profile_id BIGINT REFERENCES quality_profiles(id) ON DELETE SET NULL;
UPDATE library_series SET profile_id = (SELECT id FROM quality_profiles WHERE media_type='tv' AND is_default);
UPDATE library_movies SET profile_id = (SELECT id FROM quality_profiles WHERE media_type='movie' AND is_default);
