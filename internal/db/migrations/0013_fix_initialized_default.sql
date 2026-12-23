-- 0001_init.sql seeded "initialized" as true, which always skipped the
-- first-run Setup Wizard (web/src/components/Setup) even though it's fully
-- built and wired up. Re-enable it for any install that never actually
-- finished setup: if no user has ever been created, nobody could have
-- gone through the wizard's Plex sign-in step, so it's safe to show it now.
UPDATE settings
SET data = jsonb_set(data, '{initialized}', 'false'::jsonb)
WHERE id = 1
  AND (data->>'initialized')::boolean = true
  AND NOT EXISTS (SELECT 1 FROM "user");
