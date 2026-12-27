DO $$
BEGIN
    IF EXISTS (SELECT FROM cloud_download_tasks WHERE protocol = 'drive') THEN
        RAISE EXCEPTION '仍有网盘本地入库记录，请保留其文件身份和批次历史';
    END IF;
END $$;

DROP INDEX cloud_download_active_drive_file;
ALTER TABLE cloud_download_tasks
    DROP CONSTRAINT cloud_download_drive_file_check,
    DROP COLUMN drive_sha1,
    DROP CONSTRAINT cloud_download_tasks_protocol_check,
    ADD CONSTRAINT cloud_download_tasks_protocol_check CHECK (protocol IN ('ed2k', 'magnet'));
