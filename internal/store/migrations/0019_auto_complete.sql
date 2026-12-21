-- Per-account automatic completion threshold (0 = off, 90 / 95 / 98 = percent, capped to the last 2 minutes).
ALTER TABLE users ADD COLUMN auto_complete_percent INTEGER NOT NULL DEFAULT 95;
