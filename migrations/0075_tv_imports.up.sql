-- 一条记录只跟踪单个磁力下载结果，或单次确认的分享目录／文件。
-- 分享凭据不落库，只保留去重用摘要和本人网盘核验所需资料。
CREATE TABLE tv_import_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_id UUID NOT NULL REFERENCES tv_batches ON DELETE CASCADE,
    account_id TEXT NOT NULL,
    target_path TEXT NOT NULL,
    task_id BIGINT REFERENCES cloud_download_tasks ON DELETE CASCADE,
    reused BOOLEAN NOT NULL DEFAULT FALSE,
    share_key TEXT,
    destination TEXT NOT NULL DEFAULT '',
    entry_name TEXT NOT NULL DEFAULT '',
    entry_size BIGINT NOT NULL DEFAULT 0,
    entry_sha TEXT NOT NULL DEFAULT '',
    entry_folder BOOLEAN NOT NULL DEFAULT FALSE,
    digest TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL CHECK (state IN ('creating','receiving','waiting','scanning','failed','ready')),
    attempts INT NOT NULL DEFAULT 0,
    note TEXT NOT NULL DEFAULT '',
    lease UUID,
    next_check TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((task_id IS NULL) <> (share_key IS NULL)),
    UNIQUE (batch_id,task_id),
    UNIQUE (account_id,share_key)
);
CREATE INDEX tv_import_pending ON tv_import_jobs(next_check)
   WHERE state IN ('receiving','waiting','scanning');
