-- Playlists: ordered lists of episodes that a person makes for themselves. A playlist
-- belongs to one account; deleting one removes the list, never an episode or a file.
CREATE TABLE playlists (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    name       TEXT    NOT NULL,
    created_at TEXT    NOT NULL,
    UNIQUE (user_id, name)
) STRICT;

CREATE TABLE playlist_items (
    playlist_id INTEGER NOT NULL REFERENCES playlists (id) ON DELETE CASCADE,
    episode_id  INTEGER NOT NULL REFERENCES episodes (id) ON DELETE RESTRICT,
    place       INTEGER NOT NULL,
    PRIMARY KEY (playlist_id, episode_id)
) STRICT;
CREATE INDEX playlist_items_episode ON playlist_items (episode_id);
