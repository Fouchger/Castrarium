-- 0001_init.sql seeded mediaServerType as 4 (NOT_CONFIGURED) instead of 1
-- (PLEX). This app is Plex-only with no setup wizard, so that mismatch
-- made the login page's Plex OAuth button never render for any install
-- that hadn't since changed the setting from Settings > General. Fix it
-- for any settings row still left at that wrong default.
UPDATE settings
SET data = jsonb_set(data, '{mediaServerType}', '1'::jsonb)
WHERE id = 1 AND (data->>'mediaServerType')::int = 4;
