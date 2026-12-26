DO $$ BEGIN
 IF EXISTS(SELECT FROM cloud_download_tasks WHERE source='ltx') THEN
  RAISE EXCEPTION '已有 LTX 下载任务，请先停用自动化并保留关联记录';
 END IF;
END $$;
DROP TABLE ltx_decisions, ltx_attempts, ltx_entries, ltx_settings;
ALTER TABLE cloud_magnet_files DROP COLUMN ltx_parent, DROP COLUMN ltx_code, DROP COLUMN ltx_reason;
ALTER TABLE cloud_download_tasks DROP CONSTRAINT cloud_download_tasks_source_check;
ALTER TABLE cloud_download_tasks ADD CONSTRAINT cloud_download_tasks_source_check CHECK(source IN ('manual','forum_post','toolbox'));
