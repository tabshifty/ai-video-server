ALTER TABLE cloud_download_tasks ADD COLUMN archived_at TIMESTAMPTZ;

CREATE INDEX cloud_download_tasks_archived_idx
    ON cloud_download_tasks (id DESC) WHERE archived_at IS NOT NULL;
