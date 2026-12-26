-- Password reset tokens for /resetpassword (#292): the frontend already
-- linked to this page, but there was no backend support for it at all.
ALTER TABLE "user" ADD COLUMN reset_password_guid TEXT UNIQUE;
ALTER TABLE "user" ADD COLUMN reset_password_expires_at TIMESTAMPTZ;
