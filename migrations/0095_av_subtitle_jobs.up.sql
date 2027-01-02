-- 片源、替换目标与任务一同冻结；不在库内存储音频、字幕内容或隧道密钥。
CREATE TABLE IF NOT EXISTS av_subtitle_jobs (
    id uuid PRIMARY KEY,
    seq bigserial UNIQUE,
    -- 原片被删除后保留任务号，让调度器完成远端取消或回执。
    video_id uuid REFERENCES videos(id) ON DELETE SET NULL,
    source_path text NOT NULL,
    source_version timestamptz NOT NULL,
    duration integer NOT NULL,
    file_stamp text NOT NULL DEFAULT '',
    replace_id uuid,
    replace_version timestamptz,
    state text NOT NULL DEFAULT 'queued' CHECK (state IN ('queued','running','cancelling','cancelled','failed','completed')),
    stage text NOT NULL DEFAULT '',
    message text NOT NULL DEFAULT '',
    audio_sha text NOT NULL DEFAULT '',
    result_sha text NOT NULL DEFAULT '',
    cleanup text NOT NULL DEFAULT '' CHECK (cleanup IN ('','cancel','ack')),
    retry_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS av_subtitle_jobs_active ON av_subtitle_jobs(video_id)
    WHERE state IN ('queued','running','cancelling');
CREATE INDEX IF NOT EXISTS av_subtitle_jobs_work ON av_subtitle_jobs(seq)
    WHERE state IN ('queued','running','cancelling') OR cleanup <> '';
CREATE INDEX IF NOT EXISTS av_subtitle_jobs_video ON av_subtitle_jobs(video_id,seq DESC);
