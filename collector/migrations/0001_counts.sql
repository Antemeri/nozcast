-- How many times each thing was said on a day. There is nothing else: no line stands for a server.
CREATE TABLE counts (
  day   TEXT NOT NULL, -- 2027-01-31, in UTC
  what  TEXT NOT NULL, -- server, web, pwa, android, first, week, month or install_week
  label TEXT NOT NULL, -- the version of the server, or the week of install_week
  n     INTEGER NOT NULL,
  PRIMARY KEY (day, what, label)
) WITHOUT ROWID;

-- The latest version, as GitHub last gave it.
CREATE TABLE latest (
  id       INTEGER PRIMARY KEY CHECK (id = 1),
  version  TEXT NOT NULL,
  asked_at INTEGER NOT NULL -- milliseconds
);
INSERT INTO latest VALUES (1, '', 0);
