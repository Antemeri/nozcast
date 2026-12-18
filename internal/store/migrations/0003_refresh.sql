-- What the host gave with the feed, sent back to ask for changes only.
ALTER TABLE podcasts ADD COLUMN etag TEXT NOT NULL DEFAULT '';
ALTER TABLE podcasts ADD COLUMN last_modified TEXT NOT NULL DEFAULT '';

-- Failures since the last success, which is last_fetched_at.
ALTER TABLE podcasts ADD COLUMN fetch_failures INTEGER NOT NULL DEFAULT 0;
ALTER TABLE podcasts ADD COLUMN last_error TEXT NOT NULL DEFAULT '';
ALTER TABLE podcasts ADD COLUMN next_fetch_at TEXT; -- only after a failure

-- Other addresses of the podcasts, so that none is added twice.
CREATE TABLE former_feed_urls (
    feed_url   TEXT PRIMARY KEY,
    podcast_id INTEGER NOT NULL REFERENCES podcasts (id) ON DELETE RESTRICT,
    created_at TEXT NOT NULL
) STRICT;
