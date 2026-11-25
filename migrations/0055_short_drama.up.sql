-- 短剧：单季、按集号顺序观看；每集复用 videos 行，以 type='drama' 与短视频区分。
-- 详见 docs/短剧功能设计.md 与 docs/adr/0039-short-drama-episodes-as-video-rows.md。

ALTER TABLE videos DROP CONSTRAINT IF EXISTS videos_type_check;

ALTER TABLE videos
    ADD CONSTRAINT videos_type_check
        CHECK (type IN ('short','movie','av','drama'));

CREATE TABLE IF NOT EXISTS dramas (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    cover_path TEXT NOT NULL DEFAULT '',
    year INT,
    region TEXT NOT NULL DEFAULT '',
    tags TEXT[] NOT NULL DEFAULT '{}'::text[],
    status TEXT NOT NULL DEFAULT 'ongoing'
        CHECK (status IN ('ongoing','completed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_dramas_updated ON dramas(updated_at DESC);

CREATE TABLE IF NOT EXISTS drama_episodes (
    drama_id UUID NOT NULL REFERENCES dramas(id) ON DELETE CASCADE,
    episode_no INT NOT NULL CHECK (episode_no > 0 AND episode_no <= 9999),
    video_id UUID NOT NULL UNIQUE REFERENCES videos(id) ON DELETE CASCADE,
    title TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (drama_id, episode_no)
);

CREATE INDEX IF NOT EXISTS idx_drama_episodes_video ON drama_episodes(video_id);
