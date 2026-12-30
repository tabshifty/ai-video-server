-- 已触发的业务日需要等一次成功检查。未确认时保留尝试序号，即使重试已用完。
ALTER TABLE ltx_sync_settings
    ADD COLUMN pending_attempt SMALLINT NOT NULL DEFAULT 0,
    ADD COLUMN retry_at TIMESTAMPTZ;

-- 兼容当日旧版调度失败后再升级的情况，后续手动成功也算补齐。
WITH daily AS (
    SELECT id, status, finished_at FROM ltx_sync_runs
    WHERE trigger='daily'
      AND (started_at AT TIME ZONE 'Asia/Shanghai')::date=(now() AT TIME ZONE 'Asia/Shanghai')::date
    ORDER BY id DESC LIMIT 1
)
UPDATE ltx_sync_settings s
SET pending_attempt=1,
    retry_at=CASE WHEN d.status='failed' THEN d.finished_at + interval '5 minutes' END
FROM daily d
WHERE s.last_schedule=(now() AT TIME ZONE 'Asia/Shanghai')::date
  AND NOT EXISTS (SELECT FROM ltx_sync_runs WHERE id>=d.id AND status IN ('success','unchanged'));
