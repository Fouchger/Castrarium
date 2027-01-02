-- How long a download has left and how fast it goes, as qBittorrent reports them (issue #514: Time Left on the Queue page).
-- eta is in seconds, -1 while unknown (not downloading, or no speed yet).
ALTER TABLE downloads ADD COLUMN eta integer NOT NULL DEFAULT -1, ADD COLUMN speed bigint NOT NULL DEFAULT 0;
