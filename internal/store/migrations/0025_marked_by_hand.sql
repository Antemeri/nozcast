-- An episode marked as played by hand was not listened to: it stays out of the history and of the totals.
ALTER TABLE listening ADD COLUMN marked INTEGER NOT NULL DEFAULT 0 CHECK (marked IN (0, 1));

-- What was marked before is recognised when it was done in a batch: nobody finishes three episodes of the same
-- podcast in the same second.
UPDATE listening SET marked = 1
WHERE (user_id, episode_id) IN (
    SELECT user_id, episode_id FROM (
        SELECT l.user_id, l.episode_id, count(*) OVER (PARTITION BY l.user_id, e.podcast_id, l.updated_at) AS together
        FROM listening l JOIN episodes e ON e.id = l.episode_id
        WHERE l.played = 1)
    WHERE together >= 3);

-- The episodes that came from another downloads folder were not in the search.
INSERT INTO episodes_fts (rowid, title, description, transcript)
SELECT e.id, e.title, e.description, coalesce(t.body, '')
FROM episodes e
LEFT JOIN episode_transcripts t ON t.episode_id = e.id
WHERE e.id NOT IN (SELECT rowid FROM episodes_fts);
