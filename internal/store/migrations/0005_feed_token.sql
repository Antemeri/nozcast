-- Secret part of the address of the local feed. It is kept readable, because
-- the address has to be shown again.
ALTER TABLE podcasts ADD COLUMN feed_token TEXT;
CREATE UNIQUE INDEX podcasts_by_feed_token ON podcasts (feed_token);
