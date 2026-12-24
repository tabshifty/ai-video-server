-- 分集的视频编号在换绑和暂时解绑期间保持稳定，空位可以暂时没有视频。
ALTER TABLE videos DROP CONSTRAINT IF EXISTS videos_type_check;
ALTER TABLE videos ADD CONSTRAINT videos_type_check CHECK (type IN ('short','movie','av','drama','episode'));

CREATE TABLE tv_series (
    id UUID PRIMARY KEY,
    title TEXT NOT NULL CHECK (btrim(title) <> ''),
    year INT NOT NULL DEFAULT 0,
    description TEXT NOT NULL DEFAULT '',
    completed BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE tv_seasons (
    series_id UUID NOT NULL REFERENCES tv_series ON DELETE CASCADE,
    season INT NOT NULL CHECK (season BETWEEN 1 AND 999),
    PRIMARY KEY(series_id, season)
);
CREATE TABLE tv_episodes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    series_id UUID NOT NULL,
    season INT NOT NULL,
    number INT NOT NULL CHECK (number BETWEEN 1 AND 9999),
    title TEXT NOT NULL DEFAULT '',
    video_id UUID UNIQUE REFERENCES videos ON DELETE SET NULL,
    revision INT NOT NULL DEFAULT 1,
    UNIQUE(series_id, season, number),
    FOREIGN KEY(series_id, season) REFERENCES tv_seasons ON DELETE CASCADE
);
