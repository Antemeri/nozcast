-- Rich per-user listening sessions for long-term statistics and listening history.
CREATE TABLE listening_sessions (
    id               INTEGER PRIMARY KEY,
    user_id          INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    episode_id       INTEGER NOT NULL REFERENCES episodes(id) ON DELETE RESTRICT,
    podcast_id       INTEGER NOT NULL REFERENCES podcasts(id) ON DELETE RESTRICT,
    started_at       TEXT    NOT NULL,
    ended_at         TEXT    NOT NULL,
    from_seconds     REAL    NOT NULL CHECK (from_seconds >= 0),
    to_seconds       REAL    NOT NULL CHECK (to_seconds >= 0),
    listened_seconds REAL    NOT NULL CHECK (listened_seconds >= 0),
    completed        INTEGER NOT NULL DEFAULT 0 CHECK (completed IN (0, 1)),
    source           TEXT    NOT NULL DEFAULT '' CHECK (source IN ('', 'web', 'api')),
    playback_rate    REAL    NOT NULL DEFAULT 1.0 CHECK (playback_rate > 0)
) STRICT;

CREATE INDEX listening_sessions_user_time ON listening_sessions(user_id, ended_at DESC);
CREATE INDEX listening_sessions_user_podcast ON listening_sessions(user_id, podcast_id, ended_at DESC);
CREATE INDEX listening_sessions_episode ON listening_sessions(episode_id);

-- Server activity log (feed errors/recoveries, downloads, backups, integrity checks, auth).
CREATE TABLE activity_log (
    id         INTEGER PRIMARY KEY,
    at         TEXT    NOT NULL,
    category   TEXT    NOT NULL CHECK (category IN ('feed', 'download', 'system', 'auth')),
    level      TEXT    NOT NULL CHECK (level IN ('info', 'warn', 'error')),
    event      TEXT    NOT NULL,
    summary    TEXT    NOT NULL,
    podcast_id INTEGER REFERENCES podcasts(id) ON DELETE SET NULL,
    episode_id INTEGER REFERENCES episodes(id) ON DELETE SET NULL
) STRICT;

CREATE INDEX activity_log_at ON activity_log(at DESC, id DESC);
CREATE INDEX activity_log_cat_at ON activity_log(category, at DESC, id DESC);
