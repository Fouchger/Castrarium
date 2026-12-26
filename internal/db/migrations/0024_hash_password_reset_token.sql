-- Reset tokens are now stored as SHA-256 digests. Outstanding links were saved
-- as plain text and can no longer match, so drop them.
UPDATE "user" SET reset_password_guid = NULL, reset_password_expires_at = NULL;
