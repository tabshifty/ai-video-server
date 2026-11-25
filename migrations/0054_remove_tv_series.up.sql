-- 下线电视剧能力：先记录需要清理的磁盘文件，再删除剧集视频与系列数据。
-- 文件清理由 cmd/purge-tv-series-files 读取 tv_series_purge_files 后执行，
-- 保证数据库数据先下线，磁盘文件仍可被后续清理任务定位。

CREATE TABLE IF NOT EXISTS tv_series_purge_files (
    path TEXT PRIMARY KEY
);

INSERT INTO tv_series_purge_files(path)
SELECT path
FROM (
    SELECT original_path AS path FROM videos WHERE type = 'episode'
    UNION
    SELECT transcoded_path FROM videos WHERE type = 'episode'
    UNION
    SELECT thumbnail_path FROM videos WHERE type = 'episode'
    UNION
    SELECT metadata->>'source_playback_path' FROM videos WHERE type = 'episode'
    UNION
    SELECT vs.stored_path
    FROM video_subtitles vs
    JOIN videos v ON v.id = vs.video_id
    WHERE v.type = 'episode'
    UNION
    SELECT poster_path FROM series
    UNION
    SELECT backdrop_path FROM series
    UNION
    SELECT poster_path FROM seasons
    UNION
    SELECT still_path FROM episodes
) files
WHERE path IS NOT NULL AND btrim(path) <> ''
ON CONFLICT (path) DO NOTHING;

DELETE FROM videos WHERE type = 'episode';

DROP TABLE IF EXISTS episodes;
DROP TABLE IF EXISTS seasons;
DROP TABLE IF EXISTS series;
