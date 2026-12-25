DROP INDEX IF EXISTS idx_archive_workspace_job_changes;
DROP INDEX IF EXISTS idx_archive_extract_stale;
ALTER TABLE archive_import_workspace_jobs DROP COLUMN IF EXISTS progress_revision;
ALTER TABLE archive_import_batches
    DROP COLUMN IF EXISTS progress_revision,
    DROP COLUMN IF EXISTS extract_progress,
    DROP COLUMN IF EXISTS extract_recoveries,
    DROP COLUMN IF EXISTS extract_has_password,
    DROP COLUMN IF EXISTS extract_attempt;
