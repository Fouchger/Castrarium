-- Root folders previously carried no tag saying whether they hold movies,
-- TV series, or something else, so Library Import and auto-approval had to
-- guess (see internal/httpapi/root_folder_default.go's name-hint
-- heuristic). 'other' is the default for every folder registered before
-- this migration, so existing installs keep working unchanged until the
-- admin tags them under Settings > Root Folders.
ALTER TABLE root_folder
    ADD COLUMN media_type TEXT NOT NULL DEFAULT 'other'
    CHECK (media_type IN ('movie', 'tv', 'other'));
