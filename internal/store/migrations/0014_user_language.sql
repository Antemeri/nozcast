-- The language of the web interface that a person chose. Empty: follow the language of the browser.
-- Nothing is deleted or rewritten: existing accounts simply stay on automatic.
ALTER TABLE users ADD COLUMN language TEXT NOT NULL DEFAULT '' CHECK (language IN ('', 'fr', 'en'));
