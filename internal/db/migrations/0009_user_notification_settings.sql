-- Per-user notification preferences (issue #64), mirroring upstream's
-- UserSettings entity fields used by the Notifications settings tab.
ALTER TABLE "user" ADD COLUMN discord_ids JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE "user" ADD COLUMN pushbullet_access_token TEXT NOT NULL DEFAULT '';
ALTER TABLE "user" ADD COLUMN pushover_application_token TEXT NOT NULL DEFAULT '';
ALTER TABLE "user" ADD COLUMN pushover_user_key TEXT NOT NULL DEFAULT '';
ALTER TABLE "user" ADD COLUMN pushover_sound TEXT NOT NULL DEFAULT '';
ALTER TABLE "user" ADD COLUMN telegram_chat_id TEXT NOT NULL DEFAULT '';
ALTER TABLE "user" ADD COLUMN telegram_message_thread_id TEXT NOT NULL DEFAULT '';
ALTER TABLE "user" ADD COLUMN telegram_send_silently BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE "user" ADD COLUMN notification_types JSONB NOT NULL DEFAULT '{}'::jsonb;
