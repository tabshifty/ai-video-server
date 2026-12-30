-- 间隔属于整剧。关闭追更并不清空已保存的间隔或配集结果。
ALTER TABLE tv_series
    ADD COLUMN watch_interval_minutes INT NOT NULL DEFAULT 30
        CHECK (watch_interval_minutes BETWEEN 30 AND 10080);

-- 子目录显式停止后不再跟随总目录，直至手动开启或改配到另一部剧。
ALTER TABLE tv_batch_groups ADD COLUMN watch_paused BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE tv_batch_groups g
SET watching=false, watch_paused=true, queued=false, lease=NULL, lease_end=NULL
FROM tv_series s
WHERE g.series_id=s.id AND s.completed AND g.confirmed AND g.directory<>''
  AND (g.watching OR EXISTS (SELECT FROM tv_batch_groups p WHERE p.id=g.parent_id AND p.watching));
