DROP TABLE video_subtitle_exclusions;
DROP INDEX video_subtitle_source;
ALTER TABLE tv_batch_rows DROP COLUMN subtitle_names;
DROP INDEX cloud_subtitle_queue;
ALTER TABLE video_cloud_sources DROP COLUMN subtitle_parent, DROP COLUMN subtitle_due, DROP COLUMN subtitle_note;
