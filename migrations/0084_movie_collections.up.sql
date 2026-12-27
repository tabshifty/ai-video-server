CREATE TABLE movie_collections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title VARCHAR(120) NOT NULL CHECK (btrim(title) <> ''),
    description TEXT NOT NULL DEFAULT '',
    sort_order INTEGER NOT NULL DEFAULT 0,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    cover_data BYTEA CHECK (octet_length(cover_data) <= 2097152),
    cover_video_id UUID REFERENCES videos(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (cover_data IS NULL OR cover_video_id IS NULL)
);

CREATE TABLE movie_collection_videos (
    collection_id UUID NOT NULL REFERENCES movie_collections(id) ON DELETE CASCADE,
    video_id UUID NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    PRIMARY KEY (collection_id, video_id)
);
CREATE INDEX movie_collection_videos_video_idx ON movie_collection_videos(video_id);
