-- 电影资料任务不参与视频处理状态机。切换电影时替换任务 ID，旧任务不能发布结果。
CREATE TABLE movie_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id UUID NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('match','poster','backdrop','actors')),
    input TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL DEFAULT 'queued' CHECK (state IN ('queued','running','review','failed')),
    attempts INT NOT NULL DEFAULT 0,
    message TEXT NOT NULL DEFAULT '',
    due_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(video_id,kind)
);
CREATE INDEX movie_jobs_due ON movie_jobs (kind,due_at) WHERE state IN ('queued','running');
