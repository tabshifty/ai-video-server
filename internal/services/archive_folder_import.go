package services

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

// ArchiveFolderBatch 的目录范围在服务端从虚拟草稿重新展开，不接受客户端的成员清单。
type ArchiveFolderBatch struct {
	Cursor  ArchiveCursor          `json:"cursor"`
	Config  ArchiveWorkspaceConfig `json:"config"`
	Folders []ArchiveFolderChoice  `json:"folders"`
}

type ArchiveFolderChoice struct {
	DirectoryID string     `json:"directory_id"`
	Title       *string    `json:"title,omitempty"`
	Reuse       bool       `json:"reuse,omitempty"`
	VideoID     *uuid.UUID `json:"video_id,omitempty"`
	ImageID     *uuid.UUID `json:"image_id,omitempty"`
}

type ArchiveFolderPreview struct {
	Cursor  ArchiveCursor      `json:"cursor"`
	Folders []ArchiveFolderRow `json:"folders"`
}

type ArchiveFolderRow struct {
	DirectoryID string                   `json:"directory_id"`
	Name        string                   `json:"name"`
	Title       string                   `json:"title"`
	Videos      int                      `json:"videos"`
	Images      int                      `json:"images"`
	Imported    int                      `json:"imported"`
	Skipped     int                      `json:"skipped"`
	Video       *ArchiveCollectionOption `json:"video,omitempty"`
	Image       *ArchiveCollectionOption `json:"image,omitempty"`
	members     []uuid.UUID
	scope       []uuid.UUID
}

var archiveSeriesPrefix = regexp.MustCompile(`^(?:(?:【[^】]+】|\[[^\]]+\])\s*)?第\s*[0-9]+\s*弹|^(?:【[^】]+】|\[[^\]]+\])\s*第\s*[0-9]+(?:\s+|$)`)

func cleanArchiveFolderTitle(name string) string {
	name = cleanAssistantName(name)
	return strings.Trim(archiveSeriesPrefix.ReplaceAllString(name, ""), " -_·:：|")
}

// 从根向下传递最外层选择，避免父子重复提交和深层目录反复回溯。
func archiveFolderRows(d ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem, active map[string]bool, choices []ArchiveFolderChoice) ([]ArchiveFolderRow, error) {
	if len(choices) == 0 {
		return nil, fmt.Errorf("请先勾选文件夹")
	}
	selected := make(map[string]bool, len(choices))
	for _, c := range choices {
		if c.DirectoryID == "" || selected[c.DirectoryID] {
			return nil, fmt.Errorf("文件夹标识为空或重复")
		}
		selected[c.DirectoryID] = true
	}
	children := map[string][]string{}
	names := map[string]string{}
	for _, dir := range d.Directories {
		children[dir.ParentID] = append(children[dir.ParentID], dir.ID)
		names[dir.ID] = dir.Name
	}
	owner := map[string]string{}
	queue := []string{""}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		for _, id := range children[parent] {
			owner[id] = owner[parent]
			if selected[id] && owner[id] == "" {
				owner[id] = id
			}
			queue = append(queue, id)
		}
	}
	rows := make([]ArchiveFolderRow, 0, len(choices))
	byRoot := map[string]*ArchiveFolderRow{}
	for _, choice := range choices {
		id := choice.DirectoryID
		if owner[id] == "" {
			return nil, fmt.Errorf("文件夹不属于当前工作台，请重新选择")
		}
		if owner[id] != id {
			continue
		}
		title := cleanArchiveFolderTitle(names[id])
		if choice.Title != nil {
			title = strings.Join(strings.Fields(*choice.Title), " ")
		}
		rows = append(rows, ArchiveFolderRow{DirectoryID: id, Name: names[id], Title: title})
		byRoot[id] = &rows[len(rows)-1]
	}
	for _, f := range files {
		node := d.Files[f.ID.String()]
		row := byRoot[owner[node.DirectoryID]]
		if row == nil || !workspaceMedia(f) {
			continue
		}
		row.scope = append(row.scope, f.ID)
		if node.Excluded || active[f.ID.String()] || f.Status == "processing" || f.Status == "skipped" {
			row.Skipped++
			continue
		}
		if workspaceSuccess(f) {
			row.Imported++
		}
		if f.MediaKind == "video" {
			row.Videos++
		} else {
			row.Images++
		}
		row.members = append(row.members, f.ID)
	}
	return rows, nil
}

func folderCollectionKey(video bool, title string) string {
	if video {
		return "video:" + strings.ToLower(title)
	}
	return "image:" + strings.ToLower(title)
}

func (s *ArchiveImportService) matchFolderCollections(ctx context.Context, rows []ArchiveFolderRow) error {
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		names = append(names, strings.ToLower(row.Title))
	}
	options, err := s.workspaceCatalog(ctx, ArchiveWorkspaceDraft{}, names)
	if err != nil {
		return err
	}
	matches := map[string]*ArchiveCollectionOption{}
	for i := range options {
		option := &options[i]
		matches[folderCollectionKey(option.Kind == "video", strings.Join(strings.Fields(option.Name), " "))] = option
	}
	for i := range rows {
		row := &rows[i]
		if row.Videos > 2 {
			row.Video = matches[folderCollectionKey(true, row.Title)]
		}
		if row.Images > 0 {
			row.Image = matches[folderCollectionKey(false, row.Title)]
		}
	}
	return nil
}

// PreviewArchiveFolders 只读预览，确认前不创建合集，不写分组或文件属性。
func (s *ArchiveImportService) PreviewArchiveFolders(ctx context.Context, id uuid.UUID, in ArchiveWorkspaceSubmit) (ArchiveFolderPreview, error) {
	var out ArchiveFolderPreview
	if in.BatchImport == nil || in.DirectImport != nil || len(in.FileIDs) > 0 {
		return out, fmt.Errorf("请单独选择批量编辑入库的文件夹")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY"); err != nil {
		return out, err
	}
	store := &ArchiveImportService{db: tx}
	d, version, err := readWorkspace(ctx, tx, id)
	if err != nil {
		return out, err
	}
	out.Cursor, err = store.archiveCursor(ctx, id)
	if err != nil {
		return out, err
	}
	if d.LayoutVersion < 2 || version != in.Version || in.BatchImport.Cursor.Attempt != out.Cursor.Attempt {
		return out, ErrArchiveWorkspaceConflict
	}
	files, err := store.ListFiles(ctx, id)
	if err != nil {
		return out, err
	}
	active, err := workspaceActiveJobs(ctx, tx, id)
	if err != nil {
		return out, err
	}
	out.Folders, err = archiveFolderRows(d, files, active, in.BatchImport.Folders)
	if err != nil {
		return out, err
	}
	return out, store.matchFolderCollections(ctx, out.Folders)
}

// 同名只在明确同意后按类型复用。已有合集必须与预览中确认的编号一致。
func resolveFolderTarget(ctx context.Context, tx pgx.Tx, resolved map[string]uuid.UUID, row ArchiveFolderRow, c ArchiveFolderChoice, video bool) (uuid.UUID, error) {
	option, expected := row.Image, c.ImageID
	if video {
		option, expected = row.Video, c.VideoID
	}
	key := folderCollectionKey(video, row.Title)
	if option != nil {
		if !option.Active || !c.Reuse || expected == nil || *expected != option.ID {
			return uuid.Nil, fmt.Errorf("「%s」存在同名合集，请重新核对或修改标题", row.Title)
		}
	} else if expected != nil {
		return uuid.Nil, fmt.Errorf("「%s」的同名合集已变化，请重新预览", row.Title)
	}
	if id, ok := resolved[key]; ok {
		return id, nil
	}
	pick := ArchiveCollectionPick{Name: row.Title}
	if option != nil {
		pick = ArchiveCollectionPick{ID: option.ID}
	}
	id, err := resolveArchivePick(ctx, tx, &pick, video)
	if err != nil {
		return uuid.Nil, err
	}
	resolved[key] = id
	return id, nil
}

// 大批次会持续产生进度。只在所选范围发生变化时要求重新预览，含刚被其他窗口提交的文件。
func checkFolderCursor(ctx context.Context, tx pgx.Tx, id uuid.UUID, before ArchiveCursor, rows []ArchiveFolderRow) error {
	now, err := (&ArchiveImportService{db: tx}).archiveCursor(ctx, id)
	if err != nil {
		return err
	}
	if before.Attempt != now.Attempt || before.Revision < 0 || before.Revision > now.Revision {
		return ErrArchiveWorkspaceConflict
	}
	if before.Revision == now.Revision {
		return nil
	}
	var scope []uuid.UUID
	for _, row := range rows {
		scope = append(scope, row.scope...)
	}
	var changed bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM archive_import_workspace_jobs
		WHERE batch_id=$1 AND progress_revision>$2 AND file_id=ANY($3::uuid[]))`, id, before.Revision, scope).Scan(&changed)
	if err != nil {
		return err
	}
	if changed {
		return fmt.Errorf("所选文件夹的任务进度已变化，请重新核对")
	}
	return nil
}

func prepareFolderImport(ctx context.Context, tx pgx.Tx, id uuid.UUID, in ArchiveWorkspaceSubmit, d ArchiveWorkspaceDraft, files []models.ArchiveImportFileListItem, active map[string]bool) ([]uuid.UUID, map[uuid.UUID]ArchiveWorkspaceValues, error) {
	batch := in.BatchImport
	if in.SubmissionID == nil || len(in.FileIDs) > 0 || in.DirectImport != nil {
		return nil, nil, fmt.Errorf("批量编辑入库需要独立提交编号和文件夹清单")
	}
	if err := validateWorkspaceConfig(batch.Config); err != nil {
		return nil, nil, err
	}
	store := &ArchiveImportService{db: tx}
	rows, err := archiveFolderRows(d, files, active, batch.Folders)
	if err != nil {
		return nil, nil, err
	}
	if len(rows) != len(batch.Folders) {
		return nil, nil, fmt.Errorf("请只提交最外层的文件夹")
	}
	if err = checkFolderCursor(ctx, tx, id, batch.Cursor, rows); err != nil {
		return nil, nil, err
	}
	if err = store.matchFolderCollections(ctx, rows); err != nil {
		return nil, nil, err
	}
	shared := defaultWorkspaceValues()
	applyWorkspaceConfig(&shared, batch.Config)
	for _, video := range []bool{true, false} {
		ids := shared.ImageCollectionIDs
		if video {
			ids = shared.VideoCollectionIDs
		}
		for _, target := range ids {
			if _, err := resolveArchivePick(ctx, tx, &ArchiveCollectionPick{ID: target}, video); err != nil {
				return nil, nil, err
			}
		}
	}
	duplicates := map[string]int{}
	for _, row := range rows {
		if row.Videos > 2 {
			duplicates[folderCollectionKey(true, row.Title)]++
		}
		if row.Images > 0 {
			duplicates[folderCollectionKey(false, row.Title)]++
		}
	}
	kind := map[uuid.UUID]string{}
	for _, f := range files {
		kind[f.ID] = f.MediaKind
	}
	resolved := map[string]uuid.UUID{}
	var ids []uuid.UUID
	values := map[uuid.UUID]ArchiveWorkspaceValues{}
	for i, row := range rows {
		choice := batch.Folders[i]
		if choice.Title == nil || row.Title == "" || utf8.RuneCountInString(row.Title) > 120 || strings.ContainsRune(row.Title, 0) {
			return nil, nil, fmt.Errorf("「%s」的标题须为 1 至 120 字", row.Name)
		}
		if len(row.members) == row.Imported {
			return nil, nil, fmt.Errorf("「%s」没有待入库文件，请重新核对", row.Name)
		}
		if row.Videos > 0 && row.Videos <= 2 && len(shared.VideoCollectionIDs) == 0 {
			return nil, nil, fmt.Errorf("「%s」不足 3 个视频，请选择公共视频合集", row.Title)
		}
		videos, images := slices.Clone(shared.VideoCollectionIDs), slices.Clone(shared.ImageCollectionIDs)
		for _, video := range []bool{true, false} {
			if (video && row.Videos <= 2) || (!video && row.Images == 0) {
				continue
			}
			if !choice.Reuse && duplicates[folderCollectionKey(video, row.Title)] > 1 {
				return nil, nil, fmt.Errorf("「%s」有同名文件夹，请确认复用或修改标题", row.Title)
			}
			target, err := resolveFolderTarget(ctx, tx, resolved, row, choice, video)
			if err != nil {
				return nil, nil, err
			}
			dest := &images
			if video {
				dest = &videos
			}
			if slices.Contains(*dest, target) {
				return nil, nil, fmt.Errorf("「%s」与公共合集同名，请修改标题", row.Title)
			}
			*dest = append(*dest, target)
		}
		for _, fid := range row.members {
			v := resolveDirectImport(d.Files[fid.String()], kind[fid], batch.Config)
			v.FolderID = row.DirectoryID
			if kind[fid] == "video" {
				v.TitleMode, v.Title = "uniform", row.Title
			}
			v.VideoCollectionIDs, v.ImageCollectionIDs = videos, images
			v.SharedVideos, v.SharedImages = shared.VideoCollectionIDs, shared.ImageCollectionIDs
			values[fid] = v
		}
		ids = append(ids, row.members...)
	}
	return ids, values, nil
}
