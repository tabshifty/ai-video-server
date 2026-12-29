DROP INDEX IF EXISTS idx_transcoding_jobs_video_latest;
ALTER TABLE transcoding_jobs DROP COLUMN IF EXISTS failure_kind;
