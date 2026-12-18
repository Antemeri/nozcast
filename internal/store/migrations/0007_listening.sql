-- Where the listener is in each episode.
CREATE TABLE listening (
    episode_id       INTEGER PRIMARY KEY REFERENCES episodes (id) ON DELETE RESTRICT,
    position_seconds REAL NOT NULL,
    duration_seconds REAL NOT NULL, -- measured by the player, 0 when unknown
    played           INTEGER NOT NULL CHECK (played IN (0, 1)),
    updated_at       TEXT NOT NULL, -- when it was listened to, according to the app
    revision         INTEGER NOT NULL UNIQUE -- order in which the server learnt it
) STRICT;

-- Episodes to listen to next.
CREATE TABLE play_queue (
    episode_id INTEGER PRIMARY KEY REFERENCES episodes (id) ON DELETE RESTRICT,
    place      INTEGER NOT NULL
) STRICT;
