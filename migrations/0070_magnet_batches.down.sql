DROP TABLE cloud_magnet_files;
DROP INDEX magnet_scan_queue;
ALTER TABLE cloud_download_tasks DROP CONSTRAINT magnet_task_cloud_only, DROP COLUMN magnet_state, DROP COLUMN magnet_note;
ALTER TABLE cloud_ingest_batches DROP CONSTRAINT magnet_cloud_only, DROP COLUMN magnet_mode, DROP COLUMN skip_movie_scrape;
