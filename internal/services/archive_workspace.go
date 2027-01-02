package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

// ErrArchiveWorkspaceConflict means a newer saved draft must be loaded before editing.
var ErrArchiveWorkspaceConflict = errors.New("工作区已在其他窗口更新，请保留当前编辑并重新加载后再操作")

// ArchiveWorkspaceResponse combines saved editing state with current processing progress.
type ArchiveWorkspaceResponse struct {
	Receipt *ArchiveSubmissionReceipt `json:"-"`
	Catalog []ArchiveCollectionOption `json:"catalog,omitempty"`
	ArchiveCursor
	Batch     models.ArchiveImportBatch          `json:"batch"`
	Version   int64                              `json:"version"`
	Draft     ArchiveWorkspaceDraft              `json:"draft"`
	Files     []models.ArchiveImportFileListItem `json:"files"`
	Effective map[string]ArchiveWorkspaceValues  `json:"effective"`
	Jobs      []ArchiveWorkspaceJob              `json:"jobs"`
}

// ArchiveWorkspaceJob is one persistent import attempt and its immutable resolved values.
type ArchiveWorkspaceJob struct {
	ID        uuid.UUID              `json:"id"`
	FileID    uuid.UUID              `json:"file_id"`
	Snapshot  ArchiveWorkspaceValues `json:"snapshot"`
	State     string                 `json:"state"`
	LastError string                 `json:"last_error"`
}

// ArchiveWorkspaceSave carries the draft version used for optimistic concurrency control.
type ArchiveWorkspaceSave struct {
	GroupAdditions []ArchiveGroupAddition `json:"group_additions,omitempty"`
	Version        int64                  `json:"version"`
	Draft          ArchiveWorkspaceDraft  `json:"draft"`
	Cursor         *ArchiveCursor         `json:"cursor,omitempty"`
	MergeIDs       []string               `json:"merge_ids,omitempty"`
}

// ArchiveWorkspaceSubmit captures an explicit selection from a saved draft.
type ArchiveWorkspaceSubmit struct {
	BatchImport  *ArchiveFolderBatch           `json:"batch_import,omitempty"`
	SubmissionID *uuid.UUID                    `json:"submission_id,omitempty"`
	Version      int64                         `json:"version"`
	FileIDs      []uuid.UUID                   `json:"file_ids,omitempty"`
	DirectImport *ArchiveWorkspaceDirectImport `json:"direct_import,omitempty"`
}

// ArchiveSubmissionReceipt 仅确认事务已提交，处理结果由工作台增量进度提供。
type ArchiveSubmissionReceipt struct {
	SubmissionID uuid.UUID `json:"submission_id"`
	Accepted     int       `json:"accepted"`
}

// ArchiveWorkspaceDirectImport 将文件和一次性属性一起提交，旧服务不会按原分组误入库。
type ArchiveWorkspaceDirectImport struct {
	FileIDs []uuid.UUID            `json:"file_ids"`
	Config  ArchiveWorkspaceConfig `json:"config"`
}

type archiveWorkspaceEnqueuer interface{ EnqueueArchiveWorkspace(uuid.UUID) error }

func (s *ArchiveImportService) lockWorkspaceBatch(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,47))`, id.String()); err != nil {
		return err
	}
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM archive_import_batches WHERE id=$1`, id).Scan(&status); err != nil {
		return err
	}
	switch status {
	case "uploaded", "extracting", "needs_password", "needs_encoding":
		return fmt.Errorf("请先完成压缩包解压")
	case "failed":
		var count int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM archive_import_files WHERE batch_id=$1`, id).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			return fmt.Errorf("请先重试解压")
		}
	}
	return nil
}

func readWorkspace(ctx context.Context, tx pgx.Tx, id uuid.UUID) (ArchiveWorkspaceDraft, int64, error) {
	var raw []byte
	var version int64
	err := tx.QueryRow(ctx, `SELECT draft,version FROM archive_import_workspaces WHERE batch_id=$1`, id).Scan(&raw, &version)
	if err != nil {
		return ArchiveWorkspaceDraft{}, 0, err
	}
	var draft ArchiveWorkspaceDraft
	if err := json.Unmarshal(raw, &draft); err != nil {
		return ArchiveWorkspaceDraft{}, 0, err
	}
	normalizeWorkspaceNames(&draft)
	return draft, version, nil
}

// GetArchiveWorkspace lazily adapts old batches without recreating their groups or overrides.
func (s *ArchiveImportService) GetArchiveWorkspace(ctx context.Context, id uuid.UUID) (ArchiveWorkspaceResponse, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	defer tx.Rollback(ctx)
	if err = s.lockWorkspaceBatch(ctx, tx, id); err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	// 在同一把批次锁下读取文件和草稿，避免补解提交后仍携带旧版本。
	manifest := &ArchiveImportService{db: tx}
	cursor, err := manifest.archiveCursor(ctx, id)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	batch, err := manifest.GetBatch(ctx, id)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	files, err := manifest.ListFiles(ctx, id)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	draft, version, err := readWorkspace(ctx, tx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		groups, e := manifest.ListGroups(ctx, id)
		if e != nil {
			return ArchiveWorkspaceResponse{}, e
		}
		var fresh bool
		if e = tx.QueryRow(ctx, `SELECT workspace_generation FROM archive_import_batches WHERE id=$1`, id).Scan(&fresh); e != nil {
			return ArchiveWorkspaceResponse{}, e
		}
		draft = newArchiveWorkspace(batch, files, groups, fresh)
		raw, e := json.Marshal(draft)
		if e != nil {
			return ArchiveWorkspaceResponse{}, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO archive_import_workspaces(batch_id,draft) VALUES($1,$2)`, id, raw); e != nil {
			return ArchiveWorkspaceResponse{}, e
		}
		version = 1
	case err != nil:
		return ArchiveWorkspaceResponse{}, err
	default:
		// 兼容旧版补解后只写文件清单、未更新草稿的批次。
		changed := mergeArchiveWorkspaceFiles(&draft, files)
		if draft.LayoutVersion < 2 {
			active, e := workspaceActiveJobs(ctx, tx, id)
			if e != nil {
				return ArchiveWorkspaceResponse{}, e
			}
			if len(active) == 0 {
				draft = flattenWorkspace(draft, files)
				changed = true
			}
		}
		if changed {
			if err = writeRepairedWorkspace(ctx, tx, id, draft); err != nil {
				return ArchiveWorkspaceResponse{}, err
			}
			version++
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	return s.workspaceResponseFromFiles(ctx, cursor, batch, files, draft, version)
}

func (s *ArchiveImportService) workspaceResponse(ctx context.Context, id uuid.UUID, draft ArchiveWorkspaceDraft, version int64) (ArchiveWorkspaceResponse, error) {
	cursor, err := s.archiveCursor(ctx, id)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	batch, err := s.GetBatch(ctx, id)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	files, err := s.ListFiles(ctx, id)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	return s.workspaceResponseFromFiles(ctx, cursor, batch, files, draft, version)
}

func (s *ArchiveImportService) workspaceResponseFromFiles(ctx context.Context, cursor ArchiveCursor, batch models.ArchiveImportBatch, files []models.ArchiveImportFileListItem, draft ArchiveWorkspaceDraft, version int64) (ArchiveWorkspaceResponse, error) {
	id := batch.ID
	r := ArchiveWorkspaceResponse{ArchiveCursor: cursor, Batch: batch, Files: files, Draft: draft, Version: version, Effective: map[string]ArchiveWorkspaceValues{}, Jobs: []ArchiveWorkspaceJob{}}
	rows, err := s.db.Query(ctx, `SELECT DISTINCT ON (file_id) id,file_id,snapshot,state,last_error FROM archive_import_workspace_jobs WHERE batch_id=$1 ORDER BY file_id,created_at DESC,id DESC`, id)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	active := map[string]ArchiveWorkspaceValues{}
	for rows.Next() {
		var j ArchiveWorkspaceJob
		var raw []byte
		if err = rows.Scan(&j.ID, &j.FileID, &raw, &j.State, &j.LastError); err != nil {
			return r, err
		}
		if err = json.Unmarshal(raw, &j.Snapshot); err != nil {
			return r, err
		}
		r.Jobs = append(r.Jobs, j)
		if j.State == "queued" || j.State == "running" || j.State == "completed" {
			active[j.FileID.String()] = j.Snapshot
		}
	}
	if err = rows.Err(); err != nil {
		return r, err
	}
	if s.repo != nil {
		r.Catalog, err = s.workspaceCatalog(ctx, draft, nil)
		if err != nil {
			return r, err
		}
	}
	groupIndex := workspaceGroupsByID(draft)
	for _, f := range r.Files {
		if f.EntryType == "directory" {
			continue
		}
		v, e := resolveWorkspaceFileWithGroups(draft, groupIndex, f.ID.String(), f.MediaKind)
		if e != nil {
			return r, e
		}
		if saved, ok := active[f.ID.String()]; ok {
			v = saved
		} else if workspaceSuccess(f) {
			v = ArchiveWorkspaceValues{Title: f.Title, TitleMode: "uniform", Description: f.Description, Tags: f.Tags, VideoType: f.VideoType, VideoCollectionIDs: f.VideoCollectionIDs, ImageCollectionIDs: f.ImageCollectionIDs}
		}
		r.Effective[f.ID.String()] = v
	}
	return r, nil
}

func workspaceActiveJobs(ctx context.Context, tx pgx.Tx, id uuid.UUID) (map[string]bool, error) {
	rows, err := tx.Query(ctx, `SELECT file_id FROM archive_import_workspace_jobs WHERE batch_id=$1 AND state IN ('queued','running')`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	active := map[string]bool{}
	for rows.Next() {
		var fileID uuid.UUID
		if err = rows.Scan(&fileID); err != nil {
			return nil, err
		}
		active[fileID.String()] = true
	}
	return active, rows.Err()
}

// SaveArchiveWorkspace rejects stale writes and validates protected membership on the server.
func (s *ArchiveImportService) SaveArchiveWorkspace(ctx context.Context, id uuid.UUID, in ArchiveWorkspaceSave) (ArchiveWorkspaceResponse, error) {
	return s.saveArchiveWorkspace(ctx, id, in, nil)
}

func (s *ArchiveImportService) saveArchiveWorkspace(ctx context.Context, id uuid.UUID, in ArchiveWorkspaceSave, plan *ArchiveAIPreview) (ArchiveWorkspaceResponse, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	defer tx.Rollback(ctx)
	if err = s.lockWorkspaceBatch(ctx, tx, id); err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	old, version, err := readWorkspace(ctx, tx, id)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	if old.LayoutVersion < 2 {
		return ArchiveWorkspaceResponse{}, fmt.Errorf("旧批次正在处理，请等待任务结束后刷新转换")
	}
	if version != in.Version {
		return ArchiveWorkspaceResponse{}, ErrArchiveWorkspaceConflict
	}
	if err = lockWorkspaceFiles(ctx, tx, id); err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	store := ArchiveImportService{db: tx}
	if (in.MergeIDs != nil || in.GroupAdditions != nil) && in.Cursor == nil {
		return ArchiveWorkspaceResponse{}, ErrArchiveWorkspaceConflict
	}
	if in.Cursor != nil {
		cursor, e := store.archiveCursor(ctx, id)
		if e != nil {
			return ArchiveWorkspaceResponse{}, e
		}
		if *in.Cursor != cursor {
			return ArchiveWorkspaceResponse{}, ErrArchiveWorkspaceConflict
		}
	}
	files, err := store.ListFiles(ctx, id)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	active, err := workspaceActiveJobs(ctx, tx, id)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	if in.GroupAdditions != nil && len(in.GroupAdditions) == 0 {
		return ArchiveWorkspaceResponse{}, fmt.Errorf("请选择要配置的分组")
	}
	switch {
	case plan != nil:
		if err = checkAssistantEnabled(ctx, tx, plan); err != nil {
			return ArchiveWorkspaceResponse{}, err
		}
		in.Draft, err = applyAssistantGroups(ctx, tx, old, files, active, plan)
		if err != nil {
			return ArchiveWorkspaceResponse{}, err
		}
	case len(in.MergeIDs) > 0:
		in.Draft, err = mergeOrganizeItems(old, organizeItems(old, files, active), in.MergeIDs)
		if err != nil {
			return ArchiveWorkspaceResponse{}, err
		}
	case len(in.GroupAdditions) > 0:
		// 只允许在持锁的已保存草稿上追加，忽略客户端可能携带的完整草稿。
		in.Draft = old
		in.Draft.Groups = append([]ArchiveWorkspaceGroup(nil), old.Groups...)
	case in.MergeIDs != nil:
		return ArchiveWorkspaceResponse{}, fmt.Errorf("请选择要合并的分组")
	}
	normalizeWorkspaceNames(&in.Draft)
	if err = validateWorkspace(in.Draft, old, files, active); err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	// 已有配置沿用原校验。后续新增的目标由同一事务逐一校验或创建。
	check := in.Draft
	if plan != nil {
		// 新建合集在提交前对事务外的仓储不可见，已在事务内检查所有新增目标。
		check = old
	}
	if err = s.validateWorkspaceCollections(ctx, check, len(in.GroupAdditions) > 0 || plan != nil); err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	if len(in.GroupAdditions) > 0 {
		if err = applyArchiveCollections(ctx, tx, &in.Draft, files, active, in.GroupAdditions); err != nil {
			return ArchiveWorkspaceResponse{}, err
		}
	}
	raw, err := json.Marshal(in.Draft)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE archive_import_workspaces SET draft=$2,version=version+1,updated_at=NOW() WHERE batch_id=$1`, id, raw); err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	return s.workspaceResponse(ctx, id, in.Draft, version+1)
}

func (s *ArchiveImportService) validateWorkspaceCollections(ctx context.Context, d ArchiveWorkspaceDraft, includeTemplate bool) error {
	if s.repo == nil {
		return nil
	}
	video, image := []uuid.UUID{}, []uuid.UUID{}
	add := func(c ArchiveWorkspaceConfig) {
		if c.VideoCollectionIDs != nil {
			video = append(video, (*c.VideoCollectionIDs)...)
		}
		if c.ImageCollectionIDs != nil {
			image = append(image, (*c.ImageCollectionIDs)...)
		}
	}
	if includeTemplate {
		// 曾移除的默认合集可能已删除，重新带入前也需要检查。
		add(d.Template)
	}
	for _, g := range d.Groups {
		add(g.Config)
	}
	for _, f := range d.Files {
		add(f.Config)
	}
	if len(video) > 0 {
		if _, err := s.repo.ResolveCollectionIDs(ctx, dedupeArchiveUUIDs(video)); err != nil {
			return err
		}
	}
	if len(image) > 0 {
		if _, err := s.repo.ResolveImageCollectionIDs(ctx, dedupeArchiveUUIDs(image)); err != nil {
			return err
		}
	}
	return nil
}

func (s *ArchiveImportService) validateWorkspaceSubmission(ctx context.Context, in ArchiveWorkspaceSubmit, draft ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem, groups map[string]ArchiveWorkspaceGroup) ([]uuid.UUID, error) {
	ids := in.FileIDs
	if direct := in.DirectImport; direct != nil {
		if len(ids) != 0 {
			return nil, fmt.Errorf("普通入库与编辑入库不能同时提交")
		}
		ids = direct.FileIDs
	}
	ids = dedupeArchiveUUIDs(ids)
	if len(ids) == 0 {
		return nil, fmt.Errorf("请先选择待入库文件")
	}
	if direct := in.DirectImport; direct != nil {
		if err := validateWorkspaceConfig(direct.Config); err != nil {
			return nil, err
		}
		// 仅检查本次使用的合集，原分组的其他成员和配置不参与。
		return ids, s.validateWorkspaceCollections(ctx, ArchiveWorkspaceDraft{Template: direct.Config}, true)
	}
	if err := s.validateWorkspaceCollections(ctx, draft, false); err != nil {
		return nil, err
	}
	selectedGroups := map[string]bool{}
	for _, fid := range ids {
		selectedGroups[draft.Files[fid.String()].GroupID] = true
	}
	for _, member := range files {
		node := draft.Files[member.ID.String()]
		if !workspaceMedia(member) || node.Excluded || !selectedGroups[node.GroupID] || node.GroupID == "" {
			continue
		}
		v, err := resolveWorkspaceFileWithGroups(draft, groups, member.ID.String(), member.MediaKind)
		if err != nil {
			return nil, err
		}
		if err = validateWorkspaceImportTarget(draft, member, v); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// SubmitArchiveWorkspace persists immutable work before trying to wake the queue.
func (s *ArchiveImportService) SubmitArchiveWorkspace(ctx context.Context, id uuid.UUID, in ArchiveWorkspaceSubmit) (ArchiveWorkspaceResponse, error) {
	if in.SubmissionID != nil && *in.SubmissionID == uuid.Nil {
		return ArchiveWorkspaceResponse{}, fmt.Errorf("入库提交编号无效")
	}
	if _, ok := s.enqueuer.(archiveWorkspaceEnqueuer); !ok {
		return ArchiveWorkspaceResponse{}, fmt.Errorf("入库队列不可用")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	defer tx.Rollback(ctx)
	if err = s.lockWorkspaceBatch(ctx, tx, id); err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	draft, version, err := readWorkspace(ctx, tx, id)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	if draft.LayoutVersion < 2 {
		return ArchiveWorkspaceResponse{}, fmt.Errorf("请等待旧任务结束后刷新工作区")
	}
	if in.Version != version {
		return ArchiveWorkspaceResponse{}, ErrArchiveWorkspaceConflict
	}
	if err = lockWorkspaceFiles(ctx, tx, id); err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	files, err := (&ArchiveImportService{db: tx}).ListFiles(ctx, id)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	active, err := workspaceActiveJobs(ctx, tx, id)
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	byID := map[uuid.UUID]models.ArchiveImportFileListItem{}
	for _, f := range files {
		byID[f.ID] = f
	}
	groupIndex := workspaceGroupsByID(draft)
	var ids []uuid.UUID
	var folderValues map[uuid.UUID]ArchiveWorkspaceValues
	if in.BatchImport != nil {
		ids, folderValues, err = prepareFolderImport(ctx, tx, id, in, draft, files, active)
	} else {
		ids, err = s.validateWorkspaceSubmission(ctx, in, draft, files, groupIndex)
	}
	if err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	lockedGroups := workspaceLockedGroups(draft, active)
	var pending [][]any
	for _, fileID := range ids {
		f, ok := byID[fileID]
		if !ok {
			return ArchiveWorkspaceResponse{}, fmt.Errorf("文件不属于本批次")
		}
		node, ok := draft.Files[fileID.String()]
		if !ok || !workspaceMedia(f) {
			return ArchiveWorkspaceResponse{}, fmt.Errorf("选择包含不支持入库的文件")
		}
		if node.Excluded || active[fileID.String()] || f.Status == "processing" || f.Status == "skipped" {
			continue
		}
		var v ArchiveWorkspaceValues
		if in.BatchImport != nil {
			v = folderValues[fileID]
			err = validateWorkspaceMediaTarget(f.MediaKind, v)
		} else if direct := in.DirectImport; direct != nil {
			v = resolveDirectImport(node, f.MediaKind, direct.Config)
			err = validateWorkspaceMediaTarget(f.MediaKind, v)
		} else {
			if lockedGroups[node.GroupID] {
				return ArchiveWorkspaceResponse{}, fmt.Errorf("分组正在入库，请等待结束后重试")
			}
			v, err = resolveWorkspaceFileWithGroups(draft, groupIndex, fileID.String(), f.MediaKind)
			if err == nil {
				err = validateWorkspaceImportTarget(draft, f, v)
			}
		}
		if err != nil {
			return ArchiveWorkspaceResponse{}, err
		}
		if workspaceSuccess(f) {
			var rawCompleted []byte
			var lastState string
			e := tx.QueryRow(ctx, `SELECT snapshot,state FROM archive_import_workspace_jobs WHERE file_id=$1 ORDER BY created_at DESC,id DESC LIMIT 1`, fileID).Scan(&rawCompleted, &lastState)
			if e != nil && !errors.Is(e, pgx.ErrNoRows) {
				return ArchiveWorkspaceResponse{}, e
			}
			if e == nil {
				var completed ArchiveWorkspaceValues
				if e = json.Unmarshal(rawCompleted, &completed); e != nil {
					return ArchiveWorkspaceResponse{}, e
				}
				if lastState == "completed" && workspaceRelationsApplied(completed, v) {
					continue
				}
			}
		}
		if v.Title == "" && !workspaceSuccess(f) {
			return ArchiveWorkspaceResponse{}, fmt.Errorf("%s 的入库标题为空，请补填或切换标题模式", node.Name)
		}
		v.SubmissionID = in.SubmissionID
		raw, e := json.Marshal(v)
		if e != nil {
			return ArchiveWorkspaceResponse{}, e
		}
		pending = append(pending, []any{id, fileID, raw})
	}
	if len(pending) > 0 {
		var revision int64
		if err = tx.QueryRow(ctx, `UPDATE archive_import_batches SET progress_revision=progress_revision+1 WHERE id=$1 RETURNING progress_revision`, id).Scan(&revision); err != nil {
			return ArchiveWorkspaceResponse{}, err
		}
		if _, err = tx.CopyFrom(ctx, pgx.Identifier{"archive_import_workspace_jobs"}, []string{"batch_id", "file_id", "snapshot", "progress_revision"}, pgx.CopyFromSlice(len(pending), func(i int) ([]any, error) { return append(pending[i], revision), nil })); err != nil {
			return ArchiveWorkspaceResponse{}, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return ArchiveWorkspaceResponse{}, err
	}
	// The database is authoritative. A failed wakeup is recovered by the worker reconciler.
	if err = s.enqueuer.(archiveWorkspaceEnqueuer).EnqueueArchiveWorkspace(id); err != nil {
		s.logger.Warn("archive workspace wakeup deferred", "batch_id", id, "error", err)
	}
	// 新页面不等待整批文件、有效属性和历史作业重读。旧页面仍取完整工作台。
	if in.SubmissionID != nil {
		return ArchiveWorkspaceResponse{Receipt: &ArchiveSubmissionReceipt{SubmissionID: *in.SubmissionID, Accepted: len(pending)}}, nil
	}
	return s.workspaceResponse(ctx, id, draft, version)
}

// GenerateArchiveWorkspaceGroups adds missing directory-based groups without moving files.
func (s *ArchiveImportService) GenerateArchiveWorkspaceGroups(ctx context.Context, id uuid.UUID, version int64) (ArchiveWorkspaceResponse, error) {
	r, err := s.GetArchiveWorkspace(ctx, id)
	if err != nil {
		return r, err
	}
	if r.Version != version {
		return r, ErrArchiveWorkspaceConflict
	}
	generateWorkspaceDirectoryGroups(&r.Draft, r.Files, false)
	return s.SaveArchiveWorkspace(ctx, id, ArchiveWorkspaceSave{Version: version, Draft: r.Draft})
}

// ProcessArchiveWorkspace drains persisted jobs, using an advisory lock to prevent concurrent execution.
func (s *ArchiveImportService) ProcessArchiveWorkspace(ctx context.Context, id uuid.UUID) error {
	var lastStats time.Time
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		tx, err := s.db.Begin(ctx)
		if err != nil {
			return err
		}
		var job ArchiveWorkspaceJob
		var raw []byte
		err = tx.QueryRow(ctx, `SELECT id,file_id,snapshot FROM archive_import_workspace_jobs WHERE batch_id=$1 AND state IN ('queued','running') ORDER BY created_at,id LIMIT 1`, id).Scan(&job.ID, &job.FileID, &raw)
		if errors.Is(err, pgx.ErrNoRows) {
			_ = tx.Rollback(ctx)
			return nil
		}
		if err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err = json.Unmarshal(raw, &job.Snapshot); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		// A transaction advisory lock serializes attempts without hiding their running status.
		// If the worker is killed, PostgreSQL releases this lock and the reconciler wakes it again.
		var claimed bool
		if err = tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1,48))`, job.ID.String()).Scan(&claimed); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if !claimed {
			_ = tx.Rollback(ctx)
			return nil
		}
		var stateNow string
		if err = s.db.QueryRow(ctx, `SELECT state FROM archive_import_workspace_jobs WHERE id=$1`, job.ID).Scan(&stateNow); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if stateNow == "completed" || stateNow == "failed" {
			_ = tx.Rollback(ctx)
			continue
		}
		_, err = s.db.Exec(ctx, `WITH next AS (UPDATE archive_import_batches SET progress_revision=progress_revision+1 WHERE id=$2 RETURNING progress_revision)
 UPDATE archive_import_workspace_jobs SET state='running',updated_at=clock_timestamp(),progress_revision=(SELECT progress_revision FROM next) WHERE id=$1`, job.ID, id)
		if err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		_, workErr := s.processArchiveFile(ctx, job.FileID, &job.Snapshot)
		if workErr == nil {
			// 关系对齐不再依赖 GroupRelations 或 layout 版本：v1 工作区同样要把
			// 作业快照里的合集关系补到已链接的正式记录上。
			file, e := s.getArchiveFile(ctx, job.FileID)
			switch {
			case e != nil:
				workErr = e
			case s.repo == nil:
				workErr = fmt.Errorf("媒体关系服务不可用")
			default:
				videoID := file.LinkedVideoID
				if videoID != nil {
					video, vErr := s.repo.GetVideoByID(ctx, *videoID)
					if errors.Is(vErr, pgx.ErrNoRows) {
						// linked_video_id 没有外键，视频行可能已被清理：按没有视频处理。
						videoID = nil
					} else if vErr != nil {
						workErr = vErr
					} else if video.Status == "pending_delete" {
						// 待删除视频不接收新关系，避免写入随即被级联清理的关系。
						videoID = nil
					}
				}
				if workErr == nil {
					workErr = s.repo.ApplyArchiveGroupRelations(ctx, videoID, file.LinkedImageID, job.Snapshot.VideoCollectionIDs, job.Snapshot.ImageCollectionIDs, job.Snapshot.SharedVideos, job.Snapshot.SharedImages)
				}
				if workErr == nil && file.Status == "failed" {
					_, workErr = s.db.Exec(ctx, `UPDATE archive_import_files SET status='existing',reason='',updated_at=NOW() WHERE id=$1`, job.FileID)
				}
			}
		}
		if workErr == nil {
			workErr = s.finishWorkspaceVideo(ctx, job.FileID)
		}
		manifest := &ArchiveImportService{db: tx}
		state, message := "completed", ""
		if workErr != nil {
			if ctx.Err() != nil {
				_ = tx.Rollback(context.WithoutCancel(ctx))
				return ctx.Err()
			}
			state = "failed"
			file, e := s.getArchiveFile(ctx, job.FileID)
			if e != nil {
				_ = tx.Rollback(ctx)
				return e
			}
			if file.LinkedVideoID == nil && file.LinkedImageID == nil {
				if e := manifest.markArchiveFileFailed(ctx, job.FileID, workErr.Error()); e != nil {
					_ = tx.Rollback(ctx)
					return e
				}
			}
			message = sanitizeArchiveText(workErr.Error())
		}
		// 逐文件进度由作业记录提供。快速连续处理时最多每两秒汇总一次，
		// 首条和末条立即刷新，确保重启恢复以及最后一次提交后的统计准确。
		var finished bool
		err = tx.QueryRow(ctx, `
WITH next AS (UPDATE archive_import_batches SET progress_revision=progress_revision+1 WHERE id=$4 RETURNING progress_revision)
UPDATE archive_import_workspace_jobs
SET state=$2,last_error=$3,updated_at=clock_timestamp(),progress_revision=(SELECT progress_revision FROM next)
WHERE id=$1 RETURNING NOT EXISTS (
 SELECT 1 FROM archive_import_workspace_jobs
 WHERE batch_id=$4 AND state IN ('queued','running') AND id<>$1
)`, job.ID, state, message, id).Scan(&finished)
		if err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if finished || time.Since(lastStats) >= 2*time.Second {
			if err = manifest.refreshArchiveBatchStats(ctx, id); err != nil {
				_ = tx.Rollback(ctx)
				return err
			}
			lastStats = time.Now()
		}
		if err = tx.Commit(ctx); err != nil {
			return err
		}
	}
}

// RunWorkspaceReconciler restores pending work after a lost queue message or a hard worker restart.
func (s *ArchiveImportService) RunWorkspaceReconciler(ctx context.Context) {
	reconcile := func() {
		if err := s.reconcileArchiveAttempts(ctx); err != nil && ctx.Err() == nil {
			s.logger.Error("恢复压缩包解压任务失败", "error", err)
		}
		enq, ok := s.enqueuer.(archiveWorkspaceEnqueuer)
		if !ok {
			return
		}
		rows, err := s.db.Query(ctx, `SELECT DISTINCT batch_id FROM archive_import_workspace_jobs WHERE state IN ('queued','running')`)
		if err != nil {
			s.logger.Error("archive workspace reconcile", "error", err)
			return
		}
		ids := []uuid.UUID{}
		for rows.Next() {
			var id uuid.UUID
			if err = rows.Scan(&id); err != nil {
				break
			}
			ids = append(ids, id)
		}
		if err == nil {
			err = rows.Err()
		}
		rows.Close()
		if err != nil {
			s.logger.Error("archive workspace reconcile", "error", err)
			return
		}
		for _, id := range ids {
			if err = enq.EnqueueArchiveWorkspace(id); err != nil {
				s.logger.Warn("archive workspace enqueue", "error", err)
			}
		}
	}
	reconcile()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			reconcile()
		}
	}
}

// finishWorkspaceVideo repairs the record-before-enqueue gap on every persisted attempt.
func (s *ArchiveImportService) finishWorkspaceVideo(ctx context.Context, fileID uuid.UUID) error {
	file, err := s.getArchiveFile(ctx, fileID)
	if err != nil {
		return err
	}
	if file.LinkedVideoID == nil {
		return nil
	}
	if s.repo == nil || s.enqueuer == nil {
		return fmt.Errorf("视频后续处理服务不可用")
	}
	video, err := s.repo.GetVideoByID(ctx, *file.LinkedVideoID)
	if err != nil {
		return err
	}
	switch video.Status {
	case "uploaded":
		return s.enqueuer.EnqueueTranscode(video.ID.String(), video.OriginalPath, s.storageRoot+"/videos", "mp4", false)
	case "scraping", "av_scrape_pending":
		switch video.Type {
		case "movie":
			return s.enqueuer.EnqueueScrapeMovie(video.ID.String(), video.OriginalPath, file.RelativePath)
		case "av":
			return s.enqueuer.EnqueueScrapeAV(video.ID.String(), video.OriginalPath, file.RelativePath)
		}
	}
	return nil
}

// AcquireLegacyWorkspaceGuard serializes legacy mutations with workspace initialization.
func (s *ArchiveImportService) AcquireLegacyWorkspaceGuard(ctx context.Context, kind string, id uuid.UUID) (func(), error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	fail := func(e error) (func(), error) { _ = tx.Rollback(ctx); return nil, e }
	batchID := id
	switch kind {
	case "file":
		err = tx.QueryRow(ctx, `SELECT batch_id FROM archive_import_files WHERE id=$1`, id).Scan(&batchID)
	case "group":
		err = tx.QueryRow(ctx, `SELECT batch_id FROM archive_import_groups WHERE id=$1`, id).Scan(&batchID)
	}
	if err != nil {
		return fail(err)
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,47))`, batchID.String()); err != nil {
		return fail(err)
	}
	var found uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT id FROM archive_import_batches WHERE id=$1`, batchID).Scan(&found); err != nil {
		return fail(err)
	}
	var exists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM archive_import_workspaces WHERE batch_id=$1) OR (SELECT workspace_generation FROM archive_import_batches WHERE id=$1)`, batchID).Scan(&exists); err != nil {
		return fail(err)
	}
	if exists {
		return fail(fmt.Errorf("该批次已使用全屏工作台，请在工作台内编辑或提交"))
	}
	return func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }, nil
}

func lockWorkspaceFiles(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	rows, err := tx.Query(ctx, `SELECT id FROM archive_import_files WHERE batch_id=$1 ORDER BY id FOR UPDATE`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err = rows.Scan(&id); err != nil {
			return err
		}
	}
	return rows.Err()
}
