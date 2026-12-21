-- Per-account intro/outro skip preferences per podcast.
CREATE TABLE user_podcast_prefs (
    user_id            INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    podcast_id         INTEGER NOT NULL REFERENCES podcasts(id) ON DELETE RESTRICT,
    skip_intro_seconds INTEGER NOT NULL DEFAULT 0,
    skip_outro_seconds INTEGER NOT NULL DEFAULT 0,
    updated_at         TEXT NOT NULL,
    PRIMARY KEY (user_id, podcast_id)
) STRICT;
