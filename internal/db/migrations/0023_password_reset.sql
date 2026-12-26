-- Password recovery links (#292). Only a hash of the link's token is stored.
ALTER TABLE "user" ADD COLUMN reset_password_hash TEXT;
ALTER TABLE "user" ADD COLUMN reset_password_expires TIMESTAMPTZ;
