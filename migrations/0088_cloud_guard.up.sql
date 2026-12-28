-- 同一部署共用一个 115 浏览器。切换账号也不重置当天的保护。
ALTER TABLE cloud_download_tasks ADD COLUMN guard_transfer uuid;
CREATE TABLE cloud_guard (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 config jsonb NOT NULL DEFAULT '{"enabled":true,"pause_playing":true,"daily_gb":20,"mbps":10,"concurrency":1,"confirm_gb":5,"session_seconds":300,"poll_seconds":300,"ltx_daily":20,"ltx_concurrency":1,"allow_history":false,"breaker":true,"failures":5,"cooldown_minutes":30,"notify":true,"telegram":false}',
 paused boolean NOT NULL DEFAULT false,
 usage_day date NOT NULL DEFAULT (now() AT TIME ZONE 'Asia/Shanghai')::date,
 used_bytes bigint NOT NULL DEFAULT 0 CHECK (used_bytes>=0),
 risk_id uuid, risk text NOT NULL DEFAULT '', risk_at timestamptz,
 failures int NOT NULL DEFAULT 0, retry_at timestamptz, last_failure timestamptz,
 playback_until timestamptz,
 bot_secret text NOT NULL DEFAULT '', chat_id text NOT NULL DEFAULT '', notified uuid, delivery text NOT NULL DEFAULT ''
);
INSERT INTO cloud_guard DEFAULT VALUES;
-- 预扣已包含在 used_bytes，租约过期保留扣费。过期任务无法释放后来者的额度。
CREATE TABLE cloud_guard_leases (
 id uuid PRIMARY KEY, kind text NOT NULL, expires timestamptz NOT NULL,
 usage_day date NOT NULL, reserved bigint NOT NULL CHECK(reserved>=0)
);
CREATE VIEW cloud_guard_ltx AS SELECT
 CASE WHEN (config->>'enabled')::boolean THEN (config->>'ltx_daily')::int END AS daily,
 CASE WHEN (config->>'enabled')::boolean THEN (config->>'ltx_concurrency')::int ELSE 8 END AS slots,
 (NOT (config->>'enabled')::boolean OR (config->>'allow_history')::boolean) AS history
FROM cloud_guard;
