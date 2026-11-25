-- 仅恢复空表结构；已删除的电视剧数据不可通过回滚还原。
CREATE TABLE IF NOT EXISTS series (
    id SERIAL PRIMARY KEY,
    tmdb_id INT UNIQUE,
    title VARCHAR(255) NOT NULL,
    overview TEXT,
    poster_path VARCHAR(255),
    backdrop_path VARCHAR(255),
    first_air_date DATE,
    number_of_seasons INT,
    number_of_episodes INT,
    active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE IF NOT EXISTS seasons (
    id SERIAL PRIMARY KEY,
    series_id INT NOT NULL REFERENCES series(id) ON DELETE CASCADE,
    season_number INT NOT NULL,
    name VARCHAR(255),
    overview TEXT,
    poster_path VARCHAR(255),
    air_date DATE,
    UNIQUE(series_id, season_number)
);

CREATE TABLE IF NOT EXISTS episodes (
    id SERIAL PRIMARY KEY,
    season_id INT NOT NULL REFERENCES seasons(id) ON DELETE CASCADE,
    episode_number INT NOT NULL,
    title VARCHAR(255),
    overview TEXT,
    still_path VARCHAR(255),
    runtime INT,
    air_date DATE,
    video_id UUID UNIQUE REFERENCES videos(id) ON DELETE SET NULL,
    UNIQUE(season_id, episode_number)
);

DROP TABLE IF EXISTS tv_series_purge_files;
