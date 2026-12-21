-- Per-user personal podcast folders (collections).
-- A podcast can belong to zero, one, or several folders per account.
-- Deleting a folder cascades only folder membership and never touches podcasts or audio.
CREATE TABLE podcast_folders (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name       TEXT NOT NULL,
    position   INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
) STRICT;

CREATE INDEX podcast_folders_user ON podcast_folders (user_id, position, id);

CREATE TABLE podcast_folder_items (
    folder_id  INTEGER NOT NULL REFERENCES podcast_folders(id) ON DELETE CASCADE,
    podcast_id INTEGER NOT NULL REFERENCES podcasts(id) ON DELETE RESTRICT,
    added_at   TEXT NOT NULL,
    PRIMARY KEY (folder_id, podcast_id)
) STRICT;

CREATE INDEX podcast_folder_items_podcast ON podcast_folder_items (podcast_id);
