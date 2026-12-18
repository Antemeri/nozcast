-- A podcast is followed or not: "paused" becomes "not subscribed", and nothing
-- is deleted. What was paused before is simply not subscribed.
ALTER TABLE podcasts ADD COLUMN subscribed INTEGER NOT NULL DEFAULT 1 CHECK (subscribed IN (0, 1));
UPDATE podcasts SET subscribed = 1 - paused;
ALTER TABLE podcasts DROP COLUMN paused;

-- auto: the new episodes are downloaded; manual: only those asked for;
-- stream: nothing is downloaded, the episodes are played from their host.
ALTER TABLE podcasts ADD COLUMN download_mode TEXT NOT NULL DEFAULT 'auto' CHECK (download_mode IN ('auto', 'manual', 'stream'));
-- At most this many new episodes are downloaded by check; the others wait for a click.
ALTER TABLE podcasts ADD COLUMN max_new_per_check INTEGER NOT NULL DEFAULT 3;
-- Minutes between two checks of the feed; 0 is the interval of the server.
ALTER TABLE podcasts ADD COLUMN check_every_minutes INTEGER NOT NULL DEFAULT 0;

-- What the owner typed over what the feed says; empty means the feed's.
ALTER TABLE podcasts ADD COLUMN custom_title TEXT NOT NULL DEFAULT '';
ALTER TABLE podcasts ADD COLUMN custom_description TEXT NOT NULL DEFAULT '';
ALTER TABLE podcasts ADD COLUMN custom_author TEXT NOT NULL DEFAULT '';
