-- Per-user dismissed ("ignored") episodes for inbox triage.
-- Kept strictly separate from listening and listening_sessions so dismissing
-- an episode never pollutes listening history or statistics and never deletes audio.
CREATE TABLE dismissed_episodes (
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    episode_id   INTEGER NOT NULL REFERENCES episodes(id) ON DELETE RESTRICT,
    dismissed_at TEXT NOT NULL,
    PRIMARY KEY (user_id, episode_id)
) STRICT;

CREATE INDEX dismissed_episodes_episode ON dismissed_episodes (episode_id);
CREATE INDEX dismissed_episodes_user_at ON dismissed_episodes (user_id, dismissed_at DESC);
