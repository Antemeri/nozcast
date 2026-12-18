-- Several accounts for a household. The single account of the older versions
-- becomes the first administrator (same id, same password), and everything that
-- was its own stays its own: sessions, API tokens, positions and play queue.
-- The library itself (podcasts, episodes, files, groups) stays shared.
--
-- The tables below are rebuilt because SQLite cannot add a column that
-- references another table and must be filled in. Rows are copied as they are,
-- including the token hashes, so that the apps keep working. A row without an
-- account to own it (it cannot exist) would stop the migration rather than be lost.

CREATE TABLE users (
    id            INTEGER PRIMARY KEY,
    name          TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    is_admin      INTEGER NOT NULL CHECK (is_admin IN (0, 1)),
    disabled      INTEGER NOT NULL DEFAULT 0 CHECK (disabled IN (0, 1)), -- a disabled account keeps all its data
    created_at    TEXT NOT NULL
) STRICT;

INSERT INTO users (id, name, password_hash, is_admin, disabled, created_at)
SELECT id, name, password_hash, 1, 0, strftime('%Y-%m-%dT%H:%M:%SZ', 'now') FROM admin;

DROP TABLE admin;

CREATE TABLE sessions_new (
    token_hash TEXT PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
) STRICT;
INSERT INTO sessions_new (token_hash, user_id, created_at, expires_at)
SELECT token_hash, (SELECT min(id) FROM users), created_at, expires_at FROM sessions;
DROP TABLE sessions;
ALTER TABLE sessions_new RENAME TO sessions;
CREATE INDEX sessions_user ON sessions (user_id);

CREATE TABLE api_tokens_new (
    id           INTEGER PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    created_at   TEXT NOT NULL,
    last_used_at TEXT
) STRICT;
INSERT INTO api_tokens_new (id, user_id, name, token_hash, created_at, last_used_at)
SELECT id, (SELECT min(id) FROM users), name, token_hash, created_at, last_used_at FROM api_tokens;
DROP TABLE api_tokens;
ALTER TABLE api_tokens_new RENAME TO api_tokens;
CREATE INDEX api_tokens_user ON api_tokens (user_id);

-- The revision stays one counter for the whole server: it only has to grow.
CREATE TABLE listening_new (
    user_id          INTEGER NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    episode_id       INTEGER NOT NULL REFERENCES episodes (id) ON DELETE RESTRICT,
    position_seconds REAL NOT NULL,
    duration_seconds REAL NOT NULL,
    played           INTEGER NOT NULL CHECK (played IN (0, 1)),
    updated_at       TEXT NOT NULL,
    revision         INTEGER NOT NULL UNIQUE,
    PRIMARY KEY (user_id, episode_id)
) STRICT;
INSERT INTO listening_new (user_id, episode_id, position_seconds, duration_seconds, played, updated_at, revision)
SELECT (SELECT min(id) FROM users), episode_id, position_seconds, duration_seconds, played, updated_at, revision FROM listening;
DROP TABLE listening;
ALTER TABLE listening_new RENAME TO listening;
CREATE INDEX listening_user_revision ON listening (user_id, revision);

CREATE TABLE play_queue_new (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    episode_id INTEGER NOT NULL REFERENCES episodes (id) ON DELETE RESTRICT,
    place      INTEGER NOT NULL,
    PRIMARY KEY (user_id, episode_id)
) STRICT;
INSERT INTO play_queue_new (user_id, episode_id, place)
SELECT (SELECT min(id) FROM users), episode_id, place FROM play_queue;
DROP TABLE play_queue;
ALTER TABLE play_queue_new RENAME TO play_queue;
