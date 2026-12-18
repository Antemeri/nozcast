-- What the feeds of Podcasting 2.0 give besides the audio: the address of the
-- chapters of an episode and of its transcript. An episode without them shows nothing.
ALTER TABLE episodes ADD COLUMN chapters_url    TEXT NOT NULL DEFAULT '';
ALTER TABLE episodes ADD COLUMN transcript_url  TEXT NOT NULL DEFAULT '';
ALTER TABLE episodes ADD COLUMN transcript_type TEXT NOT NULL DEFAULT ''; -- MIME type, e.g. text/vtt

-- The files themselves are asked for when someone opens the episode, then
-- kept as the host sent them. The address is kept with them: a feed that
-- changes it makes the file be asked for again.
CREATE TABLE episode_chapters (
    episode_id INTEGER PRIMARY KEY REFERENCES episodes (id) ON DELETE RESTRICT,
    url        TEXT NOT NULL,
    body       TEXT NOT NULL,
    fetched_at TEXT NOT NULL
) STRICT;

CREATE TABLE episode_transcripts (
    episode_id INTEGER PRIMARY KEY REFERENCES episodes (id) ON DELETE RESTRICT,
    url        TEXT NOT NULL,
    type       TEXT NOT NULL,
    body       TEXT NOT NULL,
    fetched_at TEXT NOT NULL
) STRICT;
