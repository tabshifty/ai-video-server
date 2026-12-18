-- 仍在使用的云片源不能随回滚丢失。
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM video_cloud_sources WHERE NOT localized)
        OR EXISTS (SELECT 1 FROM cloud_download_tasks WHERE cloud_only AND status <> 'completed') THEN
        RAISE EXCEPTION '请先处理云端视频和未完成的云端任务';
    END IF;
END $$;
ALTER TABLE cloud_ingest_batches DROP COLUMN cloud_only;
ALTER TABLE cloud_download_tasks DROP COLUMN cloud_only;
DROP TABLE video_cloud_sources;
