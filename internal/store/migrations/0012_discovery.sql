-- A podcast looked at from the charts is saved to be listened to, but it is not
-- part of the library until someone subscribes to it: it is a "discovery".
-- Nothing is ever deleted, subscribing is enough to make it part of the library.
ALTER TABLE podcasts ADD COLUMN discovery INTEGER NOT NULL DEFAULT 0 CHECK (discovery IN (0, 1));
