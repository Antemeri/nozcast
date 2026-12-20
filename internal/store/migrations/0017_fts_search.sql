-- Full-text search across episode titles, descriptions and transcripts.
-- rowid matches episodes.id. Diacritics are folded by the unicode61 tokenizer.
CREATE VIRTUAL TABLE episodes_fts USING fts5(
    title,
    description,
    transcript,
    tokenize = 'unicode61 remove_diacritics 2'
);

INSERT INTO episodes_fts (rowid, title, description, transcript)
SELECT e.id, e.title, e.description, coalesce(t.body, '')
FROM episodes e
LEFT JOIN episode_transcripts t ON t.episode_id = e.id;
