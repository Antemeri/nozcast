-- Per-account favorite podcasts and timestamped episode bookmarks.
CREATE TABLE user_favorites (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    podcast_id INTEGER NOT NULL REFERENCES podcasts (id) ON DELETE RESTRICT,
    created_at TEXT    NOT NULL,
    PRIMARY KEY (user_id, podcast_id)
) STRICT;
CREATE INDEX user_favorites_podcast ON user_favorites (podcast_id);

CREATE TABLE bookmarks (
    id               INTEGER PRIMARY KEY,
    user_id          INTEGER NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    episode_id       INTEGER NOT NULL REFERENCES episodes (id) ON DELETE RESTRICT,
    position_seconds REAL    NOT NULL,
    note             TEXT    NOT NULL DEFAULT '',
    created_at       TEXT    NOT NULL
) STRICT;
CREATE INDEX bookmarks_user_episode ON bookmarks (user_id, episode_id, position_seconds);
CREATE INDEX bookmarks_episode ON bookmarks (episode_id);
