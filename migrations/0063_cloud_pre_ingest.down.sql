DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM videos WHERE status='cloud_pending')
       OR EXISTS (SELECT 1 FROM cloud_download_tasks t JOIN cloud_ingest_batches b ON b.id=t.ingest_batch_id
                  WHERE b.pre_ingest AND t.status NOT IN ('completed','failed','blocked')) THEN
        RAISE EXCEPTION '请先处理待关联视频和未结束的预入库任务';
    END IF;
END $$;

ALTER TABLE cloud_download_tasks DROP COLUMN pre_video_id;
ALTER TABLE cloud_ingest_batches DROP COLUMN pre_ingest;
ALTER TABLE videos DROP CONSTRAINT videos_status_check;
ALTER TABLE videos ADD CONSTRAINT videos_status_check
    CHECK (status IN ('uploaded','scraping','tv_pending','av_scrape_pending','processing','ready','pending_delete','failed'));
