-- 115 单文件视频也可以作为一集导入短剧；episode_no=0 表示按文件名解析。
ALTER TABLE drama_import_batches
    ADD COLUMN IF NOT EXISTS episode_no INT NOT NULL DEFAULT 0;

ALTER TABLE drama_import_batches
    DROP CONSTRAINT IF EXISTS drama_import_batches_episode_no_check;

ALTER TABLE drama_import_batches
    ADD CONSTRAINT drama_import_batches_episode_no_check
        CHECK (episode_no >= 0 AND episode_no <= 9999);
