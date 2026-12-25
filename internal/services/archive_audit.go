package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sys/unix"
)

type ArchiveSourceCandidate struct {
	Owner string
	Size  int64
}

// 只读取编号。兼容旧版相对路径、不同存储根和跨视频路径引用。
const archiveSourceReferences = `
WITH paths(p) AS (
  SELECT unnest(ARRAY[original_path,transcoded_path,thumbnail_path]) FROM videos
  UNION ALL SELECT unnest(ARRAY[input_path,original_path,output_path]) FROM video_rotation_jobs
  UNION ALL SELECT source_path FROM cloud_download_imports
  UNION ALL SELECT source_path FROM drama_import_batches
  UNION ALL SELECT file_path FROM archive_import_files
), owners AS (
  SELECT (regexp_match(lower(replace(p,chr(92),'/')),
         '(?:^|/)([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})/source-original[.][^/]+$'))[1] AS owner_id
  FROM paths WHERE p ILIKE '%source-original.%'
)
SELECT id::text FROM videos
UNION SELECT owner_id FROM owners WHERE owner_id IS NOT NULL;
`

func archiveSourceOwners(ctx context.Context, pool *pgxpool.Pool) (map[string]bool, error) {
	known := make(map[string]bool)
	err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, archiveSourceReferences)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			known[id] = true
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(known) == 0 {
			return fmt.Errorf("数据库未返回可核对的引用")
		}
		return nil
	})
	return known, err
}

// 仅列出待人工复核的源文件，不执行删除或数据库写入。
func AuditArchiveSources(ctx context.Context, pool *pgxpool.Pool, root string) ([]ArchiveSourceCandidate, error) {
	return auditArchiveSources(ctx, pool, root, time.Now().Add(-24*time.Hour))
}

func auditArchiveSources(ctx context.Context, pool *pgxpool.Pool, root string, cutoff time.Time) ([]ArchiveSourceCandidate, error) {
	base := filepath.Join(root, "videos")
	resolved, err := filepath.EvalSymlinks(base)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(base) || resolved != base {
		return nil, fmt.Errorf("请使用实际存储根的绝对路径")
	}
	known, err := archiveSourceOwners(ctx, pool)
	if err != nil {
		return nil, err
	}
	dirs, err := os.ReadDir(base)
	if err != nil {
		return nil, err
	}
	var result []ArchiveSourceCandidate
	pattern := regexp.MustCompile(`^source-original[.][A-Za-z0-9]+$`)
	for _, dir := range dirs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id := strings.ToLower(dir.Name())
		if !dir.IsDir() || known[id] || len(id) != 36 || uuid.Validate(id) != nil {
			continue
		}
		path := filepath.Join(base, dir.Name())
		info, err := archiveSourceStat(path, cutoff)
		if err != nil {
			return nil, err
		}
		if info == nil || info.Mode&unix.S_IFMT != unix.S_IFDIR {
			continue
		}
		files, err := os.ReadDir(path)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			if !pattern.MatchString(file.Name()) {
				continue
			}
			info, err := archiveSourceStat(filepath.Join(path, file.Name()), cutoff)
			if err != nil {
				return nil, err
			}
			if info != nil && info.Nlink == 1 && info.Mode&unix.S_IFMT == unix.S_IFREG {
				result = append(result, ArchiveSourceCandidate{id, info.Size})
			}
		}
	}
	// 外盘扫描可能耗时较长。用新的只读事务排除在扫描期间已入库的文件。
	if len(result) > 0 {
		current, err := archiveSourceOwners(ctx, pool)
		if err != nil {
			return nil, err
		}
		result = slices.DeleteFunc(result, func(row ArchiveSourceCandidate) bool { return current[row.Owner] })
	}
	return result, nil
}

func archiveSourceStat(path string, cutoff time.Time) (*unix.Stat_t, error) {
	var info unix.Stat_t
	if err := unix.Lstat(path, &info); err != nil {
		return nil, err
	}
	if time.Unix(info.Mtim.Unix()).After(cutoff) || time.Unix(info.Ctim.Unix()).After(cutoff) {
		return nil, nil
	}
	return &info, nil
}
