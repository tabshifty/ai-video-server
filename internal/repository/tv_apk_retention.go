package repository

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
)

// 同一应用的上传共用事务锁，即使两个新版本都没有可锁的行也要依次计算保留范围。
func lockAppUploads(ctx context.Context, tx pgx.Tx, clientType string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('app-apks:' || $1::text, 0))`, clientType)
	if err != nil {
		return fmt.Errorf("lock app uploads: %w", err)
	}
	return nil
}

// 调用者已锁定待删记录。先记下文件，再让外键级联删除所有架构的子记录。
func deleteAppReleasesTx(ctx context.Context, tx pgx.Tx, ids []int64) error {
	if _, err := tx.Exec(ctx, `
INSERT INTO app_apk_cleanup (client_type, version_code, stored_path)
SELECT r.client_type, r.version_code, a.stored_path
FROM tv_app_releases r JOIN tv_app_release_apks a ON a.release_id = r.id
WHERE r.id = ANY($1::bigint[])
ON CONFLICT DO NOTHING`, ids); err != nil {
		return fmt.Errorf("queue deleted app files: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM tv_app_releases WHERE id = ANY($1::bigint[])`, ids); err != nil {
		return fmt.Errorf("delete app releases: %w", err)
	}
	return nil
}

func retainAppReleasesTx(ctx context.Context, tx pgx.Tx, uploaded models.TVAppReleaseRecord) error {
	rows, err := tx.Query(ctx, `
SELECT id FROM tv_app_releases WHERE client_type = $1
ORDER BY version_code DESC OFFSET $2 FOR UPDATE`, uploaded.ClientType, models.AppReleaseRetention)
	if err != nil {
		return fmt.Errorf("find expired app releases: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return fmt.Errorf("read expired app releases: %w", err)
	}
	if len(ids) == 0 {
		return nil
	}
	if slices.Contains(ids, uploaded.ID) {
		return models.NewTVAPKDomainError(models.TVAPKErrorInvalidVersion, "版本号低于已保留的最新三版，未保存此安装包")
	}
	if err := deleteAppReleasesTx(ctx, tx, ids); err != nil {
		return err
	}
	return recalcTVAppRecommendationsTx(ctx, tx, uploaded.ClientType)
}

// PendingAppAPKFiles 排除仍被其他安装包引用的路径。
func (r *VideoRepository) PendingAppAPKFiles(ctx context.Context, clientType string) ([]models.AppAPKCleanupFile, error) {
	rows, err := r.pool.Query(ctx, `
SELECT c.version_code, c.stored_path FROM app_apk_cleanup c
WHERE c.client_type = $1
  AND NOT EXISTS (SELECT 1 FROM tv_app_release_apks a WHERE a.stored_path = c.stored_path)`, clientType)
	if err != nil {
		return nil, fmt.Errorf("list pending apk files: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[models.AppAPKCleanupFile])
}

// FinishAppAPKCleanup 仅确认已删除或已不存在的文件。
func (r *VideoRepository) FinishAppAPKCleanup(ctx context.Context, clientType string, paths []string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM app_apk_cleanup WHERE client_type = $1 AND stored_path = ANY($2::text[])`, clientType, paths)
	return err
}
