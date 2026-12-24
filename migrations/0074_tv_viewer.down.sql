DO $$
BEGIN
    IF EXISTS (SELECT FROM tv_episode_progress WHERE watched_at IS NOT NULL)
        OR EXISTS (SELECT FROM tv_series_favorites) THEN
        RAISE EXCEPTION '存在电视剧观看或收藏记录，请先备份并保留数据';
    END IF;
END $$;
DROP TABLE tv_episode_progress, tv_series_favorites;
