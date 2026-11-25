package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"

	"video-server/internal/config"
	"video-server/internal/database"
)

func main() {
	_ = godotenv.Load()

	var (
		dryRun = flag.Bool("dry-run", false, "只打印待删除文件，不实际删除")
	)
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("加载配置失败", "error", err)
		os.Exit(1)
	}
	ctx := context.Background()
	pool, err := database.NewPostgres(ctx, cfg.PostgresDSN)
	if err != nil {
		slog.Error("连接 PostgreSQL 失败", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	hasManifest := false
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.tv_series_purge_files') IS NOT NULL`).Scan(&hasManifest); err != nil {
		slog.Error("检查电视剧清理清单失败", "error", err)
		os.Exit(1)
	}

	failed := 0
	if hasManifest {
		rows, err := pool.Query(ctx, `SELECT path FROM tv_series_purge_files ORDER BY path`)
		if err != nil {
			slog.Error("读取电视剧清理清单失败", "error", err)
			os.Exit(1)
		}
		var paths []string
		for rows.Next() {
			var path string
			if err := rows.Scan(&path); err != nil {
				rows.Close()
				slog.Error("读取清理路径失败", "error", err)
				os.Exit(1)
			}
			paths = append(paths, path)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			slog.Error("遍历清理清单失败", "error", err)
			os.Exit(1)
		}

		for _, raw := range paths {
			path := strings.TrimSpace(raw)
			if path == "" || strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
				if !*dryRun {
					_, _ = pool.Exec(ctx, `DELETE FROM tv_series_purge_files WHERE path = $1`, raw)
				}
				continue
			}
			if *dryRun {
				fmt.Printf("[dry-run] 删除文件 %s\n", path)
				continue
			}
			if err := removeRegularFile(path); err != nil {
				failed++
				slog.Warn("删除电视剧文件失败", "path", path, "error", err)
				continue
			}
			if _, err := pool.Exec(ctx, `DELETE FROM tv_series_purge_files WHERE path = $1`, raw); err != nil {
				failed++
				slog.Warn("删除清理清单记录失败", "path", path, "error", err)
			}
		}
	} else {
		slog.Info("未找到 tv_series_purge_files，迁移 0054 可能尚未执行")
	}

	if !*dryRun {
		seriesDir := filepath.Join(cfg.StorageRoot, "tv", "series")
		if err := os.RemoveAll(seriesDir); err != nil {
			failed++
			slog.Warn("删除电视剧图片目录失败", "path", seriesDir, "error", err)
		} else {
			fmt.Printf("已删除电视剧图片目录 %s\n", seriesDir)
		}
		_ = os.Remove(filepath.Join(cfg.StorageRoot, "tv"))
	}

	if failed > 0 {
		slog.Error("电视剧文件清理未完全成功", "failed", failed)
		os.Exit(1)
	}
	if hasManifest && !*dryRun {
		var remaining int64
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM tv_series_purge_files`).Scan(&remaining); err == nil && remaining == 0 {
			if _, err := pool.Exec(ctx, `DROP TABLE IF EXISTS tv_series_purge_files`); err != nil {
				slog.Warn("删除清理清单表失败", "error", err)
			}
		}
	}
	fmt.Println("电视剧文件清理完成")
}

func removeRegularFile(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("路径是目录，拒绝删除：%s", path)
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
