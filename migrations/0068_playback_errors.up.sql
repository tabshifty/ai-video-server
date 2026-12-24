CREATE TABLE playback_errors (
    id bigserial PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    user_id uuid NOT NULL,
    video_id uuid NOT NULL,
    entry text NOT NULL,
    device text NOT NULL,
    version text NOT NULL,
    position_ms bigint NOT NULL,
    retries integer NOT NULL,
    code text NOT NULL,
    cause text NOT NULL,
    http_status integer NOT NULL
);
CREATE INDEX playback_errors_created ON playback_errors(created_at);
CREATE INDEX playback_errors_user_time ON playback_errors(user_id, created_at);
CREATE INDEX playback_errors_video ON playback_errors(video_id, id DESC);
