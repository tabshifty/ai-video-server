-- 每日上限为 0 时只按月预算分摊。手填月总额仅在 115 未报告总额时使用。
ALTER TABLE ltx_settings
 ADD COLUMN daily_limit int NOT NULL DEFAULT 0 CHECK (daily_limit BETWEEN 0 AND 1000000),
 ADD COLUMN monthly_total int NOT NULL DEFAULT 0 CHECK (monthly_total BETWEEN 0 AND 1000000),
 ADD COLUMN quota_percent int NOT NULL DEFAULT 60 CHECK (quota_percent BETWEEN 1 AND 100),
 ADD COLUMN reserve_percent int NOT NULL DEFAULT 30 CHECK (reserve_percent BETWEEN 0 AND 99),
 ADD CONSTRAINT ltx_quota_percent_check CHECK (quota_percent + reserve_percent <= 100),
 ADD COLUMN quota_total bigint,
 ADD COLUMN quota_remaining bigint,
 ADD COLUMN quota_checked_at timestamptz;

-- 每次取得自动提交权单独记账，手工重试改变条目来源时不改写原记录。
ALTER TABLE ltx_attempts ADD COLUMN auto_submitted_at timestamptz;
UPDATE ltx_attempts a SET auto_submitted_at=t.started_at
 FROM ltx_entries e, cloud_download_tasks t
 WHERE e.resource_id=a.resource_id AND e.origin IN ('new','history')
 AND t.id=a.task_id AND t.source='ltx' AND t.started_at IS NOT NULL;
CREATE INDEX ltx_auto_submitted ON ltx_attempts(auto_submitted_at) WHERE auto_submitted_at IS NOT NULL;

-- 旧版只记录历史启动。补入升级当天已经启动的新增，同号以原有记录为先。
WITH starts AS (
 SELECT e.resource_id,e.normalized,min(a.created_at) AS first_at
 FROM ltx_entries e JOIN ltx_attempts a ON a.resource_id=e.resource_id
 WHERE e.origin='new' AND e.charged_date IS NULL AND e.normalized<>''
 GROUP BY e.resource_id,e.normalized
), today AS (
 SELECT DISTINCT ON (normalized) resource_id,normalized,(first_at AT TIME ZONE 'Asia/Shanghai')::date AS day
 FROM starts WHERE (first_at AT TIME ZONE 'Asia/Shanghai')::date=(now() AT TIME ZONE 'Asia/Shanghai')::date
 ORDER BY normalized,first_at,resource_id
)
UPDATE ltx_entries e SET charged_date=t.day,charged_code=t.normalized
 FROM today t WHERE e.resource_id=t.resource_id AND NOT EXISTS (
 SELECT FROM ltx_entries old WHERE old.charged_date=t.day AND old.charged_code=t.normalized);
