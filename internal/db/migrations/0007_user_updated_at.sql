-- PublicUser.updatedAt was a stand-in for createdAt; give it a real column
-- so profile/permission edits (issue #16) can report an actual value.
ALTER TABLE "user" ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT now();
