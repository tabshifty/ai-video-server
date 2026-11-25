-- 回滚不可逆：先把待清理路径写入 short_drama_purge_files，再删除数据库记录。
-- 删除后 videos/<videoID>、subtitles/<videoID>、dramas/<dramaID> 需由运维按清单清理；
-- 孤儿文件扫描也已覆盖 dramas 目录。

CREATE TABLE IF NOT EXISTS short_drama_purge_files (path TEXT PRIMARY KEY);

INSERT INTO short_drama_purge_files (path)
SELECT path FROM (
    SELECT original_path AS path FROM videos WHERE type = 'drama'
    UNION SELECT transcoded_path FROM videos WHERE type = 'drama'
    UNION SELECT thumbnail_path FROM videos WHERE type = 'drama'
    UNION SELECT cover_path FROM dramas
) AS paths
WHERE path IS NOT NULL AND btrim(path) <> ''
ON CONFLICT DO NOTHING;

DELETE FROM videos WHERE type = 'drama';

DROP TABLE IF EXISTS drama_episodes;
DROP TABLE IF EXISTS dramas;

ALTER TABLE videos DROP CONSTRAINT IF EXISTS videos_type_check;

ALTER TABLE videos
    ADD CONSTRAINT videos_type_check
        CHECK (type IN ('short','movie','av'));
