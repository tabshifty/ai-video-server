ALTER TABLE cloud_download_tasks DROP CONSTRAINT cloud_download_tasks_source_check;
ALTER TABLE cloud_download_tasks ADD CONSTRAINT cloud_download_tasks_source_check
 CHECK(source IN ('manual','forum_post','toolbox','ltx'));
ALTER TABLE cloud_magnet_files ADD COLUMN ltx_parent text NOT NULL DEFAULT '',
 ADD COLUMN ltx_code text NOT NULL DEFAULT '', ADD COLUMN ltx_reason text NOT NULL DEFAULT '';

CREATE TABLE ltx_settings (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 target jsonb NOT NULL DEFAULT '{}', owner_id uuid,
 auto_new boolean NOT NULL DEFAULT false, auto_history boolean NOT NULL DEFAULT false,
 auto_translate boolean NOT NULL DEFAULT true, concurrency int NOT NULL DEFAULT 2 CHECK(concurrency BETWEEN 1 AND 8),
 interval_seconds int NOT NULL DEFAULT 30 CHECK(interval_seconds BETWEEN 1 AND 3600),
 reserve_gb int NOT NULL DEFAULT 0 CHECK(reserve_gb BETWEEN 0 AND 1000000),
 next_submit timestamptz NOT NULL DEFAULT now(), problem text NOT NULL DEFAULT '',
 recheck boolean NOT NULL DEFAULT false
);
INSERT INTO ltx_settings DEFAULT VALUES;

-- 一个来源条目最多有一个处理进度。原始链接和临时凭据不复制到审核结果。
CREATE TABLE ltx_entries (
 resource_id bigint PRIMARY KEY REFERENCES ltx_resources(id),
 state text NOT NULL CHECK(state IN ('unchecked','available','matched','review','queued','downloading','blocked','failed','linked','ignored')),
 revision bigint NOT NULL DEFAULT 1,
 effective_code text NOT NULL, normalized text NOT NULL,
 reason text NOT NULL DEFAULT '', matches jsonb NOT NULL DEFAULT '[]',
 video_id uuid REFERENCES videos(id) ON DELETE SET NULL,
 task_id bigint REFERENCES cloud_download_tasks(id), link_id bigint REFERENCES ltx_links(id),
 origin text NOT NULL DEFAULT '' CHECK(origin IN ('','manual','history','new')),
 owner_id uuid, target jsonb NOT NULL DEFAULT '{}', charged_date date, charged_code text,
 checked_links timestamptz NOT NULL, retry_new_links boolean NOT NULL DEFAULT false,
 manually_matched boolean NOT NULL DEFAULT false,
 lease uuid, lease_end timestamptz, due timestamptz NOT NULL DEFAULT now(),
 av_job_id bigint REFERENCES av_jobs(id) ON DELETE SET NULL, profile_id uuid REFERENCES av_profiles(id) ON DELETE SET NULL,
 translation_state text NOT NULL DEFAULT '', translation_note text NOT NULL DEFAULT '',
 fields jsonb NOT NULL DEFAULT '{}', translation_field text NOT NULL DEFAULT '',
 translate_lease uuid, translate_until timestamptz,
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ltx_state ON ltx_entries(state,due);
CREATE INDEX ltx_by_code ON ltx_entries(normalized);
CREATE UNIQUE INDEX ltx_daily ON ltx_entries(charged_date,charged_code) WHERE charged_date IS NOT NULL;
CREATE UNIQUE INDEX ltx_number_busy ON ltx_entries(normalized)
 WHERE normalized<>'' AND state IN ('queued','blocked','downloading');
CREATE UNIQUE INDEX ltx_task ON ltx_entries(task_id) WHERE task_id IS NOT NULL;
CREATE INDEX ltx_linked_video ON ltx_entries(video_id) WHERE state='linked';
CREATE UNIQUE INDEX ltx_job ON ltx_entries(av_job_id) WHERE av_job_id IS NOT NULL;

CREATE TABLE ltx_attempts (
 id bigserial PRIMARY KEY, resource_id bigint NOT NULL REFERENCES ltx_resources(id),
 link_id bigint NOT NULL REFERENCES ltx_links(id), task_id bigint NOT NULL REFERENCES cloud_download_tasks(id),
 state text NOT NULL, reason text NOT NULL DEFAULT '', created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ltx_attempts_by_entry ON ltx_attempts(resource_id,id);
CREATE TABLE ltx_decisions (
 id bigserial PRIMARY KEY, resource_id bigint NOT NULL REFERENCES ltx_resources(id), owner_id uuid NOT NULL,
 action text NOT NULL, revision bigint NOT NULL, code text NOT NULL, video_id uuid, candidate_id uuid,
 created_at timestamptz NOT NULL DEFAULT now()
);
