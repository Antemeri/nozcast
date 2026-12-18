-- Folder of the podcast in the archive, chosen once and never changed.
ALTER TABLE podcasts ADD COLUMN slug TEXT;
CREATE UNIQUE INDEX podcasts_by_slug ON podcasts (slug);

-- An episode without a row here has never been tried.
CREATE TABLE downloads (
    episode_id      INTEGER PRIMARY KEY REFERENCES episodes (id) ON DELETE RESTRICT,
    status          TEXT NOT NULL CHECK (status IN ('pending', 'done', 'failed')),
    attempts        INTEGER NOT NULL, -- failed attempts
    next_attempt_at TEXT,             -- NULL when it can start at once
    last_error      TEXT NOT NULL,
    base_path       TEXT NOT NULL,    -- relative to the archive, without extension
    audio_path      TEXT NOT NULL,    -- relative to the archive, empty until done
    size            INTEGER NOT NULL,
    sha256          TEXT NOT NULL,
    completed_at    TEXT
) STRICT;
