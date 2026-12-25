package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
)

// 先扫描外盘，再一次提交完整清单和批次状态。扫描失败时不持有事务。
func (s *ArchiveImportService) recordArchiveEntries(ctx context.Context, batchID uuid.UUID, batch models.ArchiveImportBatch) error {
	entries, err := scanArchiveEntriesContext(ctx, batch.ExtractedDir, batch)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	var fresh bool
	if err := tx.QueryRow(ctx, `SELECT workspace_generation FROM archive_import_batches WHERE id=$1 FOR UPDATE`, batchID).Scan(&fresh); err != nil {
		return err
	}
	if err := copyArchiveEntries(ctx, tx, batchID, entries); err != nil {
		return err
	}
	manifest := &ArchiveImportService{db: tx}
	if !fresh && len(entries) > 0 {
		if err := manifest.createArchiveDirectoryGroupsAndLinks(ctx, batchID); err != nil {
			return err
		}
	}
	if err := manifest.refreshArchiveBatchStats(ctx, batchID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// COPY 按行编码，避免一次性拼接 SQL 触及 PostgreSQL 绑定参数数量上限。
func copyArchiveEntries(ctx context.Context, tx pgx.Tx, batchID uuid.UUID, entries []archiveImportFileMeta) error {
	if len(entries) == 0 {
		return nil
	}
	columns := []string{
		"id", "batch_id", "relative_path", "file_path", "entry_type", "media_kind",
		"video_type", "file_size", "mime_type", "status", "reason", "title", "description",
		"tags", "video_collection_ids", "image_collection_ids", "metadata",
	}
	_, err := tx.CopyFrom(ctx, pgx.Identifier{"archive_import_files"}, columns, pgx.CopyFromSlice(len(entries), func(i int) ([]any, error) {
		e := entries[i]
		values := make([]any, 0, len(columns))
		values = append(values, uuid.New(), batchID, e.RelativePath, e.FilePath, e.EntryType, e.MediaKind,
			archiveImportVideoTypeOrDefault(e.VideoType), e.FileSize, e.MIMEType, e.Status, e.Reason, e.Title, e.Description)
		// 兼容目录行的 nil 切片，保持 JSON null 与 SQL NULL 的区别。
		for _, v := range []any{e.Tags, e.VideoCollectionIDs, e.ImageCollectionIDs, e.Metadata} {
			data, err := json.Marshal(v)
			if err != nil {
				return nil, err
			}
			values = append(values, data)
		}
		return values, nil
	}))
	if err != nil {
		return fmt.Errorf("insert archive file rows: %w", err)
	}
	return nil
}

func (s *ArchiveImportService) refreshArchiveBatchStats(ctx context.Context, batchID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
WITH counts AS (
 SELECT
  COUNT(*)::INT AS total,
  COUNT(*) FILTER (WHERE media_kind IN ('video', 'image'))::INT AS processable,
  COUNT(*) FILTER (WHERE status IN ('ready', 'existing'))::INT AS processed,
  COUNT(*) FILTER (WHERE status='skipped')::INT AS skipped,
  COUNT(*) FILTER (WHERE status='failed')::INT AS failed
 FROM archive_import_files
 WHERE batch_id=$1
), stats AS (
 SELECT counts.*, CASE
  WHEN processable=0 THEN 'ready'
  WHEN failed>0 THEN 'partial'
  WHEN processed>=processable THEN 'completed'
  ELSE 'ready' END AS next_status
 FROM counts
)
UPDATE archive_import_batches SET
 total_entries=total, processable_entries=processable, processed_entries=processed,
 skipped_entries=skipped, failed_entries=failed, status=next_status,
 completed_at=CASE WHEN next_status='completed' THEN clock_timestamp() END,
 updated_at=clock_timestamp()
FROM stats WHERE id=$1`, batchID)
	if err != nil {
		return fmt.Errorf("update archive batch stats: %w", err)
	}
	return nil
}

// ExpandNestedArchives 与提交、保存、删除、重新解压共用批次锁。
// 如果磁盘解包成功但数据库提交失败，下次补解仍会对照磁盘恢复清单。
func (s *ArchiveImportService) ExpandNestedArchives(ctx context.Context, batchID uuid.UUID, password string) (models.ArchiveImportBatch, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return models.ArchiveImportBatch{}, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,47))`, batchID.String()); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	manifest := &ArchiveImportService{db: tx}
	batch, err := manifest.GetBatch(ctx, batchID)
	if err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if batch.Status == "extracting" || batch.Status == "processing" || batch.Status == "uploaded" {
		return models.ArchiveImportBatch{}, ErrArchiveBatchBusy
	}
	jobs, err := workspaceActiveJobs(ctx, tx, batchID)
	if err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if len(jobs) > 0 {
		return models.ArchiveImportBatch{}, ErrArchiveBatchBusy
	}
	info, err := os.Stat(batch.ExtractedDir)
	if err != nil {
		return models.ArchiveImportBatch{}, fmt.Errorf("stat archive extracted directory: %w", err)
	}
	if !info.IsDir() {
		return models.ArchiveImportBatch{}, fmt.Errorf("archive extracted path is not a directory")
	}
	requestedMode := batch.EncodingRequestedMode
	if requestedMode == "" {
		requestedMode = archiveEncodingAuto
	}
	state := &archiveExtractState{}
	state.usage, err = state.usage.measure(ctx, batch.ExtractedDir, true)
	if err != nil {
		return models.ArchiveImportBatch{}, err
	}
	s.extractNestedArchives(ctx, batch.ExtractedDir, strings.TrimSpace(password), requestedMode, 1, state)
	if err := ctx.Err(); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	changed, err := reconcileArchiveEntriesAfterNestedExtract(ctx, tx, batch)
	if err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if !changed && state.nestedArchives == 0 {
		return batch, fmt.Errorf("没有成功解压新的嵌套压缩包；如嵌套包已加密，请补充密码后重试")
	}
	if err := manifest.refreshArchiveBatchStats(ctx, batchID); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	updated, err := manifest.GetBatch(ctx, batchID)
	if err != nil {
		return models.ArchiveImportBatch{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return models.ArchiveImportBatch{}, err
	}
	return updated, nil
}

func reconcileArchiveEntriesAfterNestedExtract(ctx context.Context, tx pgx.Tx, batch models.ArchiveImportBatch) (bool, error) {
	entries, err := scanArchiveEntriesContext(ctx, batch.ExtractedDir, batch)
	if err != nil {
		return false, err
	}
	rows, err := tx.Query(ctx, `SELECT id,relative_path,media_kind='archive' FROM archive_import_files WHERE batch_id=$1`, batch.ID)
	if err != nil {
		return false, err
	}
	existing := map[string]bool{}
	removed := map[string]uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		var rel string
		var archive bool
		if err := rows.Scan(&id, &rel, &archive); err != nil {
			rows.Close()
			return false, err
		}
		existing[rel] = true
		if archive {
			removed[rel] = id
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	added := entries[:0]
	for _, e := range entries {
		delete(removed, e.RelativePath)
		if !existing[e.RelativePath] {
			added = append(added, e)
		}
	}
	if len(removed) > 0 {
		ids := make([]uuid.UUID, 0, len(removed))
		for _, id := range removed {
			ids = append(ids, id)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM archive_import_files WHERE batch_id=$1 AND media_kind='archive' AND id=ANY($2)`, batch.ID, ids); err != nil {
			return false, err
		}
	}
	if err := copyArchiveEntries(ctx, tx, batch.ID, added); err != nil {
		return false, err
	}
	changed := len(added) > 0 || len(removed) > 0
	draft, _, err := readWorkspace(ctx, tx, batch.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return changed, nil
	}
	if err != nil {
		return false, err
	}
	manifest := &ArchiveImportService{db: tx}
	files, err := manifest.ListFiles(ctx, batch.ID)
	if err != nil {
		return false, err
	}
	if !mergeArchiveWorkspaceFiles(&draft, files) {
		return changed, nil
	}
	return true, writeRepairedWorkspace(ctx, tx, batch.ID, draft)
}

func writeRepairedWorkspace(ctx context.Context, tx pgx.Tx, id uuid.UUID, d ArchiveWorkspaceDraft) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE archive_import_workspaces SET draft=$2,version=version+1,updated_at=clock_timestamp() WHERE batch_id=$1`, id, raw)
	return err
}

// 用稳定文件 ID 保留已有节点的虚拟位置、手工命名、排除状态与分组。
// 不再存在的子包退出草稿，仅为新增文件及其目录补建节点和分组。
func mergeArchiveWorkspaceFiles(d *ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem) bool {
	current := make(map[string]bool, len(files))
	var added []models.ArchiveImportFileListItem
	for _, f := range files {
		if f.EntryType == "directory" {
			continue
		}
		id := f.ID.String()
		current[id] = true
		if _, ok := d.Files[id]; !ok {
			added = append(added, f)
		}
	}
	changed := false
	for id := range d.Files {
		if !current[id] {
			delete(d.Files, id)
			changed = true
		}
	}
	if len(added) == 0 {
		return changed
	}
	if d.Files == nil {
		d.Files = map[string]ArchiveWorkspaceFile{}
	}
	// 已有目录可复用，新节点与用户虚拟名称冲突时只给新节点加后缀。
	dirs := map[string]string{}
	occupied := map[string]bool{}
	key := func(parent, name string) string { return parent + "/" + strings.ToLower(name) }
	for _, dir := range d.Directories {
		k := key(dir.ParentID, dir.Name)
		dirs[k] = dir.ID
		occupied[k] = true
	}
	for _, f := range d.Files {
		occupied[key(f.DirectoryID, f.Name)] = true
	}
	nameFor := func(parent, name string) string {
		base := strings.TrimSpace(name)
		candidate := base
		for i := 2; occupied[key(parent, candidate)]; i++ {
			ext := path.Ext(base)
			candidate = fmt.Sprintf("%s（%d）%s", strings.TrimSuffix(base, ext), i, ext)
		}
		occupied[key(parent, candidate)] = true
		return candidate
	}
	for _, f := range added {
		parent := ""
		parts := strings.Split(f.RelativePath, "/")
		for _, name := range parts[:len(parts)-1] {
			k := key(parent, strings.TrimSpace(name))
			id := dirs[k]
			if id == "" {
				id = uuid.NewString()
				dirs[k] = id
				d.Directories = append(d.Directories, ArchiveWorkspaceDirectory{ID: id, ParentID: parent, Name: nameFor(parent, name)})
			}
			parent = id
		}
		d.Files[f.ID.String()] = ArchiveWorkspaceFile{DirectoryID: parent, Name: nameFor(parent, path.Base(f.RelativePath))}
	}
	generateWorkspaceDirectoryGroups(d, added, true)
	return true
}

// createArchiveDirectoryGroupsAndLinks turns the extracted path into a stable
// import tree and creates the default all-images-to-each-video links per folder.
func (s *ArchiveImportService) createArchiveDirectoryGroupsAndLinks(ctx context.Context, batchID uuid.UUID) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM archive_import_file_images WHERE video_file_id IN (SELECT id FROM archive_import_files WHERE batch_id=$1)`, batchID); err != nil {
		return fmt.Errorf("clear archive directory media links: %w", err)
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM archive_import_groups WHERE batch_id=$1`, batchID); err != nil {
		return fmt.Errorf("clear archive directory groups: %w", err)
	}
	if _, err := s.db.Exec(ctx, `
INSERT INTO archive_import_groups (id, batch_id, name, directory_path, note, media_kind)
SELECT
  gen_random_uuid(),
  f.batch_id,
  CASE WHEN directory_path = '' THEN '根目录' ELSE directory_path END,
  directory_path,
  '',
  CASE
    WHEN BOOL_OR(f.media_kind = 'video') AND BOOL_OR(f.media_kind = 'image') THEN 'mixed'
    WHEN BOOL_OR(f.media_kind = 'video') THEN 'video'
    ELSE 'image'
  END
FROM (
  SELECT
    batch_id,
    media_kind,
    CASE
      WHEN POSITION('/' IN relative_path) = 0 THEN ''
      ELSE REGEXP_REPLACE(relative_path, '/[^/]*$', '')
    END AS directory_path
  FROM archive_import_files
  WHERE batch_id=$1 AND entry_type='file' AND media_kind IN ('video','image')
) f
GROUP BY f.batch_id, f.directory_path
ON CONFLICT DO NOTHING
`, batchID); err != nil {
		return fmt.Errorf("create archive directory groups: %w", err)
	}
	if _, err := s.db.Exec(ctx, `
UPDATE archive_import_files f
SET group_id=g.id, updated_at=NOW()
FROM archive_import_groups g
WHERE g.batch_id=f.batch_id
  AND f.batch_id=$1
  AND f.entry_type='file'
  AND f.media_kind IN ('video','image')
  AND g.directory_path = CASE
    WHEN POSITION('/' IN f.relative_path) = 0 THEN ''
    ELSE REGEXP_REPLACE(f.relative_path, '/[^/]*$', '')
  END
`, batchID); err != nil {
		return fmt.Errorf("assign archive files to directory groups: %w", err)
	}
	if _, err := s.db.Exec(ctx, `
INSERT INTO archive_import_file_images (video_file_id, image_file_id, source)
SELECT v.id, i.id, 'directory'
FROM archive_import_files v
JOIN archive_import_files i ON i.batch_id=v.batch_id AND i.group_id=v.group_id
WHERE v.batch_id=$1 AND v.media_kind='video' AND i.media_kind='image'
ON CONFLICT (video_file_id, image_file_id) DO NOTHING
`, batchID); err != nil {
		return fmt.Errorf("create archive directory media links: %w", err)
	}
	return nil
}

func scanArchiveEntries(extractedDir string, batch models.ArchiveImportBatch) ([]archiveImportFileMeta, error) {
	return scanArchiveEntriesContext(context.Background(), extractedDir, batch)
}

func scanArchiveEntriesContext(ctx context.Context, extractedDir string, batch models.ArchiveImportBatch) ([]archiveImportFileMeta, error) {
	extractedDir = strings.TrimSpace(extractedDir)
	if extractedDir == "" {
		return nil, nil
	}
	items := make([]archiveImportFileMeta, 0, 64)
	err := filepath.WalkDir(extractedDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, relErr := filepath.Rel(extractedDir, path)
		if relErr != nil {
			return relErr
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			items = append(items, archiveImportFileMeta{
				RelativePath: rel,
				FilePath:     path,
				EntryType:    "directory",
				MediaKind:    "directory",
				VideoType:    "short",
				Status:       "skipped",
				Reason:       "directory",
				Title:        deriveArchiveFileTitle(rel),
			})
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return infoErr
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("文件清单不接受链接或特殊文件: %s", rel)
		}
		mediaKind, mimeType, videoType, reason := classifyArchiveFile(path)
		status := "pending"
		if mediaKind == "archive" {
			status = "skipped"
			reason = "nested_archive_extract_failed"
		} else if mediaKind == "other" {
			status = "skipped"
			if reason == "" {
				reason = "unsupported_file_type"
			}
		}
		item := archiveImportFileMeta{
			RelativePath:       rel,
			FilePath:           path,
			EntryType:          "file",
			MediaKind:          mediaKind,
			VideoType:          videoType,
			FileSize:           info.Size(),
			MIMEType:           mimeType,
			Status:             status,
			Reason:             reason,
			Title:              archiveFileTitleForScannedFile(mediaKind, rel, batch),
			Description:        batch.DefaultDescription,
			Tags:               append([]string{}, batch.DefaultTags...),
			VideoCollectionIDs: append([]uuid.UUID{}, batch.DefaultVideoCollectionIDs...),
			ImageCollectionIDs: archiveImageCollectionsForScannedFile(mediaKind, batch.DefaultImageCollectionIDs),
			Metadata: map[string]any{
				"original_filename": filepath.Base(rel),
				"relative_path":     rel,
			},
		}
		items = append(items, item)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan extracted archive entries: %w", err)
	}
	return items, nil
}
