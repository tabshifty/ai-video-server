package services

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

// ArchiveAIRequest binds a preview to the saved workspace, extraction attempt and selected model.
type ArchiveAIRequest struct {
	Version          int64         `json:"version"`
	Cursor           ArchiveCursor `json:"cursor"`
	SettingsRevision int64         `json:"settings_revision"`
}

// ArchiveAIPreview is read-only. The client can apply only the exact plan identified by ID.
type ArchiveAIPreview struct {
	ArchiveAIRequest
	ID             uuid.UUID        `json:"id"`
	Model          string           `json:"model"`
	Protocol       string           `json:"protocol"`
	Groups         []ArchiveAIGroup `json:"groups"`
	Skipped        int              `json:"skipped"`
	Original       int              `json:"original"`
	RetainedVideos []string         `json:"retained_videos"`
	RetainedImages []string         `json:"retained_images"`
	ElapsedMS      int64            `json:"elapsed_ms"`
	Usage          *ArchiveAIUsage  `json:"usage,omitempty"`
	Cached         bool             `json:"cached"`
	units          []assistantUnit
	proposed       []ArchiveAIGroup
	titles         []*ArchiveAITitleSelection
	expires        time.Time
}

func (a *ArchiveAssistant) snapshot(ctx context.Context, id uuid.UUID, in ArchiveAIRequest) (ArchiveWorkspaceDraft, []assistantUnit, int, error) {
	var d ArchiveWorkspaceDraft
	var files []models.ArchiveImportFileListItem
	var active map[string]bool
	err := pgx.BeginFunc(ctx, a.svc.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY"); err != nil {
			return err
		}
		store := ArchiveImportService{db: tx}
		state, err := store.ArchiveProgress(ctx, id, -1)
		if err != nil {
			return err
		}
		if state.Version != in.Version || state.ArchiveCursor != in.Cursor || state.Status == "extracting" {
			return ErrArchiveWorkspaceConflict
		}
		d, _, err = readWorkspace(ctx, tx, id)
		if err != nil {
			return err
		}
		if d.LayoutVersion < 2 {
			return ErrArchiveWorkspaceConflict
		}
		files, err = store.ListFiles(ctx, id)
		if err != nil {
			return err
		}
		active, err = workspaceActiveJobs(ctx, tx, id)
		return err
	})
	if err != nil {
		return d, nil, 0, err
	}
	units, skipped := assistantUnits(d, files, active)
	if len(units) == 0 {
		return d, nil, 0, errors.New("没有可整理的默认待入库分组，已保留手动调整和处理中的文件")
	}
	return d, units, skipped, nil
}

// Preview sends only the anonymous summary. No transaction or batch lock spans the network request.
func (a *ArchiveAssistant) Preview(ctx context.Context, id uuid.UUID, in ArchiveAIRequest) (*ArchiveAIPreview, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	a.mu.Lock()
	if a.running[id] != nil || len(a.running) >= 3 {
		a.mu.Unlock()
		return nil, errors.New("已有整理请求进行中，请稍后再试")
	}
	a.running[id] = cancel
	prev := a.previews[id]
	a.mu.Unlock()
	defer func() { a.mu.Lock(); delete(a.running, id); a.mu.Unlock() }()
	cfg, err := assistantSettings(ctx, a.svc.db, false)
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled {
		return nil, errors.New("压缩包智能整理未启用")
	}
	if cfg.Revision != in.SettingsRevision {
		return nil, errAssistantConfig
	}
	d, units, skipped, err := a.snapshot(ctx, id, in)
	if err != nil {
		return nil, err
	}
	if len(units) > 360 {
		return nil, errors.New("本次目录分组过多，未向渠道发送请求，请先手动整理")
	}
	out := &ArchiveAIPreview{ArchiveAIRequest: in, ID: uuid.New(), Model: cfg.Model, Protocol: cfg.Protocol, Skipped: skipped, units: units}
	var names []string
	seen := map[string]bool{}
	for _, u := range units {
		names = append(names, strings.ToLower(u.owner))
		if u.topicName != "" {
			names = append(names, strings.ToLower(u.topicName))
		}
		seen[u.groupID] = true
	}
	out.Original = len(seen)
	catalog, err := a.svc.workspaceCatalog(ctx, d, names)
	if err != nil {
		return nil, err
	}
	var defaults ArchiveWorkspaceValues
	applyWorkspaceConfig(&defaults, d.Template)
	outbound := slices.Clone(units)
	for _, opt := range catalog {
		if opt.Kind == "video" && slices.Contains(defaults.VideoCollectionIDs, opt.ID) {
			out.RetainedVideos = append(out.RetainedVideos, opt.Name)
		}
		if opt.Kind == "image" && slices.Contains(defaults.ImageCollectionIDs, opt.ID) {
			out.RetainedImages = append(out.RetainedImages, opt.Name)
		}
		for i := range outbound {
			u := &outbound[i]
			if opt.Active && u.Kind == opt.Kind && strings.EqualFold(opt.Name, u.owner) {
				u.Known = true
			}
		}
	}
	// 同名合集可能在另一个页面新增、停用或改名。仅复用模型分区，重新匹配本地目标。
	if prev != nil && prev.ArchiveAIRequest == in && slices.Equal(prev.units, units) && time.Now().Before(prev.expires) {
		out.Cached, out.expires, out.proposed = true, prev.expires, prev.proposed
		out.ElapsedMS, out.Usage = prev.ElapsedMS, prev.Usage
	} else {
		if err = a.infer(ctx, cfg, outbound, out); err != nil {
			return nil, err
		}
		catalog, err = a.svc.workspaceCatalog(ctx, d, names)
		if err != nil {
			return nil, err
		}
	}
	out.Groups = slices.Clone(out.proposed)
	if err = bindAssistantTargets(out.Groups, d, catalog); err != nil {
		return nil, err
	}
	if out.Cached && reflect.DeepEqual(out.Groups, prev.Groups) {
		out.ID = prev.ID
	}
	current, err := a.svc.ArchiveProgress(ctx, id, -1)
	if err != nil {
		return nil, err
	}
	if current.Version != in.Version || current.ArchiveCursor != in.Cursor || current.Status == "extracting" {
		return nil, ErrArchiveWorkspaceConflict
	}
	settings, err := a.Settings(ctx)
	if err != nil {
		return nil, err
	}
	if settings.Revision != in.SettingsRevision || !settings.Enabled {
		return nil, errAssistantConfig
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		return nil, errAssistantConfig
	}
	for k, p := range a.previews {
		if time.Now().After(p.expires) || len(a.previews) >= 24 {
			delete(a.previews, k)
		}
	}
	if !out.Cached {
		out.expires = time.Now().Add(15 * time.Minute)
	}
	a.previews[id] = out
	return out, nil
}

func (a *ArchiveAssistant) infer(ctx context.Context, cfg assistantConfig, units []assistantUnit, out *ArchiveAIPreview) error {
	summary, err := json.Marshal(units)
	if err != nil {
		return err
	}
	if len(summary) > 96<<10 {
		return errors.New("目录摘要过大，未向渠道发送请求，请先手动整理")
	}
	key, err := a.credentials(cfg, cfg.BaseURL, "")
	if err != nil {
		return err
	}
	start := time.Now()
	content, usage, err := a.complete(ctx, cfg.ArchiveAISettings, key, summary)
	out.ElapsedMS = time.Since(start).Milliseconds()
	if ctx.Err() != nil {
		return errors.New("整理超时或已取消，未修改草稿，不会自动重试")
	}
	if err != nil {
		return err
	}
	out.Usage = usage
	out.proposed, err = assistantGroups(units, content)
	return err
}

// Apply accepts a one-batch preview ID and rechecks the settings and workspace under transaction locks.
func (a *ArchiveAssistant) Apply(ctx context.Context, id, previewID uuid.UUID, titles []*ArchiveAITitleSelection) (ArchiveWorkspaceResponse, error) {
	a.mu.Lock()
	p := a.previews[id]
	a.mu.Unlock()
	if p == nil || p.ID != previewID || time.Now().After(p.expires) {
		return ArchiveWorkspaceResponse{}, errors.New("建议已过期，请重新预览")
	}
	in := ArchiveWorkspaceSave{Version: p.Version, Cursor: &p.Cursor}
	// 请求独立的选择不能写回共享预览或影响后续重试。
	confirmed := *p
	confirmed.titles = titles
	result, err := a.svc.saveArchiveWorkspace(ctx, id, in, &confirmed)
	if err == nil {
		a.mu.Lock()
		if a.previews[id] == p {
			delete(a.previews, id)
		}
		a.mu.Unlock()
	}
	return result, err
}

func checkAssistantEnabled(ctx context.Context, tx pgx.Tx, p *ArchiveAIPreview) error {
	cfg, err := assistantSettings(ctx, tx, true)
	if err != nil {
		return err
	}
	if !cfg.Enabled || cfg.Revision != p.SettingsRevision || time.Now().After(p.expires) {
		return errAssistantConfig
	}
	return nil
}
