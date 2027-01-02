-- A release may be grabbed again once its earlier download is over (issue #541): only a torrent that is still queued,
-- downloading, stalled or paused counts as a duplicate.
DROP INDEX downloads_live_hash;
CREATE UNIQUE INDEX downloads_live_hash ON downloads (info_hash) WHERE state IN ('queued', 'downloading', 'stalled', 'paused');
