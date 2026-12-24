DO $$
BEGIN
    IF EXISTS (SELECT FROM tv_series) THEN
        RAISE EXCEPTION '剧库非空，请保留人工修改、排除记录与分集资料，仅回退程序';
    END IF;
END $$;
DROP TABLE tv_episode_exclusions;
ALTER TABLE tv_episodes DROP COLUMN description, DROP COLUMN still, DROP COLUMN air_date,
    DROP COLUMN invalid, DROP COLUMN manual, DROP COLUMN manual_title;
ALTER TABLE tv_seasons DROP COLUMN title, DROP COLUMN description, DROP COLUMN poster,
    DROP COLUMN episode_count, DROP COLUMN completed, DROP COLUMN manual_end, DROP COLUMN synced;
ALTER TABLE tv_series DROP COLUMN revision, DROP COLUMN tmdb_id, DROP COLUMN poster, DROP COLUMN backdrop,
    DROP COLUMN rating, DROP COLUMN first_air_date, DROP COLUMN actors, DROP COLUMN genres, DROP COLUMN expected,
    DROP COLUMN manual_fields, DROP COLUMN warnings;
