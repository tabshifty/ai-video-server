package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
)

const avScraperConfigKey = "av_scraper_config"

func (r *VideoRepository) GetAVScraperConfig(ctx context.Context) (models.AVScraperSiteConfig, error) {
	var raw []byte
	err := r.pool.QueryRow(ctx, `SELECT value FROM admin_settings WHERE key = $1`, avScraperConfigKey).Scan(&raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.AVScraperSiteConfig{}, nil
		}
		return models.AVScraperSiteConfig{}, fmt.Errorf("get av scraper config: %w", err)
	}
	var cfg models.AVScraperSiteConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return models.AVScraperSiteConfig{}, fmt.Errorf("decode av scraper config: %w", err)
	}
	cfg.PosterCropConfigured = true
	return cfg, nil
}

func (r *VideoRepository) UpsertAVScraperConfig(ctx context.Context, cfg models.AVScraperSiteConfig) error {
	payload, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode av scraper config: %w", err)
	}
	_, err = r.pool.Exec(ctx, `
INSERT INTO admin_settings(key, value, updated_at)
VALUES ($1, $2::jsonb, NOW())
ON CONFLICT (key)
DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()
`, avScraperConfigKey, payload)
	if err != nil {
		return fmt.Errorf("upsert av scraper config: %w", err)
	}
	return nil
}

// 会话密文单独保存，避免配置回显和整表单更新覆盖会话。
func (r *VideoRepository) GetAVSession(ctx context.Context, site string) (string, error) {
	var sealed string
	err := r.pool.QueryRow(ctx, `SELECT value->>'sealed' FROM admin_settings WHERE key=$1`, "av_session_"+site).Scan(&sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return sealed, err
}
func (r *VideoRepository) SetAVSession(ctx context.Context, site, sealed string) error {
	key := "av_session_" + site
	if sealed == "" {
		_, err := r.pool.Exec(ctx, `DELETE FROM admin_settings WHERE key=$1`, key)
		return err
	}
	_, err := r.pool.Exec(ctx, `INSERT INTO admin_settings(key,value,updated_at) VALUES ($1,jsonb_build_object('sealed',$2::text),NOW())
 ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value,updated_at=NOW()`, key, sealed)
	return err
}

// TMDBPolicy 单独存储，避免与 AV 站点配置整表更新相互覆盖。
func (r *VideoRepository) TMDBPolicy(ctx context.Context) (models.AVSitePolicy, error) {
	var p models.AVSitePolicy
	err := r.pool.QueryRow(ctx, `SELECT value FROM admin_settings WHERE key='tmdb_network'`).Scan(&p)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.AVSitePolicy{Mode: "inherit"}, nil
	}
	return p, err
}

// SetTMDBPolicy 保存 API 与图片共用的网络策略。
func (r *VideoRepository) SetTMDBPolicy(ctx context.Context, p models.AVSitePolicy) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO admin_settings(key,value,updated_at) VALUES('tmdb_network',$1,now())
 ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=now()`, p)
	return err
}
