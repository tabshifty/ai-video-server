package services

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
)

// LTXDriveResult 只报告本轮观察到的状态。发布、换源和下次调度均由资源工作流决策。
type LTXDriveResult struct {
	State       string
	Message     string
	CandidateID uuid.UUID
}

type ltxTaskStore interface {
	MarkLTXScanning(context.Context, int64, uuid.UUID) error
	UpdateLTXTask(context.Context, models.CloudDownloadTask, *models.CloudDownloadTask, []models.LTXDriveFile, uuid.UUID) error
	RecordLTXQuota(context.Context, models.CloudTarget, cloud.Quota) error
}
type ltxPollDrive interface {
	ltxScanDrive
	RemainingBytes(context.Context, string) (int64, error)
}

// PollLTX 每次至多一次提交或进度核对。不会启动本地下载、长时间等待或删除已有 115 任务。
func (s *CloudDownloadService) PollLTX(ctx context.Context, repo *repository.VideoRepository, drive *cloud.Drive, task models.CloudDownloadTask, code string, minFree int64, lease uuid.UUID) (LTXDriveResult, error) {
	if drive == nil || repo == nil {
		return ltxHold(task, "请先启用 115 网盘"), nil
	}
	return s.pollLTX(ctx, repo, drive, task, code, minFree, lease)
}

func ltxHold(t models.CloudDownloadTask, message string) LTXDriveResult {
	state := "waiting"
	switch t.Status {
	case models.CloudDownloadSubmitting, models.CloudDownloadQueued:
		state = "downloading"
	case models.CloudDownloadCompleted:
		state = "scan_failed"
	}
	return LTXDriveResult{State: state, Message: message}
}

func (s *CloudDownloadService) pollLTX(ctx context.Context, r ltxTaskStore, d ltxPollDrive, t models.CloudDownloadTask, code string, minFree int64, lease uuid.UUID) (LTXDriveResult, error) {
	if t.Source != models.CloudDownloadSourceLTX || !t.CloudOnly || t.IngestBatchID != nil || t.MagnetState != "" || !ValidCloudTarget(t.Target) || t.Target.ID == "0" || t.Target.Path != ltxPath {
		return LTXDriveResult{State: "review", Message: "任务与专用目录或云端处理方式不符"}, nil
	}
	switch t.Status {
	case models.CloudDownloadCompleted:
		return scanLTXResult(ctx, r, d, t, t, code, lease)
	case models.CloudDownloadFailed:
		return LTXDriveResult{State: "failed", Message: "115 云下载已明确失败"}, nil
	case models.CloudDownloadPending, models.CloudDownloadSubmitting, models.CloudDownloadQueued:
	default:
		return LTXDriveResult{State: "review", Message: "无法识别原云下载进度"}, nil
	}
	link, err := cloud.ParseLink(t.SourceURL)
	if err != nil || string(link.Kind) != t.Protocol || link.InfoHash != t.InfoHash || strings.ContainsAny(t.SourceURL, "\r\n\x00") {
		return LTXDriveResult{State: "review", Message: "来源与原云下载任务不符"}, nil
	}
	if s == nil || s.ensureSession == nil {
		return ltxHold(t, "请先启用 115 云下载"), nil
	}
	session, state, err := s.ensureSession(ctx)
	if err != nil || session == nil {
		return ltxHold(t, "请检查 115 浏览器或登录状态"), nil
	}
	defer session.Close()
	if !state.LoggedIn || state.UserID != t.Target.Account {
		return ltxHold(t, "请登录原 115 账号后继续"), nil
	}

	remote, err := session.FindUniqueTask(ctx, t.InfoHash)
	if errors.Is(err, cloud.ErrAmbiguousTask) {
		return LTXDriveResult{State: "review", Message: "115 存在多条相同哈希的下载，请核实原任务"}, nil
	}
	if err != nil {
		return ltxHold(t, "无法核实 115 原任务，稍后继续查询"), nil
	}
	if remote == nil {
		if t.Status != models.CloudDownloadPending {
			return ltxHold(t, "尚未查到已提交任务，等待 115 确认"), nil
		}
		return submitLTX(ctx, r, d, session, t, minFree, lease)
	}
	if !strings.EqualFold(remote.InfoHash, t.InfoHash) || remote.WPPathID != "" && remote.WPPathID != t.Target.ID {
		return LTXDriveResult{State: "review", Message: "115 原任务的来源或保存位置不同，请核对"}, nil
	}
	next := t
	if cloudTaskUnusable(remote) {
		next.Status = models.CloudDownloadFailed
		next.ErrorMessage = "115 云下载失败或任务已删除"
		return LTXDriveResult{State: "failed", Message: next.ErrorMessage}, r.UpdateLTXTask(ctx, t, &next, nil, lease)
	}
	percent := remote.Percent
	if percent < 0 {
		percent = 0
	}
	next.ProgressPercent = &percent
	if !remote.Finished() {
		next.Status = models.CloudDownloadQueued
		return ltxHold(next, "115 云下载进行中"), r.UpdateLTXTask(ctx, t, &next, nil, lease)
	}
	percent = 100
	next.Status = models.CloudDownloadCompleted
	next.CloudUserID = state.UserID
	next.CloudParentID = remote.WPPathID
	next.CloudFileID = remote.DeleteFileID
	next.CloudFileCategory = remote.FileCategory
	next.PickCode = remote.PickCode
	if next.CloudFileID == "" && remote.FileCategory != 1 && remote.WPPathID == t.Target.ID && remote.FileID != t.Target.ID {
		next.CloudFileID = remote.FileID
	}
	if remote.Name != "" {
		next.DeclaredName = remote.Name
	}
	if remote.Size > 0 {
		next.DeclaredSize = &remote.Size
	}
	return scanLTXResult(ctx, r, d, t, next, code, lease)
}

// 读取失败即让旧余额失效，不能在下一轮继续按旧值创建任务。
func checkLTXQuota(ctx context.Context, r ltxTaskStore, session cloudSession, target models.CloudTarget) (cloud.Quota, error) {
	q, err := session.Quota(ctx)
	if err != nil {
		q = cloud.Quota{}
	}
	return q, errors.Join(err, r.RecordLTXQuota(ctx, target, q))
}

func submitLTX(ctx context.Context, r ltxTaskStore, d ltxPollDrive, session cloudSession, t models.CloudDownloadTask, minFree int64, lease uuid.UUID) (LTXDriveResult, error) {
	if err := checkLTXTarget(ctx, d, t.Target); err != nil {
		return ltxHold(t, err.Error()), nil
	}
	quota, err := checkLTXQuota(ctx, r, session, t.Target)
	if err != nil || !quota.SurplusKnown {
		return ltxHold(t, "无法核实 115 云下载剩余额度"), nil
	}
	if quota.Surplus <= 0 {
		return ltxHold(t, "115 云下载剩余额度为零"), nil
	}
	if minFree > 0 {
		free, err := d.RemainingBytes(ctx, t.Target.Account)
		if err != nil || free < 0 {
			return ltxHold(t, "无法核实 115 剩余空间"), nil
		}
		if free < minFree || t.DeclaredSize != nil && *t.DeclaredSize > free-minFree {
			return ltxHold(t, "115 剩余空间不足，已触发空间保护"), nil
		}
	}
	if drive, ok := d.(*cloud.Drive); ok && !drive.Guard().Allowed(ctx) {
		return ltxHold(t, "115 账号保护中，等待恢复"), nil
	}
	// 先持久化提交权。超时、进程中断或回执丢失后，仅按原哈希核对，不能盲目重投。
	next := t
	next.Status = models.CloudDownloadSubmitting
	if err := r.UpdateLTXTask(ctx, t, &next, nil, lease); err != nil {
		if errors.Is(err, repository.ErrLTXSubmissionPaused) || errors.Is(err, repository.ErrLTXQuota) {
			return ltxHold(t, err.Error()), nil
		}
		if errors.Is(err, repository.ErrLTXSubmissionChanged) {
			return LTXDriveResult{State: "review", Message: err.Error()}, nil
		}
		return LTXDriveResult{}, err
	}
	t = next
	response, err := session.SubmitURLs(ctx, []string{t.SourceURL}, t.Target.ID)
	if err != nil || !response.State && response.ErrCode != cloud.ErrCodeTaskExists {
		return ltxHold(t, "115 提交结果未确认，等待核对原任务"), nil
	}
	next.Status = models.CloudDownloadQueued
	return ltxHold(next, "已提交，等待 115 下载"), r.UpdateLTXTask(ctx, t, &next, nil, lease)
}

func scanLTXResult(ctx context.Context, r ltxTaskStore, d ltxScanDrive, prev, next models.CloudDownloadTask, code string, lease uuid.UUID) (LTXDriveResult, error) {
	if err := r.MarkLTXScanning(ctx, prev.ID, lease); err != nil {
		return LTXDriveResult{}, err
	}
	var files []models.LTXDriveFile
	err := checkLTXTarget(ctx, d, next.Target)
	if err == nil {
		files, err = scanLTX(ctx, d, next, code)
	}
	result := LTXDriveResult{State: "review", Message: "未找到唯一可信的正片，请人工核对候选"}
	next.ErrorMessage = ""
	if err != nil {
		files = nil
		next.ErrorMessage = err.Error()
		result = ltxHold(next, next.ErrorMessage)
	} else if id := pickLTXFile(files); id != uuid.Nil {
		result = LTXDriveResult{State: "ready", CandidateID: id}
	}
	return result, r.UpdateLTXTask(ctx, prev, &next, files, lease)
}
