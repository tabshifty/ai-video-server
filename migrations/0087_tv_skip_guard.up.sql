-- 全剧库共用一个取样队列。预算独立于分集和绑定，换源、删除、重启不退还已发生的消耗。
CREATE TABLE tv_skip_guard (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    daily_gb integer NOT NULL DEFAULT 3 CHECK (daily_gb BETWEEN 1 AND 100),
    daily_episodes integer NOT NULL DEFAULT 10 CHECK (daily_episodes BETWEEN 1 AND 500),
    mbps integer NOT NULL DEFAULT 5 CHECK (mbps BETWEEN 1 AND 100),
    interval_minutes integer NOT NULL DEFAULT 5 CHECK (interval_minutes BETWEEN 1 AND 1440),
    pause_playing boolean NOT NULL DEFAULT true,
    prefer_local boolean NOT NULL DEFAULT true,
    playing_until timestamptz,
    usage_day date NOT NULL DEFAULT (now() AT TIME ZONE 'Asia/Shanghai')::date,
    attempts integer NOT NULL DEFAULT 0,
    used_bytes bigint NOT NULL DEFAULT 0,
    reserved bigint NOT NULL DEFAULT 0,
    insufficient_gb integer NOT NULL DEFAULT 0,
    active_ticket uuid,
    active_until timestamptz,
    last_end timestamptz,
    risk text NOT NULL DEFAULT '',
    risk_id uuid
);
INSERT INTO tv_skip_guard DEFAULT VALUES;
