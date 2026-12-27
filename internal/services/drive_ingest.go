package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
)

// 选择令牌只用于入队。队列中长时间等待或进程重启后，仍用原账号和单文件身份下载。
func (s *CloudDownloadService) downloadDriveFile(ctx context.Context, task models.CloudDownloadTask, session cloudSession, account string) error {
	file := cloud.DriveFile{
		ID: task.CloudFileID, Account: task.CloudUserID, Pick: task.PickCode,
		Name: task.DeclaredName, Parent: task.CloudParentID, SHA: task.DriveSHA1,
	}
	if account == "" || account != file.Account {
		return s.fail(ctx, task.ID, "115 账号已切换，请切回选择文件时的账号后重试")
	}
	if !file.Valid() || task.CloudFileCategory != 1 || task.CloudOnly || task.IngestBatchID == nil {
		return s.fail(ctx, task.ID, "网盘文件信息不完整，请重新选择视频")
	}
	if err := session.CheckDriveFile(ctx, &file); err != nil {
		return s.fail(ctx, task.ID, "无法确认 115 文件，请检查原文件和登录状态后重试")
	}
	if err := s.repo.SetReady(ctx, task.ID, file.Pick, file.ID, file.Parent, file.Account, 1); err != nil {
		return err
	}
	// 同一批可能跨多个目录，文件名和大小都可能相同。仅用任务自己的暂存名匹配。
	name := local115Name(fmt.Sprintf("115-%d-%s", task.ID, strings.ReplaceAll(file.Name, "/", "_")), task.ID)
	return s.downloadToLocal(ctx, task, session, file.Pick, localDownloadTarget{
		name: name, size: task.DeclaredSize, strictSize: true, exactName: true,
	})
}

// SubmitDriveIngestBatch 只把已由选择器解析的文件加入本地下载队列，按选择顺序返回结果。
func (s *CloudDownloadService) SubmitDriveIngestBatch(ctx context.Context, input models.CloudIngestBatchInput, files []cloud.DriveFile, owner uuid.UUID) (models.CloudIngestBatch, models.CloudDownloadBatchResult, error) {
	var batch models.CloudIngestBatch
	var result models.CloudDownloadBatchResult
	if owner == uuid.Nil || len(input.Links) != len(files) || input.VideoType != "short" ||
		input.CloudOnly || input.PreIngest || input.PostID != nil || input.MagnetMode != "" || input.AVScrape || input.Target != (models.CloudTarget{}) {
		return batch, result, fmt.Errorf("%w: 网盘本地入库只支持短视频", models.ErrCloudIngestBatchInvalidInput)
	}
	preset, titles, err := normalizeCloudIngestBatchInput(input)
	if err != nil {
		return batch, result, err
	}
	if s.batchRepo == nil {
		return batch, result, errors.New("入库批未配置")
	}
	preset.CreatedBy = &owner
	result.Items = make([]models.CloudDownloadBatchItem, len(files))
	seen := make(map[string]bool, len(files))
	for i, file := range files {
		item := &result.Items[i]
		if !file.Valid() || file.Other {
			item.Status, item.Message = models.CloudBatchInvalid, "选择已失效或不是视频，请重新选择"
			continue
		}
		key := file.Account + ":" + file.ID
		if seen[key] {
			item.Status, item.Message = models.CloudBatchDuplicate, "本批已选择该文件"
			continue
		}
		seen[key] = true
		if batch.ID == uuid.Nil {
			batch, err = s.batchRepo.Create(ctx, preset)
			if err != nil {
				return batch, result, err
			}
		}
		title := titles[i].Title
		if batch.TitleMode == models.CloudIngestTitleUniform {
			title = ""
		}
		task, fresh, err := s.batchRepo.CreateDriveTask(ctx, batch, file, title)
		if err != nil {
			item.Status, item.Message = models.CloudBatchFailed, "无法创建任务，请检查文件是否已回收或正在清理"
			if errors.Is(err, repository.ErrPreIngestSourceExists) {
				item.Status, item.Message = models.CloudBatchDuplicate, "文件已关联或内容重复"
			}
			continue
		}
		item.TaskID = &task.ID
		if !fresh {
			switch task.Status {
			case models.CloudDownloadCompleted:
				item.Status, item.Message = models.CloudBatchSkippedCompleted, "已有下载记录，请在原任务查看入库结果"
			case models.CloudDownloadFailed, models.CloudDownloadBlocked:
				if _, err := s.Retry(ctx, task.ID); err != nil {
					item.Status, item.Message = models.CloudBatchFailed, "未确认重试结果，请检查原任务"
				} else {
					item.Status, item.Message = models.CloudBatchRetried, "已按原入库批的设置重试"
				}
			default:
				item.Status, item.Message = models.CloudBatchSkippedActive, "已有进行中的下载任务"
			}
			continue
		}
		item.Attached, item.Status = true, models.CloudBatchSubmitted
		if err := s.EnqueueCommittedTask(task); err != nil {
			item.Message = "任务已保存，等待队列恢复"
		}
	}
	result.Summary = summarizeCloudDownloadBatch(result.Items)
	if batch.ID != uuid.Nil && result.Summary.Submitted == 0 {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		err = s.batchRepo.Delete(cleanup, batch.ID)
		batch = models.CloudIngestBatch{}
	}
	return batch, result, err
}
