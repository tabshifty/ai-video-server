ALTER TABLE cloud_ingest_batches
    ADD COLUMN magnet_mode TEXT NOT NULL DEFAULT '' CHECK (magnet_mode IN ('','only','smart','all')),
    ADD COLUMN skip_movie_scrape BOOLEAN NOT NULL DEFAULT false,
    ADD CONSTRAINT magnet_cloud_only CHECK (magnet_mode='' OR (cloud_only AND NOT pre_ingest AND video_type IN ('movie','av')));

ALTER TABLE cloud_download_tasks
    ADD COLUMN magnet_state TEXT NOT NULL DEFAULT '' CHECK (magnet_state IN ('','pending','scanning','ready','failed')),
    ADD COLUMN magnet_note TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT magnet_task_cloud_only CHECK (magnet_state='' OR (cloud_only AND protocol='magnet'));

CREATE INDEX magnet_scan_queue ON cloud_download_tasks(updated_at)
    WHERE status='completed' AND magnet_state IN ('pending','scanning');

-- 一个云下载任务可能对应多个视频。保存扫描快照，播放关联以 video_cloud_sources 为准。
CREATE TABLE cloud_magnet_files (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id BIGINT NOT NULL REFERENCES cloud_download_tasks(id) ON DELETE CASCADE,
    file_id TEXT NOT NULL,
    relative_path TEXT NOT NULL,
    pick_code TEXT NOT NULL,
    sha1 TEXT NOT NULL,
    size_bytes BIGINT NOT NULL,
    duration INTEGER NOT NULL,
    suspect BOOLEAN NOT NULL,
    seen_at TIMESTAMPTZ NOT NULL,
    UNIQUE(task_id,file_id)
);
