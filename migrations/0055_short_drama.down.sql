-- 回滚会删除全部 type='drama' 的视频行，数据不可逆；
-- 磁盘上的 videos/<videoID> 与 dramas/<dramaID> 目录需由运维单独清理。

DELETE FROM videos WHERE type = 'drama';

DROP TABLE IF EXISTS drama_episodes;
DROP TABLE IF EXISTS dramas;

ALTER TABLE videos DROP CONSTRAINT IF EXISTS videos_type_check;

ALTER TABLE videos
    ADD CONSTRAINT videos_type_check
        CHECK (type IN ('short','movie','av'));
