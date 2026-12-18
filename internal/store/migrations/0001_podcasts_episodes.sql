-- Dates are RFC 3339 text in UTC, so that text order is date order.
CREATE TABLE podcasts (
    id              INTEGER PRIMARY KEY,
    feed_url        TEXT NOT NULL UNIQUE,
    title           TEXT NOT NULL,
    description     TEXT NOT NULL,
    author          TEXT NOT NULL,
    link            TEXT NOT NULL,
    language        TEXT NOT NULL,
    image_url       TEXT NOT NULL,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    last_fetched_at TEXT NOT NULL
) STRICT;

CREATE TABLE episodes (
    id               INTEGER PRIMARY KEY,
    podcast_id       INTEGER NOT NULL REFERENCES podcasts (id) ON DELETE RESTRICT,
    identity         TEXT NOT NULL, -- feed GUID, or a hash of the enclosure URL
    guid             TEXT NOT NULL,
    title            TEXT NOT NULL,
    description      TEXT NOT NULL,
    link             TEXT NOT NULL,
    published_at     TEXT,             -- NULL when missing or unreadable
    duration_seconds INTEGER NOT NULL, -- 0 when unknown
    episode_type     TEXT NOT NULL,
    season           INTEGER,
    number           INTEGER,
    image_url        TEXT NOT NULL,
    enclosure_url    TEXT NOT NULL,
    enclosure_type   TEXT NOT NULL,
    enclosure_length INTEGER NOT NULL, -- 0 when unknown
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    UNIQUE (podcast_id, identity)
) STRICT;

CREATE INDEX episodes_by_date ON episodes (podcast_id, published_at DESC);
