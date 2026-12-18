-- A paused podcast is only listed: its feed is not checked and nothing is downloaded.
ALTER TABLE podcasts ADD COLUMN paused INTEGER NOT NULL DEFAULT 0 CHECK (paused IN (0, 1));
