-- revision 用于编辑并发控制，updated_at 专用于首次增加可播放集。
ALTER TABLE tv_series
    ADD COLUMN revision INT NOT NULL DEFAULT 1,
    ADD COLUMN tmdb_id INT NOT NULL DEFAULT 0 CHECK (tmdb_id >= 0),
    ADD COLUMN poster TEXT NOT NULL DEFAULT '',
    ADD COLUMN backdrop TEXT NOT NULL DEFAULT '',
    ADD COLUMN rating DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN first_air_date TEXT NOT NULL DEFAULT '',
    ADD COLUMN actors TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN genres TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN expected INT NOT NULL DEFAULT 0,
    ADD COLUMN manual_fields TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN warnings TEXT[] NOT NULL DEFAULT '{}';
CREATE UNIQUE INDEX tv_series_tmdb ON tv_series(tmdb_id) WHERE tmdb_id > 0;

ALTER TABLE tv_seasons
    ADD COLUMN title TEXT NOT NULL DEFAULT '',
    ADD COLUMN description TEXT NOT NULL DEFAULT '',
    ADD COLUMN poster TEXT NOT NULL DEFAULT '',
    ADD COLUMN episode_count INT NOT NULL DEFAULT 0,
    ADD COLUMN completed BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN manual_end BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN synced BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE tv_episodes
    ADD COLUMN description TEXT NOT NULL DEFAULT '',
    ADD COLUMN still TEXT NOT NULL DEFAULT '',
    ADD COLUMN air_date TEXT NOT NULL DEFAULT '',
    ADD COLUMN invalid BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN manual BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN manual_title BOOLEAN NOT NULL DEFAULT FALSE;
UPDATE tv_episodes SET manual_title = TRUE WHERE title <> '';

CREATE TABLE tv_episode_exclusions (
    series_id UUID NOT NULL REFERENCES tv_series ON DELETE CASCADE,
    account_id TEXT NOT NULL,
    file_id TEXT NOT NULL,
    PRIMARY KEY(series_id,account_id,file_id)
);
