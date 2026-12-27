-- 未显式启用的季不访问网盘。重新绑定会删除旧来源，即使分集和视频编号没有改变。
CREATE TABLE tv_skip_seasons (
    series_id uuid NOT NULL,
    season integer NOT NULL,
    enabled boolean NOT NULL,
    PRIMARY KEY (series_id, season),
    FOREIGN KEY (series_id, season) REFERENCES tv_seasons(series_id, season) ON DELETE CASCADE
);

CREATE TABLE tv_skip_samples (
    episode_id uuid PRIMARY KEY REFERENCES tv_episodes(id) ON DELETE CASCADE,
    video_id uuid NOT NULL UNIQUE REFERENCES video_cloud_sources(video_id) ON DELETE CASCADE,
    ticket uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    state text NOT NULL DEFAULT 'idle' CHECK (state IN ('idle','running','ready','failed')),
    lease_until timestamptz,
    bytes bigint NOT NULL DEFAULT 0,
    elapsed_ms bigint NOT NULL DEFAULT 0,
    error text NOT NULL DEFAULT '',
    duration_ms bigint NOT NULL DEFAULT 0,
    fingerprint bytea,
    matched_peers text[],
    matched_previous boolean NOT NULL DEFAULT false,
    segments jsonb NOT NULL DEFAULT '[]',
    override_segments jsonb,
    CHECK ((state='running') = (lease_until IS NOT NULL)),
    CHECK ((state='ready') = (fingerprint IS NOT NULL))
);
CREATE INDEX tv_skip_running ON tv_skip_samples (lease_until) WHERE state='running';

-- 同季按距离取至多四份有效指纹。只有紧邻的上一集才参与回放匹配。
-- 补集、改号、失效和换源会改变参与者，旧匹配在重算前即不可见。
CREATE VIEW tv_skip_context AS
SELECT w.*, (w.peers=matched_peers AND w.has_previous=matched_previous) IS TRUE AS matched
FROM (
    SELECT e.series_id,e.season,s.episode_id,s.ticket,s.matched_peers,s.matched_previous,
        (array_remove(ARRAY[lag(s.ticket::text) OVER season_order,lead(s.ticket::text) OVER season_order,
            lag(s.ticket::text,2) OVER season_order,lead(s.ticket::text,2) OVER season_order,
            lag(s.ticket::text,3) OVER season_order,lead(s.ticket::text,3) OVER season_order,
            lag(s.ticket::text,4) OVER season_order,lead(s.ticket::text,4) OVER season_order],NULL))[1:4] AS peers,
        coalesce(lag(e.number) OVER season_order=e.number-1,false) AS has_previous
    FROM tv_skip_samples s
    JOIN tv_episodes e ON e.id=s.episode_id AND e.video_id=s.video_id
    JOIN videos v ON v.id=e.video_id AND v.type='episode' AND v.status='ready'
    JOIN video_cloud_sources c ON c.video_id=v.id AND NOT c.localized
    WHERE s.state='ready' AND NOT e.invalid
    WINDOW season_order AS (PARTITION BY e.series_id,e.season ORDER BY e.number)
) w;
