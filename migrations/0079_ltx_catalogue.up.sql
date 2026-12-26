-- 目录身份只用来源原号，不能把补零相同的不同发行强制合并。
CREATE TABLE ltx_resources (
    id BIGSERIAL PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL DEFAULT '',
    title_zh TEXT NOT NULL DEFAULT '',
    actors TEXT NOT NULL DEFAULT '',
    date DATE,
    maker TEXT NOT NULL DEFAULT '',
    cover TEXT NOT NULL DEFAULT '',
    url TEXT NOT NULL DEFAULT '',
    score DOUBLE PRECISION,
    votes INTEGER,
    shot TEXT NOT NULL DEFAULT '',
    added_at DATE,
    director TEXT NOT NULL DEFAULT '',
    active BOOLEAN NOT NULL DEFAULT TRUE,
    historical BOOLEAN NOT NULL DEFAULT TRUE,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    links_updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    version TEXT NOT NULL DEFAULT '',
    row_hash TEXT NOT NULL DEFAULT '',
    links_hash TEXT NOT NULL DEFAULT ''
);
CREATE INDEX ltx_resources_backfill ON ltx_resources (historical, (COALESCE(added_at,date)) DESC NULLS LAST,code) WHERE active;
CREATE INDEX ltx_resources_seen ON ltx_resources (first_seen_at) WHERE active;

CREATE TABLE ltx_links (
    id BIGSERIAL PRIMARY KEY,
    resource_id BIGINT NOT NULL REFERENCES ltx_resources(id) ON DELETE CASCADE,
    protocol TEXT NOT NULL DEFAULT '',
    info_hash TEXT NOT NULL DEFAULT '',
    raw_url TEXT NOT NULL DEFAULT '',
    file_name TEXT NOT NULL DEFAULT '',
    size_bytes BIGINT,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    position INTEGER NOT NULL DEFAULT 1,
    error TEXT NOT NULL DEFAULT ''
);
CREATE INDEX ltx_links_by_resource ON ltx_links (resource_id,position) WHERE active;
CREATE UNIQUE INDEX ltx_links_by_hash ON ltx_links (resource_id,protocol,info_hash) WHERE info_hash<>'';

CREATE TABLE ltx_sync_settings (
    singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    sync_time TEXT NOT NULL DEFAULT '09:00',
    proxy_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    proxy_url TEXT NOT NULL DEFAULT '',
    proxy_auth TEXT NOT NULL DEFAULT '',
    last_schedule DATE,
    version TEXT NOT NULL DEFAULT '',
    row_count INTEGER NOT NULL DEFAULT 0
);
INSERT INTO ltx_sync_settings DEFAULT VALUES;

CREATE TABLE ltx_sync_runs (
    id BIGSERIAL PRIMARY KEY,
    trigger TEXT NOT NULL CHECK (trigger IN ('manual','daily')),
    status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','running','success','unchanged','failed')),
    version TEXT NOT NULL DEFAULT '',
    baseline BOOLEAN NOT NULL DEFAULT FALSE,
    total INTEGER NOT NULL DEFAULT 0,
    added INTEGER NOT NULL DEFAULT 0,
    updated INTEGER NOT NULL DEFAULT 0,
    removed INTEGER NOT NULL DEFAULT 0,
    restored INTEGER NOT NULL DEFAULT 0,
    error TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ,
    lease UUID,
    lease_until TIMESTAMPTZ
);
CREATE UNIQUE INDEX ltx_one_active_sync ON ltx_sync_runs ((TRUE)) WHERE status IN ('queued','running');
