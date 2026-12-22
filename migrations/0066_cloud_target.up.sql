ALTER TABLE cloud_download_tasks ADD COLUMN target_folder jsonb NOT NULL DEFAULT '{}';
