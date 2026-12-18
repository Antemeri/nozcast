-- A podcast may keep only its most recent copies: in the automatic mode every new episode is downloaded,
-- and the oldest audio files beyond keep_last are removed (see keep.go). 0 keeps everything, as before.
-- Only the audio file goes: the episode, its metadata file, its cover and the snapshots of the feed stay.
ALTER TABLE podcasts ADD COLUMN keep_last INTEGER NOT NULL DEFAULT 0;
-- 1: only the episodes that were listened to to the end are removed, whatever their age.
ALTER TABLE podcasts ADD COLUMN delete_played_only INTEGER NOT NULL DEFAULT 0 CHECK (delete_played_only IN (0, 1));
