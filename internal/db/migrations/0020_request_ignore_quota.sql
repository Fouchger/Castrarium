-- Seerr: a request made with the quota bypass is not counted against the requester's request limit.
ALTER TABLE media_requests ADD COLUMN ignore_quota BOOLEAN NOT NULL DEFAULT false;
