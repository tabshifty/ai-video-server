-- drive 只保存网盘文件身份，不含可再次提交的离线链接。
ALTER TABLE cloud_download_tasks
    DROP CONSTRAINT cloud_download_tasks_protocol_check,
    ADD CONSTRAINT cloud_download_tasks_protocol_check CHECK (protocol IN ('ed2k', 'magnet', 'drive')),
    ADD COLUMN drive_sha1 TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT cloud_download_drive_file_check CHECK (
        protocol <> 'drive' OR (
            NOT cloud_only AND source_url = '' AND source = 'manual'
            AND COALESCE(cloud_user_id, '') <> '' AND COALESCE(cloud_file_id, '') <> ''
            AND COALESCE(pick_code, '') <> '' AND COALESCE(cloud_file_category, 0) = 1
        )
    );

CREATE INDEX cloud_download_active_drive_file ON cloud_download_tasks (cloud_user_id, cloud_file_id)
    WHERE protocol = 'drive' AND status NOT IN ('completed', 'failed', 'blocked');
