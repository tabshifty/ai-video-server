ALTER TABLE videos DROP CONSTRAINT videos_status_check;
ALTER TABLE videos ADD CONSTRAINT videos_status_check CHECK (
    status IN ('uploaded','scraping','tv_pending','av_scrape_pending','processing','ready','pending_delete','failed')
    OR (status = 'cloud_pending' AND type IN ('movie','av'))
);

ALTER TABLE cloud_ingest_batches ADD COLUMN pre_ingest BOOLEAN NOT NULL DEFAULT FALSE
    CHECK (NOT pre_ingest OR (cloud_only AND video_type IN ('movie','av')));
-- 删除预入库视频后保留批次模式，迟到的下载结果不能再创建视频。
ALTER TABLE cloud_download_tasks ADD COLUMN pre_video_id UUID UNIQUE REFERENCES videos(id) ON DELETE SET NULL
    CHECK (pre_video_id IS NULL OR (cloud_only AND protocol = 'ed2k'));
