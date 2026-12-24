-- 带资料时保留新表并回退程序，禁止静默删除已建剧库。
DO $$
BEGIN
    IF EXISTS (SELECT FROM tv_series) OR EXISTS (SELECT FROM videos WHERE type='episode') THEN
        RAISE EXCEPTION '请先保留电视剧资料、关联及观看记录，仅回退程序';
    END IF;
END $$;
DROP TABLE tv_episodes, tv_seasons, tv_series;
ALTER TABLE videos DROP CONSTRAINT videos_type_check;
ALTER TABLE videos ADD CONSTRAINT videos_type_check CHECK (type IN ('short','movie','av','drama'));
