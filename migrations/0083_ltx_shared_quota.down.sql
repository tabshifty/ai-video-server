-- 保留原有任务与首次启动记录，回退后先暂停旧版不限量的新增队列。
ALTER TABLE ltx_attempts DROP COLUMN auto_submitted_at;
ALTER TABLE ltx_settings DROP CONSTRAINT ltx_quota_percent_check,
 DROP COLUMN daily_limit, DROP COLUMN monthly_total, DROP COLUMN quota_percent, DROP COLUMN reserve_percent,
 DROP COLUMN quota_total, DROP COLUMN quota_remaining, DROP COLUMN quota_checked_at;
