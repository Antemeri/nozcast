-- Performance indexes for large libraries (12,000+ episodes).
CREATE INDEX IF NOT EXISTS episodes_published_id ON episodes (published_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS episodes_podcast_published_id ON episodes (podcast_id, published_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS episodes_podcast_season ON episodes (podcast_id, season) WHERE season IS NOT NULL;
CREATE INDEX IF NOT EXISTS downloads_status_audio ON downloads (status, audio_path, completed_at);
CREATE INDEX IF NOT EXISTS listening_episode ON listening (episode_id);
CREATE INDEX IF NOT EXISTS listening_user_played_updated ON listening (user_id, played, updated_at DESC);
CREATE INDEX IF NOT EXISTS play_queue_episode ON play_queue (episode_id);
CREATE INDEX IF NOT EXISTS play_queue_user_place ON play_queue (user_id, place);
ANALYZE;
