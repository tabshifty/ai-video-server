-- 每次解压单独编号，旧消息只匹配未升级的批次。密码本身仍仅随队列消息传递。
ALTER TABLE archive_import_batches
    ADD COLUMN IF NOT EXISTS progress_revision BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS extract_attempt UUID,
    ADD COLUMN IF NOT EXISTS extract_recoveries INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS extract_has_password BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS extract_progress JSONB NOT NULL DEFAULT '{}';
CREATE INDEX IF NOT EXISTS idx_archive_extract_stale ON archive_import_batches(updated_at)
    WHERE status IN ('uploaded','extracting');
ALTER TABLE archive_import_workspace_jobs ADD COLUMN IF NOT EXISTS progress_revision BIGINT NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS idx_archive_workspace_job_changes
    ON archive_import_workspace_jobs(batch_id,progress_revision);
