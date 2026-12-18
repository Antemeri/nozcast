-- When a feed started to fail without a good check since, and when that was announced (once).
-- Both are cleared by the next good check. Nothing is deleted: this is only to tell the owner
-- that a feed seems gone, while the copies of its episodes are still on the disk.
ALTER TABLE podcasts ADD COLUMN failing_since TEXT;
ALTER TABLE podcasts ADD COLUMN alerted_at TEXT;
