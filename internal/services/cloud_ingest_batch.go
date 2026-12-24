package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

// maxInlineAutoImports bounds the ffprobe work an explicit request may do for
// already-downloaded members; the repair scan finishes the rest.
const maxInlineAutoImports = 5

// CloudIngestBatchTitleMaxRunes caps one batch or per-link title. Titles are
// rendered in admin tables and video lists, so a runaway filename must not
// become a runaway heading.
const CloudIngestBatchTitleMaxRunes = 200

// ValidCloudTarget 接受默认目录（空对象）或账号、目录编号、展示路径齐全的目录快照。
func ValidCloudTarget(target models.CloudTarget) bool {
	return target == (models.CloudTarget{}) ||
		(cloud.ValidFolderID(target.ID) && cloud.ValidFolderID(target.Account) && target.Account != "0" &&
			strings.TrimSpace(target.Path) != "" && len(target.Path) <= 4096 && !strings.ContainsRune(target.Path, 0))
}

// normalizeCloudIngestBatchInput validates one explicit 批量入库 request and
// produces the batch preset row plus the confirmed links in display order.
func normalizeCloudIngestBatchInput(input models.CloudIngestBatchInput) (models.CloudIngestBatch, []models.CloudIngestBatchLink, error) {
	if mode := input.MagnetMode; mode != "" {
		if (mode != "only" && mode != "smart" && mode != "all") || !input.CloudOnly || input.PreIngest || input.PostID != nil || input.TitleMode != "filename" || (input.VideoType != "av" && input.VideoType != "movie") {
			return models.CloudIngestBatch{}, nil, fmt.Errorf("%w: 磁力链仅支持 115 云端批量选片", models.ErrCloudIngestBatchInvalidInput)
		}
	}
	batch := models.CloudIngestBatch{
		MagnetMode:        input.MagnetMode,
		SkipMovieScrape:   input.MagnetMode != "" && input.VideoType == "movie" && input.SkipMovieScrape,
		PreIngest:         input.PreIngest,
		CloudOnly:         input.CloudOnly,
		AVScrape:          input.AVScrape && input.CloudOnly && input.VideoType == "av",
		TitleMode:         strings.ToLower(strings.TrimSpace(input.TitleMode)),
		UniformTitle:      strings.TrimSpace(input.UniformTitle),
		VideoType:         strings.ToLower(strings.TrimSpace(input.VideoType)),
		Description:       strings.TrimSpace(input.Description),
		Tags:              normalizeIngestTextList(input.Tags),
		ActorNames:        normalizeIngestTextList(input.ActorNames),
		CollectionIDs:     nonNilUUIDs(input.CollectionIDs),
		ActorIDs:          nonNilUUIDs(input.ActorIDs),
		ImageCollectionID: input.ImageCollectionID,
	}
	if batch.TitleMode == "" {
		batch.TitleMode = models.CloudIngestTitleUniform
	}
	switch batch.TitleMode {
	case models.CloudIngestTitleUniform:
		if batch.UniformTitle == "" {
			return models.CloudIngestBatch{}, nil, fmt.Errorf("%w: 统一标题不能为空", models.ErrCloudIngestBatchInvalidInput)
		}
	case models.CloudIngestTitleFilename:
		// Per-link titles travel with each link; the batch title is unused.
		batch.UniformTitle = ""
	default:
		return models.CloudIngestBatch{}, nil, fmt.Errorf("%w: title_mode 只能是 uniform 或 filename", models.ErrCloudIngestBatchInvalidInput)
	}
	if utf8.RuneCountInString(batch.UniformTitle) > CloudIngestBatchTitleMaxRunes {
		return models.CloudIngestBatch{}, nil, fmt.Errorf("%w: 统一标题最多 %d 字", models.ErrCloudIngestBatchInvalidInput, CloudIngestBatchTitleMaxRunes)
	}

	if batch.VideoType == "" {
		batch.VideoType = "short"
	}
	switch batch.VideoType {
	case "short", "movie", "av":
	default:
		return models.CloudIngestBatch{}, nil, fmt.Errorf("%w: 视频 type 只能是 short/movie/av", models.ErrCloudIngestBatchInvalidInput)
	}
	if target := input.Target; target != (models.CloudTarget{}) {
		if !batch.CloudOnly || !ValidCloudTarget(target) {
			return models.CloudIngestBatch{}, nil, fmt.Errorf("%w: 请重新选择 115 保存目录", models.ErrCloudIngestBatchInvalidInput)
		}
	}
	if batch.PreIngest && !batch.CloudOnly {
		return models.CloudIngestBatch{}, nil, fmt.Errorf("%w: 预入库需选择 115 云端入库", models.ErrCloudIngestBatchInvalidInput)
	}
	if batch.CloudOnly && batch.VideoType == "short" {
		return models.CloudIngestBatch{}, nil, fmt.Errorf("%w: 云端仅支持电影和 AV", models.ErrCloudIngestBatchInvalidInput)
	}
	// 视频合集仍只属于短视频。
	if batch.VideoType != "short" && len(batch.CollectionIDs) > 0 {
		return models.CloudIngestBatch{}, nil, fmt.Errorf("%w: 仅短视频支持合集", models.ErrCloudIngestBatchInvalidInput)
	}
	if batch.Tags == nil {
		batch.Tags = []string{}
	}
	if batch.ActorNames == nil {
		batch.ActorNames = []string{}
	}
	if batch.VideoType == "av" {
		batch.SiteCategory = normalizeAVSiteCategory(input.SiteCategory)
		if batch.SiteCategory == "" {
			batch.SiteCategory = avSiteCategoryJapanese
		}
	} else {
		batch.SiteCategory = ""
	}

	if len(input.Links) == 0 {
		return models.CloudIngestBatch{}, nil, fmt.Errorf("%w: links 不能为空", models.ErrCloudIngestBatchInvalidInput)
	}
	if len(input.Links) > models.CloudDownloadBatchLimit {
		return models.CloudIngestBatch{}, nil, fmt.Errorf("%w: 单次最多 %d 条链接", models.ErrCloudIngestBatchInvalidInput, models.CloudDownloadBatchLimit)
	}

	links := make([]models.CloudIngestBatchLink, 0, len(input.Links))
	for index, link := range input.Links {
		title := strings.TrimSpace(link.Title)
		if utf8.RuneCountInString(title) > CloudIngestBatchTitleMaxRunes {
			return models.CloudIngestBatch{}, nil, fmt.Errorf("%w: 第 %d 条标题最多 %d 字", models.ErrCloudIngestBatchInvalidInput, index+1, CloudIngestBatchTitleMaxRunes)
		}
		if link.Forced {
			batch.ForcedCount++
		}
		links = append(links, models.CloudIngestBatchLink{
			Link:   strings.TrimSpace(link.Link),
			Title:  title,
			Forced: link.Forced,
		})
	}
	return batch, links, nil
}

// normalizeIngestTextList trims and drops empties. The result is never nil:
// the batch table declares these columns NOT NULL, and pgx encodes a nil slice
// as SQL NULL (an empty slice as '{}').
func normalizeIngestTextList(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func nonNilUUIDs(values []uuid.UUID) []uuid.UUID {
	if values == nil {
		return []uuid.UUID{}
	}
	return values
}

// SubmitIngestBatch is the explicit 批量入库 action: it creates one batch
// preset, submits every confirmed link as an independent task (same conflict
// handling as SubmitBatch), binds each task to the batch, and lets completed
// members import right away. It never waits for 115.
func (s *CloudDownloadService) SubmitIngestBatch(ctx context.Context, input models.CloudIngestBatchInput, createdBy *uuid.UUID) (models.CloudIngestBatch, models.CloudDownloadBatchResult, error) {
	batch, links, err := normalizeCloudIngestBatchInput(input)
	if err != nil {
		return models.CloudIngestBatch{}, models.CloudDownloadBatchResult{}, err
	}
	if s.batchRepo == nil {
		return models.CloudIngestBatch{}, models.CloudDownloadBatchResult{}, errors.New("入库批未配置")
	}
	rawLinks := make([]string, len(links))
	titles := make([]string, len(links))
	forced := make([]bool, len(links))
	for index, link := range links {
		rawLinks[index] = link.Link
		titles[index] = link.Title
		forced[index] = link.Forced
	}

	// 全部链接都无效时不落批行：批不可删除，空批只会变成永远清不掉的孤儿。
	probe := models.CloudDownloadBatchResult{Items: make([]models.CloudDownloadBatchItem, len(rawLinks))}
	candidates := parseCloudBatchCandidates(rawLinks, &probe)
	if len(candidates) == 0 {
		probe.Summary = summarizeCloudDownloadBatch(probe.Items)
		return models.CloudIngestBatch{}, probe, nil
	}

	if input.PostID != nil {
		originals, err := s.repo.ForumED2KLinks(ctx, *input.PostID)
		if err != nil {
			return models.CloudIngestBatch{}, probe, err
		}
		allowed := make(map[string]bool, len(originals))
		for _, raw := range originals {
			allowed[strings.TrimSpace(raw)] = true
		}
		for i, raw := range rawLinks {
			if !allowed[raw] {
				return models.CloudIngestBatch{}, probe, fmt.Errorf("%w: 第 %d 条链接不属于该论坛帖子，请刷新后重试", models.ErrCloudIngestBatchInvalidInput, i+1)
			}
		}
	}

	batch.CreatedBy = createdBy
	created, err := s.batchRepo.Create(ctx, batch)
	if err != nil {
		return models.CloudIngestBatch{}, models.CloudDownloadBatchResult{}, err
	}

	if created.CloudOnly {
		source := models.CloudDownloadSourceToolbox
		if input.PostID != nil {
			source = models.CloudDownloadSourceForumPost
		}
		attached := 0
		for _, candidate := range candidates {
			i, link := candidate.index, candidate.link
			item := &probe.Items[i]
			// 模式和入库批必须与创建任务原子写入，避免 worker 先触发本地下载。
			if created.PreIngest && link.Kind != cloud.KindED2K {
				item.Status = models.CloudBatchInvalid
				item.Message = "预入库仅支持 ED2K 单文件"
				continue
			}
			candidateTask := models.CloudDownloadTask{
				Target: input.Target,
				PostID: input.PostID, Source: source, Protocol: string(link.Kind),
				InfoHash: link.InfoHash, SourceURL: link.Raw, DeclaredName: link.Name, DeclaredSize: link.SizeBytes,
				Status: models.CloudDownloadPending, CreatedBy: createdBy, CloudOnly: true,
				IngestBatchID: &created.ID, IngestTitle: titles[i], IngestForced: forced[i],
			}
			if created.MagnetMode != "" {
				if link.Kind != cloud.KindMagnet || len(link.Raw) > 8192 || strings.ContainsAny(link.Raw, "\r\n") {
					item.Status, item.Message = models.CloudBatchInvalid, "仅支持有效磁力链"
					continue
				}
				candidateTask.MagnetState = "pending"
				candidateTask.Source = models.CloudDownloadSourceManual
			}
			var task models.CloudDownloadTask
			var fresh bool
			var e error
			if created.PreIngest {
				task, fresh, e = s.batchRepo.CreatePreIngest(ctx, created, candidateTask)
			} else {
				task, fresh, e = s.repo.CreateOrGet(ctx, candidateTask)
			}
			if e != nil {
				item.Status = models.CloudBatchFailed
				item.Message = "创建任务失败"
				continue
			}
			item.TaskID = &task.ID
			if !fresh {
				item.Status = models.CloudBatchInvalid
				item.Message = "已有任务，保留原处理方式，请在任务列表查看或手动云端入库"
				if created.MagnetMode != "" {
					item.Status = models.CloudBatchDuplicate
					item.Message = "已有任务，沿用原目录及处理方式"
				}
				continue
			}
			attached++
			item.Attached = true
			item.Forced = forced[i]
			item.Status = models.CloudBatchSubmitted
			if s.EnqueueCommittedTask(task) != nil {
				item.Message = "任务已保存，等待队列恢复"
			}
		}
		probe.Summary = summarizeCloudDownloadBatch(probe.Items)
		if attached == 0 {
			if err := s.batchRepo.Delete(ctx, created.ID); err != nil {
				return created, probe, err
			}
			return models.CloudIngestBatch{}, probe, nil
		}
		return created, probe, nil
	}
	// 已下载过的成员会在请求内立刻导入；只做前几个，其余交给修复扫描，
	// 避免一次请求里串行跑 50 次 ffprobe。
	inlineImports := 0
	attachedCount := 0
	result, submitErr := s.submitBatch(ctx, rawLinks, createdBy, input.PostID, func(ctx context.Context, index int, taskID int64, hasTask bool, item *models.CloudDownloadBatchItem) {
		item.Forced = forced[index]
		if !hasTask || taskID == 0 {
			return
		}
		attached, attachErr := s.batchRepo.AttachTask(ctx, taskID, created.ID, titles[index], forced[index])
		if attachErr != nil {
			item.Message = joinIngestMessage(item.Message, "入库批归属失败: "+attachErr.Error())
			return
		}
		if !attached {
			item.Message = joinIngestMessage(item.Message, "该链接已属于其它入库批，本次未改归属")
			return
		}
		item.Attached = true
		attachedCount++
		if inlineImports < maxInlineAutoImports {
			inlineImports++
			s.autoImportBatchMember(ctx, taskID)
		}
	})
	if submitErr != nil || (input.PostID != nil && attachedCount == 0) {
		// 论坛提交时资源可能已被其他批次接收，清理没有成员的空批。
		if dropErr := s.batchRepo.Delete(ctx, created.ID); dropErr != nil {
			s.logWarn("drop ingest batch after failure", "batch_id", created.ID, "error", dropErr)
		}
		return models.CloudIngestBatch{}, result, submitErr
	}
	return created, result, nil
}

func joinIngestMessage(existing, extra string) string {
	if strings.TrimSpace(existing) == "" {
		return extra
	}
	return existing + "；" + extra
}

// autoImportBatchMember runs the batch preset for one completed member. It is
// safe to call repeatedly: the import record's task_id is unique and a
// terminal import returns the existing record.
func (s *CloudDownloadService) autoImportBatchMember(ctx context.Context, taskID int64) {
	if s.batchImporter == nil {
		return
	}
	importCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), autoImportTimeout)
	defer cancel()
	if err := s.batchImporter.AutoImportFromBatch(importCtx, taskID); err != nil {
		s.logWarn("auto import batch member failed", "task_id", taskID, "error", err)
	}
}

// reconcileBatchIngest repairs lost auto-import wakeups: a member that already
// finished downloading but never got an import record is retried here.
func (s *CloudDownloadService) reconcileBatchIngest(ctx context.Context) {
	if s.batchRepo == nil || s.batchImporter == nil {
		return
	}
	taskIDs, err := s.batchRepo.ListAwaitingAutoImport(ctx, 10)
	if err != nil {
		s.logWarn("reconcile batch ingest: list failed", "error", err)
		return
	}
	for _, taskID := range taskIDs {
		s.autoImportBatchMember(ctx, taskID)
	}
	if len(taskIDs) > 0 {
		s.logInfo("batch ingest reconciled", "awaiting_import", len(taskIDs))
	}
}
