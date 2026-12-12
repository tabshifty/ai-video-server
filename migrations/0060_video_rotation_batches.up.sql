CREATE TABLE video_rotation_batches (
    id UUID PRIMARY KEY,
    requested_by UUID NOT NULL,
    angle INT CHECK (angle IN (90, 180, 270)),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    previewed_at TIMESTAMPTZ,
    submitted_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);

CREATE TABLE video_rotation_batch_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_id UUID NOT NULL REFERENCES video_rotation_batches(id) ON DELETE CASCADE,
    -- 保留已删除视频的批次结果。
    video_id UUID NOT NULL,
    title TEXT NOT NULL,
    position BIGINT NOT NULL,
    status TEXT NOT NULL DEFAULT 'checking'
        CHECK (status IN ('checking', 'ready', 'queued', 'starting', 'cleanup', 'succeeded', 'skipped', 'failed', 'stopped')),
    version TEXT NOT NULL DEFAULT '',
    reason TEXT NOT NULL DEFAULT '',
    temporary_bytes BIGINT NOT NULL DEFAULT 0 CHECK (temporary_bytes >= 0),
    UNIQUE (batch_id, video_id),
    UNIQUE (batch_id, position)
);

CREATE UNIQUE INDEX video_rotation_batch_current ON video_rotation_batch_items(batch_id) WHERE status = 'starting';
CREATE INDEX video_rotation_batch_item_status ON video_rotation_batch_items(batch_id, status, position);
CREATE INDEX video_rotation_batches_active ON video_rotation_batches(submitted_at) WHERE submitted_at IS NOT NULL AND finished_at IS NULL;
CREATE INDEX video_rotation_batches_finished ON video_rotation_batches(finished_at DESC) WHERE finished_at IS NOT NULL;
CREATE INDEX video_rotation_batches_drafts ON video_rotation_batches(created_at) WHERE submitted_at IS NULL;
CREATE INDEX video_rotation_batches_previewed ON video_rotation_batches(previewed_at) WHERE submitted_at IS NULL;
