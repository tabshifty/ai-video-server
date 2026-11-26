-- 短剧独立账号续播；保留被删除视频的 ID，用于明确回退到首集。
CREATE TABLE IF NOT EXISTS drama_watch_progress (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    drama_id UUID NOT NULL REFERENCES dramas(id) ON DELETE CASCADE,
    video_id UUID NOT NULL,
    watch_seconds INT NOT NULL DEFAULT 0 CHECK (watch_seconds >= 0),
    completed BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (user_id, drama_id)
);
