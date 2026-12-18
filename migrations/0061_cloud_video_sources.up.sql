CREATE TABLE video_cloud_sources (
    video_id UUID PRIMARY KEY REFERENCES videos(id) ON DELETE CASCADE,
    account_id TEXT NOT NULL,
    file_id TEXT NOT NULL,
    pick_code TEXT NOT NULL,
    file_name TEXT NOT NULL,
    file_size BIGINT NOT NULL DEFAULT 0,
    sha1 TEXT NOT NULL DEFAULT '',
    local_state TEXT NOT NULL DEFAULT 'idle' CHECK(local_state IN ('idle','queued','running','failed')),
    local_attempt UUID,
    touched_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    localized BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE (account_id, file_id)
);
CREATE UNIQUE INDEX video_cloud_identity ON video_cloud_sources(account_id, sha1) WHERE sha1 <> '';
ALTER TABLE cloud_download_tasks ADD COLUMN cloud_only BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE cloud_ingest_batches ADD COLUMN cloud_only BOOLEAN NOT NULL DEFAULT FALSE;
