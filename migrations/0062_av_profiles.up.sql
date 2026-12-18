CREATE TABLE av_profiles (
 id uuid PRIMARY KEY, code text NOT NULL, revision bigint NOT NULL DEFAULT 1,
 content jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX av_profiles_code ON av_profiles(code);
CREATE TABLE av_bindings (
 video_id uuid PRIMARY KEY REFERENCES videos(id) ON DELETE CASCADE,
 profile_id uuid NOT NULL REFERENCES av_profiles(id)
);
CREATE INDEX av_bindings_profile ON av_bindings(profile_id);
CREATE TABLE av_jobs (
 id bigserial PRIMARY KEY, batch uuid NOT NULL, video_id uuid NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
 profile_id uuid REFERENCES av_profiles(id), mode text NOT NULL, site text NOT NULL DEFAULT '', state text NOT NULL DEFAULT '等待',
 message text NOT NULL DEFAULT '', attempt uuid, updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX av_jobs_active ON av_jobs(video_id) WHERE state IN ('等待','执行中');
CREATE UNIQUE INDEX av_jobs_active_profile ON av_jobs(profile_id) WHERE state IN ('等待','执行中');
CREATE TABLE av_snapshots (
 profile_id uuid NOT NULL REFERENCES av_profiles(id), job_id bigint NOT NULL, site text NOT NULL,
 captured_at timestamptz NOT NULL DEFAULT now(), result text NOT NULL, fields jsonb NOT NULL,
 PRIMARY KEY(profile_id,job_id,site)
);
CREATE TABLE av_translations (cache_key text PRIMARY KEY, translated text NOT NULL);
ALTER TABLE cloud_ingest_batches ADD COLUMN av_scrape boolean NOT NULL DEFAULT false;
