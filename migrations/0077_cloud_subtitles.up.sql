ALTER TABLE video_cloud_sources
 ADD COLUMN subtitle_parent TEXT NOT NULL DEFAULT '',
 ADD COLUMN subtitle_due TIMESTAMPTZ,
 ADD COLUMN subtitle_note TEXT NOT NULL DEFAULT '';
CREATE INDEX cloud_subtitle_queue ON video_cloud_sources(subtitle_due) WHERE subtitle_due IS NOT NULL;
ALTER TABLE tv_batch_rows ADD COLUMN subtitle_names TEXT[] NOT NULL DEFAULT '{}';
CREATE UNIQUE INDEX video_subtitle_source ON video_subtitles(video_id, (metadata->>'sidecar_key'))
 WHERE status='ready' AND metadata ? 'sidecar_key';
CREATE TABLE video_subtitle_exclusions(
 video_id UUID NOT NULL REFERENCES videos ON DELETE CASCADE,
 source_key TEXT NOT NULL, PRIMARY KEY(video_id,source_key)
);
