-- 115 云下载短剧入库：一次导入对应一个批次，逐文件记录结果。
-- 源可以是压缩包（先解包）或已下载的目录；剧集号从文件名解析。

CREATE TABLE IF NOT EXISTS drama_import_batches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    cloud_task_id BIGINT REFERENCES cloud_download_tasks(id) ON DELETE SET NULL,
    drama_id UUID NOT NULL REFERENCES dramas(id) ON DELETE CASCADE,
    source_path TEXT NOT NULL,
    source_kind TEXT NOT NULL CHECK (source_kind IN ('archive','directory')),
    archive_format TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued','extracting','importing','completed','partial','failed')),
    replace_existing BOOLEAN NOT NULL DEFAULT FALSE,
    total_files INT NOT NULL DEFAULT 0,
    imported_files INT NOT NULL DEFAULT 0,
    skipped_files INT NOT NULL DEFAULT 0,
    failed_files INT NOT NULL DEFAULT 0,
    error TEXT NOT NULL DEFAULT '',
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_drama_import_batches_task
    ON drama_import_batches(cloud_task_id)
    WHERE cloud_task_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_drama_import_batches_drama
    ON drama_import_batches(drama_id, created_at DESC);

CREATE TABLE IF NOT EXISTS drama_import_files (
    id BIGSERIAL PRIMARY KEY,
    batch_id UUID NOT NULL REFERENCES drama_import_batches(id) ON DELETE CASCADE,
    relative_path TEXT NOT NULL,
    episode_no INT NOT NULL DEFAULT 0,
    video_id UUID,
    status TEXT NOT NULL CHECK (status IN ('imported','skipped','failed')),
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_drama_import_files_batch
    ON drama_import_files(batch_id, id);
