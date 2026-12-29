ALTER TABLE transcoding_jobs ADD COLUMN IF NOT EXISTS failure_kind TEXT;
CREATE INDEX IF NOT EXISTS idx_transcoding_jobs_video_latest ON transcoding_jobs(video_id, id DESC) INCLUDE (status);
