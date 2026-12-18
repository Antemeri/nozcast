-- Groups sort the episodes of a podcast that mixes several kinds of shows (a
-- main show, a series, a bonus...). They are an option of the podcast, off by
-- default, and nothing is created without the owner's choice.
ALTER TABLE podcasts ADD COLUMN groups_enabled INTEGER NOT NULL DEFAULT 0 CHECK (groups_enabled IN (0, 1));

-- A group is found by one rule on the titles, see package store (Rule).
CREATE TABLE podcast_groups (
    id            INTEGER PRIMARY KEY,
    podcast_id    INTEGER NOT NULL REFERENCES podcasts (id) ON DELETE RESTRICT,
    name          TEXT NOT NULL,
    rule_kind     TEXT NOT NULL CHECK (rule_kind IN ('bracket', 'before', 'starts', 'ends')),
    rule_value    TEXT NOT NULL,
    -- NULL: the group follows the mode of its podcast.
    download_mode TEXT CHECK (download_mode IN ('auto', 'manual', 'stream')),
    position      INTEGER NOT NULL -- the first group that matches takes the episode
) STRICT;

-- Names are also compared without regard to case and accents, see AddGroups.
CREATE UNIQUE INDEX podcast_groups_name ON podcast_groups (podcast_id, name);

-- The group of an episode, kept up to date when groups are enabled. Deleting a
-- group only empties it: no episode and no file is touched.
ALTER TABLE episodes ADD COLUMN group_id INTEGER REFERENCES podcast_groups (id) ON DELETE SET NULL;
CREATE INDEX episodes_by_group ON episodes (group_id);
