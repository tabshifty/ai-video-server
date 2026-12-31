package services

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/cloudguard"
	"video-server/internal/models"
	"video-server/internal/repository"
)

// CloudDownloadEnqueuer schedules the worker task for one task id.
type CloudDownloadEnqueuer interface {
	EnqueueCloudDownload(taskID int64, retryCount int) error
}

// cloudDownloadRepository is the persistence surface used by the service.
// *repository.CloudDownloadRepository implements it; tests provide a fake.
type cloudDownloadRepository interface {
	ForumED2KLinks(ctx context.Context, postID uuid.UUID) ([]string, error)
	CreateOrGet(ctx context.Context, task models.CloudDownloadTask) (models.CloudDownloadTask, bool, error)
	GetByID(ctx context.Context, id int64) (models.CloudDownloadTask, error)
	List(ctx context.Context, filter models.CloudDownloadFilter, page, pageSize int) ([]models.CloudDownloadTask, int, error)
	SetArchived(ctx context.Context, ids []int64, archived bool) (int64, error)
	StatusByHashes(ctx context.Context, hashes []string) (map[string]models.CloudDownloadStatus, error)
	SetStatus(ctx context.Context, id int64, status, blockedReason, errorMessage string) error
	Touch(ctx context.Context, id int64) error
	RequeueStale(ctx context.Context, id int64, staleBefore time.Time) (int, bool, error)
	SetProgress(ctx context.Context, id int64, percent float64, cloudStatus string) error
	CompleteMagnet(ctx context.Context, id int64, result models.CloudDownloadTask) error
	SetReady(ctx context.Context, id int64, pickCode, cloudFileID, cloudParentID, cloudUserID string, cloudFileCategory int) error
	SetLocalPath(ctx context.Context, id int64, localPath string) error
	BumpRetry(ctx context.Context, id int64) (bool, error)
	ReopenDownload(ctx context.Context, id int64, retryCount int) (bool, error)
	ClaimDownloadTrigger(ctx context.Context, id int64, previous *time.Time) (bool, error)
	ListUnfinished(ctx context.Context, limit int) ([]models.CloudDownloadTask, error)
}

// cloudSession is one attached 115 browser session. It exists so the state
// machine can be tested without a real browser.
type cloudSession interface {
	Close()
	Quota(ctx context.Context) (cloud.Quota, error)
	TargetDirID(ctx context.Context) (string, error)
	SubmitURLs(ctx context.Context, links []string, wpPathID string) (cloud.SubmitResult, error)
	FindTask(ctx context.Context, infoHash string) (*cloud.Task, error)
	WaitForTask(ctx context.Context, infoHash string, interval time.Duration, onProgress func(cloud.Task)) (*cloud.Task, error)
	CheckDriveFile(context.Context, *cloud.DriveFile) error
	CreateDownloadTask(ctx context.Context, name, pickCode string) error
	FindUniqueTask(ctx context.Context, infoHash string) (*cloud.Task, error)
	DeleteTaskByHash(ctx context.Context, infoHash string) error
}

type cloudSessionProvider func(ctx context.Context) (cloudSession, cloud.State, error)

// cloudDownloadImportSummaryRepository supplies the compact import view for
// task list rows. It is optional so the download service keeps working when
// the import feature is not wired (tests, older deployments).
type cloudDownloadImportSummaryRepository interface {
	ListSummariesByTaskIDs(ctx context.Context, taskIDs []int64) (map[int64]models.CloudDownloadImportSummary, error)
}

// cloudIngestBatchRepository persists batch ingest presets and binds tasks to
// them. *repository.CloudIngestBatchRepository implements it.
type cloudIngestBatchRepository interface {
	CreateDriveTask(context.Context, models.CloudIngestBatch, cloud.DriveFile, string) (models.CloudDownloadTask, bool, error)
	CreatePreIngest(ctx context.Context, batch models.CloudIngestBatch, task models.CloudDownloadTask) (models.CloudDownloadTask, bool, error)
	Create(ctx context.Context, batch models.CloudIngestBatch) (models.CloudIngestBatch, error)
	AttachTask(ctx context.Context, taskID int64, batchID uuid.UUID, title string, forced bool) (bool, error)
	Delete(ctx context.Context, id uuid.UUID) error
	ListAwaitingAutoImport(ctx context.Context, limit int) ([]int64, error)
}

// cloudBatchAutoImporter runs one batch's ingest preset for a completed task.
type cloudBatchAutoImporter interface {
	AutoImportFromBatch(ctx context.Context, taskID int64) error
}

// autoImportTimeout bounds the inline auto-import attempt that follows a
// finished download. The download itself is already committed, so a slow
// probe must never hold the cloud worker.
const autoImportTimeout = 5 * time.Minute

const (
	// cloudDownloadHeartbeatInterval keeps updated_at fresh while a worker is
	// genuinely waiting on 115 or on the native downloader. The reconciler uses
	// updated_at to distinguish a live long-running attempt from a dead one.
	cloudDownloadHeartbeatInterval = 30 * time.Second
	// cloudDownloadStaleAfter is intentionally several heartbeat intervals. A
	// missed beat must not let the reconciler create a second worker for a task
	// that is still alive.
	cloudDownloadStaleAfter = 5 * time.Minute
	// cloudDownloadSizeMismatchGrace is the fallback window after which a stable,
	// non-partial file is accepted even when the size declared by the source
	// (often a bogus 86-byte placeholder in old ed2k posts) disagrees with it.
	cloudDownloadSizeMismatchGrace = 30 * time.Second
)

// ErrDownloadNotStarted means the browser downloader never created a file for
// the triggered task; retrying must re-trigger instead of waiting hours.
var ErrDownloadNotStarted = errors.New("cloud: local download did not start")

// cloudFileDeletionSummaryRepository supplies the optional 115 cleanup view for
// task list rows.
type cloudFileDeletionSummaryRepository interface {
	ListSummariesByTaskIDs(ctx context.Context, taskIDs []int64) (map[int64]models.CloudDownloadFileDeletionSummary, error)
}

// dramaImportSummaryRepository supplies the short-drama import badge for task rows.
type dramaImportSummaryRepository interface {
	ListDramaImportSummariesByTaskIDs(ctx context.Context, taskIDs []int64) (map[int64]models.CloudDownloadDramaImportSummary, error)
}

// CloudDownloadService orchestrates parse -> 115 submit -> 115 wait -> download.
type CloudDownloadService struct {
	repo                  cloudDownloadRepository
	importSummaries       cloudDownloadImportSummaryRepository
	dramaImportSummaries  dramaImportSummaryRepository
	fileDeletions         cloudFileDeletionSummaryRepository
	batchRepo             cloudIngestBatchRepository
	batchImporter         cloudBatchAutoImporter
	client                *cloud.Client
	downloadDir           string
	enqueuer              CloudDownloadEnqueuer
	logger                *slog.Logger
	pollInterval          time.Duration
	filePollInterval      time.Duration
	fileStartTimeout      time.Duration
	fileWaitTimeout       time.Duration
	fileSizeMismatchGrace time.Duration
	heartbeatInterval     time.Duration
	ensureSession         cloudSessionProvider
	browserFiles          *browserFileWatch
}

// NewCloudDownloadService builds the service.
func NewCloudDownloadService(
	repo *repository.CloudDownloadRepository,
	client *cloud.Client,
	downloadDir string,
	enqueuer CloudDownloadEnqueuer,
	logger *slog.Logger,
) *CloudDownloadService {
	svc := &CloudDownloadService{
		repo:                  repo,
		client:                client,
		downloadDir:           downloadDir,
		enqueuer:              enqueuer,
		logger:                logger,
		pollInterval:          15 * time.Second,
		filePollInterval:      5 * time.Second,
		fileStartTimeout:      5 * time.Minute,
		fileWaitTimeout:       5 * time.Hour,
		fileSizeMismatchGrace: cloudDownloadSizeMismatchGrace,
		heartbeatInterval:     cloudDownloadHeartbeatInterval,
	}
	if client != nil {
		svc.ensureSession = func(ctx context.Context) (cloudSession, cloud.State, error) {
			session, state, err := client.EnsureSession(ctx)
			if err != nil {
				return nil, state, err
			}
			return liveCloudSession{session: session}, state, nil
		}
	}
	return svc
}

// SetImportSummaryRepository attaches the optional import summary lookup.
func (s *CloudDownloadService) SetImportSummaryRepository(repo cloudDownloadImportSummaryRepository) {
	s.importSummaries = repo
}

// SetDramaImportSummaryRepository attaches the optional short-drama import badge lookup.
func (s *CloudDownloadService) SetDramaImportSummaryRepository(repo dramaImportSummaryRepository) {
	s.dramaImportSummaries = repo
}

// SetIngestBatchRepository attaches the optional batch ingest persistence.
func (s *CloudDownloadService) SetIngestBatchRepository(repo cloudIngestBatchRepository) {
	s.batchRepo = repo
}

// SetBatchAutoImporter attaches the optional batch auto-import trigger.
func (s *CloudDownloadService) SetBatchAutoImporter(importer cloudBatchAutoImporter) {
	s.batchImporter = importer
}

// SetFileDeletionSummaryRepository attaches the optional 115 cleanup summary.
func (s *CloudDownloadService) SetFileDeletionSummaryRepository(repo cloudFileDeletionSummaryRepository) {
	s.fileDeletions = repo
}

// Submit parses a link, records the task (deduplicated by info hash) and
// schedules it. It returns the task plus whether this call created it.
func (s *CloudDownloadService) Submit(ctx context.Context, postID *uuid.UUID, rawLink string, createdBy *uuid.UUID, source string) (models.CloudDownloadTask, bool, error) {
	return s.submit(ctx, postID, rawLink, createdBy, source, true, nil, nil)
}

// SubmitMagnet 提交独立的云端任务，重复提交不改变已有任务的下载模式。
func (s *CloudDownloadService) SubmitMagnet(ctx context.Context, raw string, target models.CloudTarget, owner *uuid.UUID) (models.CloudDownloadTask, bool, error) {
	if len(raw) > 8192 || strings.ContainsAny(strings.TrimSpace(raw), "\r\n") {
		return models.CloudDownloadTask{}, false, cloud.ErrMalformedLink
	}
	if !ValidCloudTarget(target) {
		return models.CloudDownloadTask{}, false, errors.New("请重新选择 115 保存目录")
	}
	return s.submit(ctx, nil, raw, owner, models.CloudDownloadSourceManual, true, &target, func(task models.CloudDownloadTask) error {
		if !task.DriveMagnet() {
			return models.ErrCloudDownloadNotRetryable
		}
		return nil
	})
}

// SubmitInTransaction persists the normal submission without publishing uncommitted tasks.
// The caller commits first, then calls EnqueueCommittedTask; the reconciler repairs lost wakeups.
func (s *CloudDownloadService) SubmitInTransaction(ctx context.Context, tx pgx.Tx, postID uuid.UUID, link string, confirmedRetry int) (models.CloudDownloadTask, bool, error) {
	clone := *s
	clone.repo = repository.NewCloudDownloadRepositoryWithTx(tx)
	return clone.submit(ctx, &postID, link, nil, models.CloudDownloadSourceForumPost, false, nil, func(task models.CloudDownloadTask) error {
		if (task.Status == models.CloudDownloadFailed || task.Status == models.CloudDownloadBlocked) && task.RetryCount != confirmedRetry {
			return models.ErrCloudDownloadNotRetryable
		}
		return nil
	})
}

// EnqueueCommittedTask wakes a committed task without turning a transient queue error into download failure.
func (s *CloudDownloadService) EnqueueCommittedTask(task models.CloudDownloadTask) error {
	if task.Source == models.CloudDownloadSourceLTX {
		return models.ErrCloudDownloadNotRetryable
	}
	return s.enqueuer.EnqueueCloudDownload(task.ID, task.RetryCount)
}

func (s *CloudDownloadService) submit(ctx context.Context, postID *uuid.UUID, rawLink string, createdBy *uuid.UUID, source string, enqueue bool, magnetTarget *models.CloudTarget, retryPolicy func(models.CloudDownloadTask) error) (models.CloudDownloadTask, bool, error) {
	link, err := cloud.ParseLink(rawLink)
	if err != nil {
		return models.CloudDownloadTask{}, false, err
	}
	var target models.CloudTarget
	if magnetTarget != nil {
		if link.Kind != cloud.KindMagnet {
			return models.CloudDownloadTask{}, false, cloud.ErrUnsupportedLink
		}
		target = *magnetTarget
	}
	source = strings.TrimSpace(source)
	if source == "" {
		source = models.CloudDownloadSourceManual
		if postID != nil {
			source = models.CloudDownloadSourceForumPost
		}
	}
	switch source {
	case models.CloudDownloadSourceForumPost, models.CloudDownloadSourceToolbox, models.CloudDownloadSourceManual:
	default:
		return models.CloudDownloadTask{}, false, fmt.Errorf("invalid cloud download source %q", source)
	}
	task, created, err := s.repo.CreateOrGet(ctx, models.CloudDownloadTask{
		CloudOnly:    magnetTarget != nil,
		Target:       target,
		PostID:       postID,
		Source:       source,
		Protocol:     string(link.Kind),
		InfoHash:     link.InfoHash,
		SourceURL:    link.Raw,
		DeclaredName: link.Name,
		DeclaredSize: link.SizeBytes,
		Status:       models.CloudDownloadPending,
		CreatedBy:    createdBy,
	})
	if err != nil {
		return models.CloudDownloadTask{}, false, err
	}

	// 已被 LTX 认领的链接只能由资源库调度，不允许通用入口重交或取出原始链接。
	if task.Source == models.CloudDownloadSourceLTX {
		return models.CloudDownloadTask{}, false, models.ErrCloudDownloadNotRetryable
	}
	if retryPolicy != nil {
		if err := retryPolicy(task); err != nil {
			return task, created, err
		}
	}
	switch {
	case created || task.Status == models.CloudDownloadPending:
		// Fresh row or a pending row whose enqueue was lost; schedule it.
	case task.Status == models.CloudDownloadFailed || task.Status == models.CloudDownloadBlocked:
		// A new user action is also an explicit retry: reset the attempt so
		// the worker rechecks 115 while preserving any native transfer.
		bumped, err := s.repo.BumpRetry(ctx, task.ID)
		if err != nil {
			return task, created, err
		}
		task, err = s.repo.GetByID(ctx, task.ID)
		if err != nil {
			return task, created, err
		}
		if !bumped {
			// Another request already retried or completed this row; do not
			// enqueue a second job for the same user action.
			return task, created, nil
		}
	default:
		// submitting/queued/ready/downloading: the reconciler owns the row.
		return task, created, nil
	}

	if !enqueue {
		return task, created, nil
	}
	if err := s.enqueuer.EnqueueCloudDownload(task.ID, task.RetryCount); err != nil {
		// Keep the persisted row consistent with the returned error: a
		// pending row would otherwise be picked up by the reconciler while the
		// caller (and a batch item) reports failure.
		_ = s.fail(ctx, task.ID, fmt.Sprintf("入队失败: %v", err))
		return task, created, fmt.Errorf("enqueue cloud download: %w", err)
	}
	return task, created, nil
}

// cloudBatchDecorator lets a caller add batch-specific bookkeeping to one
// resolved item without forking the whole submit loop. taskID is valid only
// when hasTask is true.
type cloudBatchDecorator func(ctx context.Context, index int, taskID int64, hasTask bool, item *models.CloudDownloadBatchItem)

// SubmitBatch explicitly submits up to CloudDownloadBatchLimit links. It
// creates no batch entity: every link becomes an independent task and gets
// its own outcome. Existing completed/active tasks are skipped; failed or
// blocked tasks are retried; one item's failure never aborts the batch.
func (s *CloudDownloadService) SubmitBatch(ctx context.Context, links []string, createdBy *uuid.UUID) (models.CloudDownloadBatchResult, error) {
	return s.submitBatch(ctx, links, createdBy, nil, nil)
}

func (s *CloudDownloadService) submitBatch(ctx context.Context, links []string, createdBy, postID *uuid.UUID, decorate cloudBatchDecorator) (models.CloudDownloadBatchResult, error) {
	result := models.CloudDownloadBatchResult{Items: make([]models.CloudDownloadBatchItem, len(links))}
	if len(links) == 0 {
		return result, fmt.Errorf("links 不能为空")
	}
	if len(links) > models.CloudDownloadBatchLimit {
		return result, fmt.Errorf("单次最多 %d 条链接", models.CloudDownloadBatchLimit)
	}

	candidates := parseCloudBatchCandidates(links, &result)

	hashes := make([]string, 0, len(candidates))
	for _, item := range candidates {
		hashes = append(hashes, item.link.InfoHash)
	}
	statuses := map[string]models.CloudDownloadStatus{}
	if len(hashes) > 0 {
		loaded, err := s.repo.StatusByHashes(ctx, hashes)
		if err != nil {
			return result, fmt.Errorf("load cloud download statuses: %w", err)
		}
		statuses = loaded
	}

	source := models.CloudDownloadSourceToolbox
	if postID != nil {
		source = models.CloudDownloadSourceForumPost
	}
	for _, item := range candidates {
		existing, exists := statuses[item.link.InfoHash]
		if exists {
			if postID != nil {
				var reason string
				switch {
				case existing.IngestBatchID != nil:
					reason = "已加入其他入库批次"
				case existing.ImportStatus != "":
					reason = "已有入库记录，请在云下载任务中查看"
				case existing.LocalFileDeleted && existing.Status == models.CloudDownloadCompleted:
					reason = "本地文件已删除，请先补下载"
				}
				if reason != "" {
					result.Items[item.index].Status = models.CloudBatchInvalid
					result.Items[item.index].Message = reason
					continue
				}
			}
			decision := decideCloudBatchExisting(existing.Status)
			if decision.skip {
				result.Items[item.index].Status = decision.status
				id := existing.TaskID
				result.Items[item.index].TaskID = &id
				if decorate != nil {
					decorate(ctx, item.index, id, true, &result.Items[item.index])
				}
				continue
			}
			// Explicit user action (failed/blocked): fall through and retry.
		}

		task, created, err := s.Submit(ctx, postID, item.raw, createdBy, source)
		if err != nil {
			result.Items[item.index].Status = models.CloudBatchFailed
			result.Items[item.index].Message = err.Error()
			if decorate != nil {
				decorate(ctx, item.index, 0, false, &result.Items[item.index])
			}
			continue
		}
		id := task.ID
		result.Items[item.index].TaskID = &id
		switch {
		case created:
			result.Items[item.index].Status = models.CloudBatchSubmitted
		case task.Status == models.CloudDownloadCompleted:
			result.Items[item.index].Status = models.CloudBatchSkippedCompleted
		case exists && (existing.Status == models.CloudDownloadFailed || existing.Status == models.CloudDownloadBlocked):
			result.Items[item.index].Status = models.CloudBatchRetried
		case isCloudDownloadBatchActive(task.Status):
			// A concurrent submitter won the create race; do not report a new
			// submission for a task this request did not create.
			result.Items[item.index].Status = models.CloudBatchSkippedActive
		default:
			result.Items[item.index].Status = models.CloudBatchFailed
			result.Items[item.index].Message = "任务状态已变化，请刷新后重试"
		}
		if decorate != nil {
			decorate(ctx, item.index, task.ID, true, &result.Items[item.index])
		}
	}

	result.Summary = summarizeCloudDownloadBatch(result.Items)
	return result, nil
}

// cloudBatchCandidate is one parsed, deduplicated link ready for submission.
type cloudBatchCandidate struct {
	index int
	raw   string
	link  cloud.Link
}

// parseCloudBatchCandidates fills invalid/duplicate items and returns the
// remaining candidates in input order.
func parseCloudBatchCandidates(links []string, result *models.CloudDownloadBatchResult) []cloudBatchCandidate {
	candidates := make([]cloudBatchCandidate, 0, len(links))
	seen := make(map[string]int, len(links))
	for index, raw := range links {
		trimmed := strings.TrimSpace(raw)
		result.Items[index] = models.CloudDownloadBatchItem{Link: trimmed}
		if trimmed == "" {
			result.Items[index].Status = models.CloudBatchInvalid
			result.Items[index].Message = "链接为空"
			continue
		}
		parsed, err := cloud.ParseLink(trimmed)
		if err != nil {
			result.Items[index].Status = models.CloudBatchInvalid
			result.Items[index].Message = err.Error()
			continue
		}
		result.Items[index].InfoHash = parsed.InfoHash
		if firstIndex, ok := seen[parsed.InfoHash]; ok {
			result.Items[index].Status = models.CloudBatchDuplicate
			result.Items[index].Message = fmt.Sprintf("与第 %d 条重复", firstIndex+1)
			continue
		}
		seen[parsed.InfoHash] = index
		candidates = append(candidates, cloudBatchCandidate{index: index, raw: trimmed, link: parsed})
	}
	return candidates
}

// cloudBatchExistingDecision is how an already tracked info hash is handled.
type cloudBatchExistingDecision struct {
	status string
	skip   bool
}

func decideCloudBatchExisting(status string) cloudBatchExistingDecision {
	switch status {
	case models.CloudDownloadCompleted:
		return cloudBatchExistingDecision{status: models.CloudBatchSkippedCompleted, skip: true}
	case models.CloudDownloadPending, models.CloudDownloadSubmitting,
		models.CloudDownloadQueued, models.CloudDownloadReady,
		models.CloudDownloadDownloading:
		return cloudBatchExistingDecision{status: models.CloudBatchSkippedActive, skip: true}
	case models.CloudDownloadFailed, models.CloudDownloadBlocked:
		return cloudBatchExistingDecision{}
	default:
		// Unknown future state: do not risk resetting it.
		return cloudBatchExistingDecision{status: models.CloudBatchSkippedActive, skip: true}
	}
}

func isCloudDownloadBatchActive(status string) bool {
	switch status {
	case models.CloudDownloadPending, models.CloudDownloadSubmitting,
		models.CloudDownloadQueued, models.CloudDownloadReady,
		models.CloudDownloadDownloading:
		return true
	default:
		return false
	}
}

func summarizeCloudDownloadBatch(items []models.CloudDownloadBatchItem) models.CloudDownloadBatchSummary {
	summary := models.CloudDownloadBatchSummary{Total: len(items)}
	for _, item := range items {
		switch item.Status {
		case models.CloudBatchSubmitted:
			summary.Submitted++
		case models.CloudBatchRetried:
			summary.Retried++
		case models.CloudBatchSkippedCompleted:
			summary.SkippedCompleted++
		case models.CloudBatchSkippedActive:
			summary.SkippedActive++
		case models.CloudBatchDuplicate:
			summary.Duplicate++
		case models.CloudBatchInvalid:
			summary.Invalid++
		case models.CloudBatchFailed:
			summary.Failed++
		}
		if item.Forced {
			summary.Forced++
		}
	}
	return summary
}

// ForceRetry deletes the finished 115 task and submits the original link
// again. It exists for tasks whose cloud file disappeared: a plain retry keeps
// the existing 115 task and can never recreate the download.
func (s *CloudDownloadService) ForceRetry(ctx context.Context, id int64) (models.CloudDownloadTask, error) {
	task, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.CloudDownloadTask{}, fmt.Errorf("%w: %d", models.ErrCloudDownloadNotFound, id)
		}
		return models.CloudDownloadTask{}, err
	}
	if task.Protocol == models.CloudProtocolDrive || task.Source == models.CloudDownloadSourceLTX || task.Status != models.CloudDownloadFailed && task.Status != models.CloudDownloadBlocked {
		return task, fmt.Errorf("%w: %s", models.ErrCloudDownloadNotRetryable, task.Status)
	}
	session, _, err := s.ensureSession(ctx)
	if err != nil {
		return models.CloudDownloadTask{}, err
	}
	defer session.Close()
	existing, err := session.FindUniqueTask(ctx, task.InfoHash)
	if err != nil {
		return models.CloudDownloadTask{}, fmt.Errorf("查找 115 任务失败: %w", err)
	}
	if existing != nil {
		if err := session.DeleteTaskByHash(ctx, task.InfoHash); err != nil {
			return models.CloudDownloadTask{}, err
		}
	}
	return s.Retry(ctx, id)
}

// Redownload restores missing local staging without deleting the 115 task.
func (s *CloudDownloadService) Redownload(ctx context.Context, id int64) (models.CloudDownloadTask, error) {
	task, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return task, models.ErrCloudDownloadNotFound
	}
	if err != nil {
		return task, err
	}
	if task.CloudOnly || task.Status != models.CloudDownloadCompleted {
		return task, models.ErrCloudDownloadNotRetryable
	}
	if task.LocalPath != "" {
		local, err := resolveManagedLocalPath(s.downloadDir, task.LocalPath)
		if err != nil {
			return task, err
		}
		if _, err := os.Stat(local); err == nil {
			return task, models.ErrCloudLocalFileExists
		} else if !os.IsNotExist(err) {
			return task, fmt.Errorf("检查下载文件失败: %w", err)
		}
	}
	won, err := s.repo.ReopenDownload(ctx, id, task.RetryCount)
	if err != nil {
		return task, err
	}
	if !won {
		return task, models.ErrCloudDownloadNotRetryable
	}
	return s.enqueueRetry(ctx, id, true)
}

// Retry resets a failed/blocked task and schedules it again.
func (s *CloudDownloadService) Retry(ctx context.Context, id int64) (models.CloudDownloadTask, error) {
	task, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.CloudDownloadTask{}, fmt.Errorf("%w: %d", models.ErrCloudDownloadNotFound, id)
		}
		return models.CloudDownloadTask{}, err
	}
	if task.Source == models.CloudDownloadSourceLTX || task.Status != models.CloudDownloadFailed && task.Status != models.CloudDownloadBlocked {
		return task, fmt.Errorf("%w: %s", models.ErrCloudDownloadNotRetryable, task.Status)
	}
	bumped, err := s.repo.BumpRetry(ctx, id)
	if err != nil {
		return models.CloudDownloadTask{}, err
	}
	return s.enqueueRetry(ctx, id, bumped)
}

func (s *CloudDownloadService) enqueueRetry(ctx context.Context, id int64, bumped bool) (models.CloudDownloadTask, error) {
	updated, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return models.CloudDownloadTask{}, err
	}
	if !bumped {
		if updated.Status == models.CloudDownloadPending {
			return updated, nil
		}
		return updated, fmt.Errorf("%w: %s", models.ErrCloudDownloadNotRetryable, updated.Status)
	}
	if err := s.enqueuer.EnqueueCloudDownload(updated.ID, updated.RetryCount); err != nil {
		// Keep the row recoverable instead of leaving it pending with no job.
		_ = s.fail(ctx, id, fmt.Sprintf("重新入队失败: %v", err))
		return models.CloudDownloadTask{}, fmt.Errorf("enqueue cloud download: %w", err)
	}
	return updated, nil
}

// Get returns one task.
func (s *CloudDownloadService) Get(ctx context.Context, id int64) (models.CloudDownloadTask, error) {
	task, err := s.repo.GetByID(ctx, id)
	if task.Source == models.CloudDownloadSourceLTX {
		return models.CloudDownloadTask{}, models.ErrCloudDownloadNotFound
	}
	return task, err
}

// List returns a filtered page, decorated with explicit import summaries.
func (s *CloudDownloadService) List(ctx context.Context, filter models.CloudDownloadFilter, page, pageSize int) ([]models.CloudDownloadTask, int, error) {
	tasks, total, err := s.repo.List(ctx, filter, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	s.attachImportSummaries(ctx, tasks)
	s.attachDramaImportSummaries(ctx, tasks)
	s.attachFileDeletionSummaries(ctx, tasks)
	return tasks, total, nil
}

// SetArchived 只调整任务的列表归属，不触发下载、导入或文件清理。
func (s *CloudDownloadService) SetArchived(ctx context.Context, ids []int64, archived bool) (int64, error) {
	return s.repo.SetArchived(ctx, ids, archived)
}

func (s *CloudDownloadService) attachImportSummaries(ctx context.Context, tasks []models.CloudDownloadTask) {
	if s.importSummaries == nil || len(tasks) == 0 {
		return
	}
	ids := make([]int64, 0, len(tasks))
	for _, task := range tasks {
		ids = append(ids, task.ID)
	}
	summaries, err := s.importSummaries.ListSummariesByTaskIDs(ctx, ids)
	if err != nil {
		s.logWarn("load cloud download import summaries failed", "error", err)
		return
	}
	for index := range tasks {
		if summary, ok := summaries[tasks[index].ID]; ok {
			tasks[index].Import = &summary
		}
	}
}

func (s *CloudDownloadService) attachDramaImportSummaries(ctx context.Context, tasks []models.CloudDownloadTask) {
	if s.dramaImportSummaries == nil || len(tasks) == 0 {
		return
	}
	ids := make([]int64, 0, len(tasks))
	for _, task := range tasks {
		ids = append(ids, task.ID)
	}
	summaries, err := s.dramaImportSummaries.ListDramaImportSummariesByTaskIDs(ctx, ids)
	if err != nil {
		s.logWarn("load drama import summaries failed", "error", err)
		return
	}
	for index := range tasks {
		if summary, ok := summaries[tasks[index].ID]; ok {
			tasks[index].DramaImport = &summary
		}
	}
}

func (s *CloudDownloadService) attachFileDeletionSummaries(ctx context.Context, tasks []models.CloudDownloadTask) {
	if s.fileDeletions == nil || len(tasks) == 0 {
		return
	}
	ids := make([]int64, 0, len(tasks))
	for _, task := range tasks {
		ids = append(ids, task.ID)
	}
	summaries, err := s.fileDeletions.ListSummariesByTaskIDs(ctx, ids)
	if err != nil {
		s.logWarn("load cloud download file deletion summaries failed", "error", err)
		return
	}
	for index := range tasks {
		if summary, ok := summaries[tasks[index].ID]; ok {
			tasks[index].FileDeletion = &summary
		}
	}
}

// StatusByHashes returns the compact status map for the forum list.
func (s *CloudDownloadService) StatusByHashes(ctx context.Context, hashes []string) (map[string]models.CloudDownloadStatus, error) {
	return s.repo.StatusByHashes(ctx, hashes)
}

// BrowserState reports whether the browser is reachable and logged in.
func (s *CloudDownloadService) BrowserState(ctx context.Context) cloud.State {
	if s.client == nil {
		return cloud.State{}
	}
	return s.client.Inspect(ctx)
}

// Reconcile re-enqueues every non-terminal task. asynq task-ID uniqueness
// makes this safe to run while another worker is processing the same row.
func (s *CloudDownloadService) Reconcile(ctx context.Context) error {
	tasks, err := s.repo.ListUnfinished(ctx, 500)
	if err != nil {
		return err
	}
	if len(tasks) == 0 {
		return nil
	}
	staleBefore := time.Now().Add(-cloudDownloadStaleAfter)
	enqueued := 0
	recovered := 0
	for _, task := range tasks {
		if s.watchingBrowserFile(task.ID) {
			continue
		}
		enqueueTask := task
		switch task.Status {
		case models.CloudDownloadSubmitting, models.CloudDownloadQueued,
			models.CloudDownloadReady, models.CloudDownloadDownloading:
			if !task.UpdatedAt.IsZero() && task.UpdatedAt.Before(staleBefore) {
				retryCount, ok, recoverErr := s.repo.RequeueStale(ctx, task.ID, staleBefore)
				if recoverErr != nil {
					s.logWarn("reconcile cloud download: stale recovery failed", "task_id", task.ID, "error", recoverErr)
					continue
				}
				if !ok {
					// Another reconciler or the worker itself refreshed the row
					// between our read and the conditional update.
					continue
				}
				enqueueTask.Status = models.CloudDownloadPending
				enqueueTask.RetryCount = retryCount
				recovered++
				s.logWarn("reconcile cloud download: recovered stale task",
					"task_id", task.ID, "previous_status", task.Status,
					"stale_for", time.Since(task.UpdatedAt).Round(time.Second), "retry_count", retryCount)
			}
		}
		if err := s.enqueuer.EnqueueCloudDownload(enqueueTask.ID, enqueueTask.RetryCount); err != nil {
			s.logWarn("reconcile cloud download: enqueue failed", "task_id", enqueueTask.ID, "error", err)
			continue
		}
		enqueued++
	}
	s.logInfo("cloud download reconciled", "unfinished", len(tasks), "recovered", recovered, "enqueued", enqueued)
	return nil
}

// RunReconciler runs one reconciliation immediately and then periodically
// until ctx is canceled. It is started by the worker process.
func (s *CloudDownloadService) RunReconciler(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 2 * time.Minute
	}
	s.reconcileOnce(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.reconcileOnce(ctx)
		}
	}
}

func (s *CloudDownloadService) reconcileOnce(ctx context.Context) {
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := s.Reconcile(runCtx); err != nil {
		s.logWarn("reconcile cloud download failed", "error", err)
	}
	s.reconcileBatchIngest(runCtx)
}

// MarkFailed records a terminal failure after asynq exhausted its retries.
func (s *CloudDownloadService) MarkFailed(ctx context.Context, id int64, message string) error {
	task, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if task.Source == models.CloudDownloadSourceLTX || models.CloudDownloadTerminal(task.Status) || task.Status == models.CloudDownloadBlocked {
		return nil
	}
	return s.fail(ctx, id, truncateMessage(message, 800))
}

// Process advances one task. It is idempotent: every step tolerates the task
// having already been submitted, finished or downloaded before a restart.
func (s *CloudDownloadService) Process(ctx context.Context, id int64) error {
	if s.watchingBrowserFile(id) {
		return nil
	}
	task, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // stale queue job for a deleted task
		}
		return err
	}
	if task.Source == models.CloudDownloadSourceLTX || models.CloudDownloadTerminal(task.Status) || task.Status == models.CloudDownloadBlocked {
		// blocked needs an explicit user retry, which resets the row to pending.
		return nil
	}
	// 原生下载不必等待播放结束。云端入库和旧续传保留原策略。
	requestCtx := ctx
	if !task.CloudOnly && task.MagnetState == "" && task.GuardTransfer == nil {
		requestCtx = cloudguard.ForBrowserDownload(ctx)
	}
	if !s.downloadAllowed(requestCtx, task) {
		return nil // 保留非终态，等待协调器重投。
	}
	// Refresh updated_at while this worker owns the task. The reconciler uses
	// that lease to distinguish a live long wait from an abandoned queue job.
	stopHeartbeat := s.startHeartbeat(ctx, id)
	defer stopHeartbeat()
	s.logInfo("cloud download processing", "task_id", id, "status", task.Status, "retry_count", task.RetryCount)
	if s.ensureSession == nil {
		return s.fail(ctx, id, "云下载浏览器客户端未配置")
	}

	session, state, err := s.ensureSession(requestCtx)
	if err != nil {
		return s.handleSessionError(ctx, id, err)
	}
	defer session.Close()

	// 复投、重试和重新下载同样走文件身份，绝不把网盘文件当作外部链接提交。
	if task.Protocol == models.CloudProtocolDrive {
		return s.downloadDriveFile(requestCtx, task, session, state.UserID)
	}
	if task.Target.ID != "" && task.Target.Account != state.UserID {
		return s.fail(ctx, id, "115 保存目录所属账号与当前账号不一致，请切回原账号后重试")
	}
	// submitting means an earlier attempt was interrupted somewhere between
	// SetStatus and the 115 response. A retried pending row can also still be
	// present on 115 after a manual retry. Ask 115 first: if the task is
	// already there (finished included), continue with waiting; otherwise
	// submit. A fresh pending row skips the lookup and relies on 10008.
	var existing *cloud.Task
	submitNeeded := task.Status == models.CloudDownloadPending
	if task.Status == models.CloudDownloadSubmitting ||
		(task.Status == models.CloudDownloadPending && task.RetryCount > 0) {
		existing, err = session.FindTask(ctx, task.InfoHash)
		if err != nil {
			return err // transient: retry the lookup on the next attempt
		}
		submitNeeded = existing == nil || cloudTaskUnusable(existing)
	}
	if submitNeeded {
		// A local transfer can outlive the 115 task. Only trust an exact
		// name and byte count when the server no longer has the metadata.
		if task.DownloadTriggeredAt != nil && task.DeclaredName != "" && task.DeclaredSize != nil && *task.DeclaredSize > 0 && task.LocalPath == "" {
			target := localDownloadTarget{name: local115Name(task.DeclaredName, task.ID), size: task.DeclaredSize, strictSize: true, exactName: true}
			if _, _, found := findDownloadedFile(s.downloadDir, target.name, "", target.size); found {
				return s.finishLocalDownload(ctx, id, target, nil)
			}
		}
		quota, quotaErr := session.Quota(ctx)
		if quotaErr == nil && quota.Known && quota.SurplusKnown && quota.Surplus <= 0 {
			return s.block(ctx, id, models.CloudBlockedQuotaExhausted, "115 云下载配额已用尽")
		}
		if s.client != nil && !s.client.Guard.Allowed(requestCtx) {
			return nil
		}
		if cloudTaskUnusable(existing) {
			// 115 keeps failed tasks forever and add_task_urls returns 10008
			// for them. A retry must delete the failed task first, otherwise
			// every retry only observes the same failed task again.
			s.logWarn("delete failed 115 task before resubmit", "task_id", id, "cloud_status", existing.Status)
			if err := session.DeleteTaskByHash(ctx, task.InfoHash); err != nil {
				return err
			}
		}
		if err := s.repo.SetStatus(ctx, id, models.CloudDownloadSubmitting, "", ""); err != nil {
			return err
		}
		dirID := task.Target.ID
		if dirID == "" {
			dirID, err = session.TargetDirID(ctx)
		}
		if err != nil {
			return err // transient; the next attempt re-submits
		}
		result, err := session.SubmitURLs(ctx, []string{task.SourceURL}, dirID)
		if err != nil {
			return err // transient: CDP/network; the next attempt re-submits
		}
		if result.ErrCode == cloud.ErrCodeTaskExists {
			existing, findErr := session.FindTask(ctx, task.InfoHash)
			if findErr != nil {
				return findErr
			}
			if cloudTaskUnusable(existing) {
				s.logWarn("delete failed 115 task returned by duplicate submit", "task_id", id, "cloud_status", existing.Status)
				if err := session.DeleteTaskByHash(ctx, task.InfoHash); err != nil {
					return err
				}
				result, err = session.SubmitURLs(ctx, []string{task.SourceURL}, dirID)
				if err != nil {
					return err
				}
			}
		}
		if !result.State && result.ErrCode != cloud.ErrCodeTaskExists {
			return s.fail(ctx, id, fmt.Sprintf("115 \u62d2\u7edd\u63d0\u4ea4\uff08errcode %d\uff09: %s", result.ErrCode, result.ErrorMsg))
		}
		if err := s.repo.SetStatus(ctx, id, models.CloudDownloadQueued, "", ""); err != nil {
			return err
		}
	}

	cloudTask := existing
	if submitNeeded || cloudTask == nil || !cloudTask.Finished() || cloudTask.PickCode == "" {
		cloudTask, err = session.WaitForTask(requestCtx, task.InfoHash, s.pollInterval, func(progress cloud.Task) {
			if progress.Percent > 0 {
				_ = s.repo.SetProgress(ctx, id, progress.Percent, progress.StatusText)
			}
		})
	}
	if err != nil {
		if ctx.Err() != nil {
			return s.block(ctx, id, models.CloudBlockedNeedsAttention, "等待 115 云下载超时")
		}
		if cloudTaskUnusable(cloudTask) {
			return s.fail(ctx, id, fmt.Sprintf("115 \u4e91\u7aef\u79bb\u7ebf\u4e0b\u8f7d\u5931\u8d25\uff08%s\uff09\uff1a\u6e90\u6587\u4ef6\u65e0\u53ef\u7528\u8282\u70b9\u6216\u5df2\u88ab\u5220\u9664\uff0c\u8bf7\u66f4\u6362\u8d44\u6e90", cloudTask.StatusText))
		}
		// A failed read is inconclusive. Let the queue retry the lookup.
		return fmt.Errorf("查询 115 云下载进度失败: %w", err)
	}
	if task.DriveMagnet() || task.MagnetState != "" {
		if cloudTask == nil || !cloudTask.Finished() || state.UserID == "" || cloudTaskUnusable(cloudTask) {
			return s.fail(ctx, id, "无法确认 115 账号或下载结果，请检查任务后重试")
		}
		// 目录可能没有提取码。只有实际单文件才允许作为直接播放源。
		result := models.CloudDownloadTask{
			DeclaredName: cloudTask.Name, CloudUserID: state.UserID, CloudFileCategory: cloudTask.FileCategory,
			CloudFileID: cloudTask.DeleteFileID, CloudParentID: cloudTask.WPPathID, PickCode: cloudTask.PickCode,
		}
		if cloudTask.Size > 0 {
			result.DeclaredSize = &cloudTask.Size
		}
		// file_id 也可能指向公共保存目录。自动扫描不得在无法识别父目录时使用此回退。
		parentKnown := cloud.ValidFolderID(cloudTask.WPPathID) || task.Target.ID != ""
		if cloudTask.FileCategory != 1 && result.CloudFileID == "" && cloudTask.FileID != cloudTask.WPPathID && (task.MagnetState == "" || parentKnown) {
			result.CloudFileID = cloudTask.FileID
		}
		return s.repo.CompleteMagnet(ctx, id, result)
	}
	if cloudTask == nil || cloudTask.PickCode == "" {
		return errors.New("115 未返回 pick_code")
	}
	s.logInfo("115 cloud task finished", "task_id", id, "cloud_status", cloudTask.Status)
	if err := s.repo.SetReady(ctx, id, cloudTask.PickCode, cloudTask.DeleteFileID, cloudTask.WPPathID, state.UserID, cloudTask.FileCategory); err != nil {
		return err
	}

	name := cloudTask.Name
	if name == "" {
		name = task.DeclaredName
	}
	// When restoring a deleted duplicate, request its recorded basename instead
	// of adopting a different task's original file in the shared directory.
	if task.LocalPath != "" {
		name = filepath.Base(task.LocalPath)
		if clean := stripBrowserDownloadSuffix(name); clean != "" {
			name = clean
		}
	}
	if name == "" {
		return s.fail(ctx, id, "115 未返回文件名")
	}
	if task.CloudOnly {
		file := cloud.DriveFile{ID: cloudTask.DeleteFileID, Account: state.UserID, Pick: cloudTask.PickCode, Name: name, Size: cloudTask.Size}
		if cloudTask.FileCategory != 1 || !file.Valid() {
			return s.fail(ctx, id, "云端入库只支持可识别的单个视频，请从网盘重新选择")
		}
		importer, ok := s.batchRepo.(interface {
			FinishCloud(context.Context, models.CloudDownloadTask, cloud.DriveFile) error
		})
		if !ok {
			return s.fail(ctx, id, "未配置云端入库服务")
		}
		if err := importer.FinishCloud(ctx, task, file); err != nil {
			if errors.Is(err, repository.ErrPreIngestSourceExists) {
				return s.fail(ctx, id, err.Error())
			}
			return s.fail(ctx, id, "云端入库失败，请检查文件、类型和关联资料后重试")
		}
		return nil
	}
	task.CloudFileID, task.CloudUserID = cloudTask.DeleteFileID, state.UserID
	name = local115Name(name, task.ID)
	target := localDownloadTarget{
		name:       name,
		size:       expectedDownloadSize(cloudTask, task.DeclaredSize),
		strictSize: cloudTask.Size > 0,
		exactName:  task.LocalPath != "",
	}
	return s.downloadToLocal(requestCtx, task, session, cloudTask.PickCode, target)
}

func (s *CloudDownloadService) downloadAllowed(ctx context.Context, task models.CloudDownloadTask) bool {
	if s.client == nil || s.client.Guard == nil {
		return task.GuardTransfer == nil
	}
	if task.GuardTransfer == nil {
		return s.client.Guard.Allowed(ctx)
	}
	g, err := s.client.Guard.State(ctx)
	return err == nil && g.Reason == "" && (!g.Config.Enabled || g.Used+g.Reserved < int64(g.Config.DailyGB)*1e9)
}

func (s *CloudDownloadService) downloadToLocal(ctx context.Context, task models.CloudDownloadTask, session cloudSession, pick string, target localDownloadTarget) error {
	id := task.ID
	if !s.downloadAllowed(ctx, task) {
		return nil
	}
	// 仅已有凭据的任务继续写原 .guard 文件，新任务始终使用浏览器原生下载。
	if task.GuardTransfer != nil {
		return s.guardedDownload(ctx, task, pick, target, *task.GuardTransfer)
	}
	claimed, err := s.claimLocalDownload(ctx, task, target)
	if err != nil {
		return err
	}
	if err := s.repo.SetStatus(ctx, id, models.CloudDownloadDownloading, "", ""); err != nil {
		return err
	}
	var triggerErr error
	if claimed {
		// The native bridge may accept the request and lose the CDP response.
		// Let the file start deadline decide before reporting failure.
		triggerErr = session.CreateDownloadTask(ctx, target.name, pick)
		if triggerErr != nil {
			s.logWarn("cloud download trigger response lost", "task_id", id, "error", triggerErr)
		}
	}

	if s.browserFiles != nil {
		s.watchBrowserFile(id, target, triggerErr)
		return nil
	}
	return s.finishLocalDownload(ctx, id, target, triggerErr)
}

func (s *CloudDownloadService) finishLocalDownload(ctx context.Context, id int64, target localDownloadTarget, triggerErr error) error {
	path, err := s.waitForFile(ctx, target)
	if err != nil {
		if errors.Is(err, context.Canceled) && s.browserFiles != nil && s.browserFiles.ctx.Err() != nil {
			// 进程退出不改变浏览器任务状态。下次启动由对账流程接手。
			return nil
		}
		if errors.Is(err, ErrDownloadNotStarted) {
			if triggerErr != nil {
				return s.fail(ctx, id, fmt.Sprintf("触发本地下载失败: %v", triggerErr))
			}
			return s.fail(ctx, id, "本地下载未开始：下载目录中未发现匹配文件，请检查 115 浏览器的传输列表和保存目录")
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return s.block(ctx, id, models.CloudBlockedNeedsAttention, "等待本地文件落盘超时")
		}
		return s.fail(ctx, id, fmt.Sprintf("等待文件落盘失败: %v", err))
	}
	return s.completeDownload(ctx, id, path)
}
func (s *CloudDownloadService) completeDownload(ctx context.Context, id int64, path string) error {
	completeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.repo.SetLocalPath(completeCtx, id, path); err != nil {
		return err
	}
	s.logInfo("cloud download completed", "task_id", id, "local_path", path)
	// Always try: the task may have been attached to a batch after Process read
	// its snapshot. The importer no-ops for tasks without one, and the
	// reconciler repairs anything this attempt loses.
	s.autoImportBatchMember(ctx, id)
	return nil
}

func (s *CloudDownloadService) handleSessionError(ctx context.Context, id int64, err error) error {
	switch {
	case errors.Is(err, cloud.ErrBrowserDown):
		return s.block(ctx, id, models.CloudBlockedBrowserDown, "115 浏览器未运行或调试端口不可达")
	case errors.Is(err, cloud.ErrLoginRequired):
		return s.block(ctx, id, models.CloudBlockedLoginRequired, "115 登录已失效，请在管理端扫码登录")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return s.block(ctx, id, models.CloudBlockedNeedsAttention, "任务超时中断")
	default:
		return err // transient: let the queue retry
	}
}

// setTerminalStatus writes a final state with a context detached from the
// asynq task. On timeout the task context is already canceled, and using it
// here would leave the row stuck in a non-terminal status forever.
func (s *CloudDownloadService) setTerminalStatus(ctx context.Context, id int64, status, reason, message string) error {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return s.repo.SetStatus(writeCtx, id, status, reason, message)
}

func (s *CloudDownloadService) block(ctx context.Context, id int64, reason, message string) error {
	return s.setTerminalStatus(ctx, id, models.CloudDownloadBlocked, reason, message)
}

func (s *CloudDownloadService) fail(ctx context.Context, id int64, message string) error {
	return s.setTerminalStatus(ctx, id, models.CloudDownloadFailed, "", message)
}

func cloudTaskUnusable(task *cloud.Task) bool {
	if task == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(task.Status)) {
	case "failed", "deleted":
		return true
	default:
		return false
	}
}

type localDownloadTarget struct {
	name       string
	size       *int64
	strictSize bool
	exactName  bool
}

// A restored task already knows its local basename. Other numbered copies
// may belong to different tasks even when they have the same size.
func (t localDownloadTarget) duplicateStem() string {
	if t.exactName {
		return ""
	}
	return strings.TrimSuffix(t.name, filepath.Ext(t.name))
}

// claimLocalDownload keeps a recent claim even before a file appears.
// Older jobs may have cleared their claim after losing the bridge response.
// In both cases waitForFile still verifies stability before completion.
func (s *CloudDownloadService) claimLocalDownload(ctx context.Context, task models.CloudDownloadTask, target localDownloadTarget) (bool, error) {
	previous := task.DownloadTriggeredAt
	if previous != nil && time.Since(*previous) < s.downloadStartTimeout() {
		return false, nil
	}
	if previous != nil || task.RetryCount > 0 {
		stem := target.duplicateStem()
		if target.size != nil && *target.size > 0 || previous != nil {
			if _, _, found := findDownloadedFile(s.downloadDir, target.name, stem, target.size); found {
				return false, nil
			}
		}
		// 浏览器里手动暂停的文件可能已长时间没写入，保留本次触发后出现的部分文件。
		since := time.Now().Add(-s.downloadStartTimeout())
		if previous != nil && previous.Before(since) {
			since = *previous
		}
		if (previous != nil || (task.PickCode != "" && task.LocalPath == "")) &&
			downloadFilePresent(s.downloadDir, target.name, stem, since) {
			return false, nil
		}
	}
	// Compare the exact old timestamp in one UPDATE, so two workers cannot
	// both clear a stale claim and send a new request.
	return s.repo.ClaimDownloadTrigger(ctx, task.ID, previous)
}

func (s *CloudDownloadService) downloadStartTimeout() time.Duration {
	if s.fileStartTimeout > 0 {
		return s.fileStartTimeout
	}
	return 5 * time.Minute
}

// waitForFile polls the download directory until a stable, complete file
// appears. The file must keep the same size and mtime for one poll interval so
// a downloader that writes directly to the final name cannot be mistaken for a
// finished file.
func (s *CloudDownloadService) waitForFile(ctx context.Context, target localDownloadTarget) (string, error) {
	if err := os.MkdirAll(s.downloadDir, 0o755); err != nil {
		return "", fmt.Errorf("create download dir: %w", err)
	}
	name, wantSize := target.name, target.size
	stem := target.duplicateStem()
	interval := s.filePollInterval
	if interval <= 0 {
		interval = 5 * time.Second
	}
	waitTimeout := s.fileWaitTimeout
	if waitTimeout <= 0 {
		waitTimeout = 5 * time.Hour
	}
	deadline := time.Now().Add(waitTimeout)
	startDeadline := time.Now().Add(s.downloadStartTimeout())
	mismatchGrace := s.fileSizeMismatchGrace
	if mismatchGrace <= 0 {
		mismatchGrace = cloudDownloadSizeMismatchGrace
	}
	started := false

	type observation struct {
		size    int64
		modTime time.Time
	}
	seen := make(map[string]observation)
	firstSeen := make(map[string]time.Time)

	for {
		if !started && downloadFilePresent(s.downloadDir, name, stem, time.Time{}) {
			started = true
			if s.browserFiles != nil {
				s.browserFiles.started.Add(1)
				defer s.browserFiles.started.Add(-1)
			}
		}
		path, info, ok := findDownloadedFile(s.downloadDir, name, stem, wantSize)
		sizeMatched := ok
		if !ok && !target.strictSize {
			// Old ed2k posts often contain a placeholder size such as 86 bytes.
			// A stable, non-partial local file is still the real download; refusing
			// it forever would monopolize a cloud worker for hours.
			path, info, ok = findDownloadedFile(s.downloadDir, name, stem, nil)
		}
		if ok {
			now := time.Now()
			if _, exists := firstSeen[path]; !exists {
				firstSeen[path] = now
			}
			current := observation{size: info.Size(), modTime: info.ModTime()}
			previous, exists := seen[path]
			seen[path] = current
			stable := exists && previous.size == current.size && previous.modTime.Equal(current.modTime)
			if stable && (sizeMatched || now.Sub(firstSeen[path]) >= mismatchGrace) {
				if !sizeMatched && wantSize != nil && *wantSize > 0 {
					s.logWarn("cloud download local size differs from declared size; accepting stable file",
						"name", name, "expected_size", *wantSize, "actual_size", info.Size())
				}
				finalPath, renameErr := finalizeDownloadedFile(path, info)
				if renameErr != nil {
					s.logWarn("cloud download rename failed", "path", path, "error", renameErr)
				}
				return finalPath, nil
			}
		} else {
			clear(seen)
			clear(firstSeen)
		}
		if !started {
			// 浏览器可能等前面的文件完成才创建下一个文件。空闲后留出完整启动期，仍受总超时约束。
			if s.browserFiles != nil && s.browserFiles.started.Load() > 0 {
				startDeadline = time.Now().Add(s.downloadStartTimeout())
			} else if time.Now().After(startDeadline) {
				return "", ErrDownloadNotStarted
			}
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("timed out waiting for %q in %s", name, s.downloadDir)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(interval):
		}
	}
}

// startHeartbeat refreshes updated_at until the returned stop function is
// called. It is best-effort: a transient DB failure must not fail the download
// itself, because the next beat will retry.
func (s *CloudDownloadService) startHeartbeat(ctx context.Context, id int64) func() {
	interval := s.heartbeatInterval
	if interval <= 0 {
		interval = cloudDownloadHeartbeatInterval
	}
	writeCtx := context.WithoutCancel(ctx)
	stop := make(chan struct{})
	done := make(chan struct{})
	touch := func() {
		beatCtx, cancel := context.WithTimeout(writeCtx, 5*time.Second)
		defer cancel()
		if err := s.repo.Touch(beatCtx, id); err != nil {
			s.logWarn("cloud download heartbeat failed", "task_id", id, "error", err)
		}
	}
	go func() {
		defer close(done)
		touch()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				touch()
			}
		}
	}()
	return func() {
		close(stop)
		<-done
	}
}

// downloadFilePresent reports whether the downloader created any file (final
// or its own partial naming) for the expected name.
func downloadFilePresent(dir, name, stem string, since time.Time) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	extension := filepath.Ext(name)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		baseName := entry.Name()
		if isPartialDownloadName(baseName) {
			if strings.EqualFold(filepath.Ext(baseName), ".cfg") {
				continue
			}
			baseName = strings.TrimSuffix(baseName, filepath.Ext(baseName))
		}
		if stripped := stripBrowserDownloadSuffix(baseName); stripped != "" {
			baseName = stripped
		}
		if downloadNamesEqual(baseName, name) || isDuplicateDownloadName(baseName, stem, extension) {
			info, err := entry.Info()
			if err == nil && info.Mode().IsRegular() && !info.ModTime().Before(since) {
				return true
			}
		}
	}
	return false
}

// browserDownloadSuffix matches 115Browser's own downloader naming:
// "<name>.115chrome_<task>_<seq>". The browser does not always rename the file
// back to <name> after the transfer completes, so the suffix is treated as
// download bookkeeping and stripped before matching.
var browserDownloadSuffix = regexp.MustCompile(`\.115chrome_[0-9]+_[0-9]+$`)

// downloadIllegalNameChars are rewritten by 115 when a cloud file name becomes
// a local file name, so matching has to tolerate that rewrite.
var downloadIllegalNameChars = regexp.MustCompile(`[\\/:*?"<>|]`)

func stripBrowserDownloadSuffix(name string) string {
	stripped := browserDownloadSuffix.ReplaceAllString(name, "")
	if stripped == name || stripped == "" {
		return ""
	}
	return stripped
}

func normalizeDownloadName(name string) string {
	name = downloadIllegalNameChars.ReplaceAllString(strings.TrimSpace(name), "_")
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, name)
}

func stripDownloadNameNoise(name string) string {
	name = downloadIllegalNameChars.ReplaceAllString(name, "")
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, name)
}

func downloadNamesEqual(left, right string) bool {
	if left == right {
		return true
	}
	if normalizeDownloadName(left) == normalizeDownloadName(right) {
		return true
	}
	return stripDownloadNameNoise(left) == stripDownloadNameNoise(right)
}

// 为浏览器的临时后缀和下载记录预留空间，保留扩展名并用任务编号区分同名前缀。
func local115Name(name string, id int64) string {
	const limit = 160
	if len(name) <= limit {
		return name
	}
	ext := filepath.Ext(name)
	if len(ext) > 32 {
		ext = ""
	}
	suffix := fmt.Sprintf("-%d%s", id, ext)
	prefix := name[:limit-len(suffix)]
	for len(prefix) > 0 && !utf8.ValidString(prefix) {
		prefix = prefix[:len(prefix)-1]
	}
	return prefix + suffix
}

// 下载器可能先写文件末尾，逻辑长度达到目标时中间仍有大量未写入区间。
func sparseDownload(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Blocks*512 < info.Size()
}

// findDownloadedFile returns a completed download for the declared name. It
// accepts the exact name, the "<stem> (n).ext" duplicate the native downloader
// creates, and 115Browser's "<name>.115chrome_<task>_<seq>" file. Partial files
// are skipped, and a size mismatch is never accepted when the size is known.
func findDownloadedFile(dir, name, stem string, wantSize *int64) (string, os.FileInfo, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", nil, false
	}
	extension := filepath.Ext(name)
	// 同名的正式文件也可能是之前误改名留下的半成品。
	active := make(map[string]bool)
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".cfg") {
			continue
		}
		temp := strings.TrimSuffix(entry.Name(), ".cfg")
		if base := stripBrowserDownloadSuffix(temp); base != "" {
			if _, err := os.Lstat(filepath.Join(dir, temp)); !os.IsNotExist(err) {
				active[normalizeDownloadName(base)] = true
			}
		}
	}
	var duplicatePath string
	var duplicateInfo os.FileInfo
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		fileName := entry.Name()
		if isPartialDownloadName(fileName) {
			continue
		}
		baseName := fileName
		if stripped := stripBrowserDownloadSuffix(fileName); stripped != "" {
			baseName = stripped
		}
		exact := downloadNamesEqual(baseName, name)
		duplicate := isDuplicateDownloadName(baseName, stem, extension)
		if !exact && !duplicate {
			continue
		}
		if active[normalizeDownloadName(baseName)] {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || sparseDownload(info) {
			continue
		}
		if wantSize != nil && *wantSize > 0 && info.Size() != *wantSize {
			continue
		}
		if exact {
			return filepath.Join(dir, fileName), info, true
		}
		if duplicatePath == "" {
			duplicatePath = filepath.Join(dir, fileName)
			duplicateInfo = info
		}
	}
	if duplicatePath != "" {
		return duplicatePath, duplicateInfo, true
	}
	return "", nil, false
}

var duplicateNumber = regexp.MustCompile(`^\([0-9]+\)$`)

func isDuplicateDownloadName(fileName, stem, extension string) bool {
	if stem == "" {
		return false
	}
	normalized := normalizeDownloadName(fileName)
	prefix := normalizeDownloadName(stem)
	ext := filepath.Ext(normalized)
	base := strings.TrimSuffix(normalized, ext)
	if !strings.HasPrefix(base, prefix) || !duplicateNumber.MatchString(base[len(prefix):]) {
		return false
	}
	return strings.EqualFold(ext, normalizeDownloadName(extension))
}

// finalizeDownloadedFile renames a 115Browser download to its clean name once
// its size and mtime are stable. An existing regular file with the same size is
// preferred; otherwise the original path is kept and the rename error returned.
func finalizeDownloadedFile(path string, info os.FileInfo) (string, error) {
	cleanName := stripBrowserDownloadSuffix(filepath.Base(path))
	if cleanName == "" {
		return path, nil
	}
	target := filepath.Join(filepath.Dir(path), cleanName)
	if existing, err := os.Stat(target); err == nil {
		if existing.Mode().IsRegular() && info != nil && existing.Size() == info.Size() && !sparseDownload(existing) {
			return target, nil
		}
		return path, fmt.Errorf("target %q already exists", cleanName)
	}
	if err := os.Rename(path, target); err != nil {
		return path, err
	}
	return target, nil
}

func isPartialDownloadName(name string) bool {
	lower := strings.ToLower(name)
	for _, suffix := range []string{".crdownload", ".download", ".part", ".tmp", ".aria2", ".!qb", ".bc!", ".cfg"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

// expectedDownloadSize prefers the size 115 reports for the actual task and
// falls back to the size embedded in the link when 115 does not report it.
func expectedDownloadSize(task *cloud.Task, declared *int64) *int64 {
	if task != nil && task.Size > 0 {
		size := task.Size
		return &size
	}
	return declared
}

// loginQRProbe is the state of the 115 login QR panel on the attached page.
type loginQRProbe struct {
	State     string  `json:"state"`
	Image     string  `json:"image"`
	DataImage bool    `json:"data_image"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Width     float64 `json:"width"`
	Height    float64 `json:"height"`
}

const (
	// cloudLoginPageURL is the 115 page that renders the scan-to-login QR. The
	// old /login route now answers 404, so the plain home page is the canonical
	// login entry (and 115Browser opens it by default when launched).
	cloudLoginPageURL = "https://115.com/"

	// loginQRProbeExpr reports whether the QR panel is ready, expired, or
	// absent. The QR lives under .qrcode-login .pic img on the 115 home page;
	// 115 keeps the stale bitmap visible after expiry, so an expired panel must
	// be refreshed before its image is returned.
	loginQRProbeExpr = `(() => {
	const box = document.querySelector('.qrcode-login') || document.querySelector('.login-qrcode');
	if (!box) return {state: 'missing'};
	if (!box.getClientRects().length) return {state: 'missing'};
	const text = (box.innerText || '').replace(/\s+/g, '');
	const refresh = box.querySelector('a.ql-refresh');
	const refreshStyle = refresh ? window.getComputedStyle(refresh) : null;
	const refreshVisible = !!refreshStyle && refreshStyle.display !== 'none' && refreshStyle.visibility !== 'hidden';
	const img = box.querySelector('.pic img') || box.querySelector('img#js_login_qrcode_img') || box.querySelector('img');
	const rect = img ? img.getBoundingClientRect() : null;
	const src = img && img.src ? img.src : '';
	const ready = !!img && img.complete && (img.naturalWidth || 0) >= 100 && (img.naturalHeight || 0) >= 100;
	const expired = text.indexOf('二维码失效') >= 0 || text.indexOf('请点击刷新') >= 0 || text.indexOf('网络异常') >= 0;
	return {
		state: expired || refreshVisible ? 'expired' : (ready ? 'ok' : 'waiting'),
		image: src,
		data_image: src.indexOf('data:image') === 0,
		x: rect ? rect.x + window.scrollX : 0,
		y: rect ? rect.y + window.scrollY : 0,
		width: rect ? rect.width : 0,
		height: rect ? rect.height : 0
	};
})()`

	// loginQRRefreshExpr clicks the "请点击刷新" link 115 renders over an
	// expired QR code.
	loginQRRefreshExpr = `(() => {
	const box = document.querySelector('.qrcode-login') || document.querySelector('.login-qrcode');
	if (!box) return false;
	const refresh = box.querySelector('a.ql-refresh');
	if (refresh) { refresh.click(); return true; }
	const nodes = Array.from(box.querySelectorAll('a, button'));
	const hit = nodes.find(function (node) { return /刷新/.test(node.innerText || ''); });
	if (hit) { hit.click(); return true; }
	return false;
})()`
)

// LoginQR reuses the 115 tab the browser already has open and returns a data
// URL for its login QR code. 115Browser always opens https://115.com/ as its
// default page, and that page renders the QR under .qrcode-login .pic img, so a
// dedicated /login tab is neither needed nor valid. The QR is refreshed in place
// when 115 shows the "二维码失效" overlay instead of reloading the tab.
func (s *CloudDownloadService) LoginQR(ctx context.Context) (string, error) {
	if s.client == nil {
		return "", fmt.Errorf("cloud: browser client is not configured")
	}
	tab, err := s.loginTarget(ctx)
	if err != nil {
		return "", err
	}
	session, err := s.client.Browser.Attach(ctx, tab)
	if err != nil {
		return "", err
	}
	defer session.Close()

	deadline := time.Now().Add(20 * time.Second)
	start := time.Now()
	navigatedHome := false
	var last loginQRProbe
	lastRefresh := time.Time{}
	pendingSrc := ""
	pendingAt := time.Time{}
	for {
		var probe loginQRProbe
		if evalErr := session.Evaluate(ctx, loginQRProbeExpr, &probe); evalErr == nil {
			last = probe
			switch probe.State {
			case "ok":
				// Right after a refresh click 115 may briefly hide the overlay
				// while still showing the old bitmap. Do not return it until the
				// QR image actually changes.
				if pendingSrc != "" && probe.Image == pendingSrc {
					if time.Since(pendingAt) < 10*time.Second {
						break
					}
					pendingSrc = ""
				}
				if probe.DataImage && strings.HasPrefix(probe.Image, "data:image") {
					return probe.Image, nil
				}
				if image := screenshotLoginQR(ctx, session, probe); image != "" {
					return image, nil
				}
			case "expired":
				// Throttle refresh clicks so a slow login worker is not spammed.
				if time.Since(lastRefresh) >= 3*time.Second {
					lastRefresh = time.Now()
					pendingSrc = probe.Image
					pendingAt = lastRefresh
					_ = session.Evaluate(ctx, loginQRRefreshExpr, nil)
				}
			case "missing":
				// The reused tab may be on the pan/storage view. Navigate the
				// same tab to the QR page instead of opening another tab.
				if !navigatedHome && time.Since(start) >= 2*time.Second {
					navigatedHome = true
					_ = session.Navigate(ctx, cloudLoginPageURL)
				}
			}
		}
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
	}

	switch last.State {
	case "ok":
		if image := screenshotLoginQR(ctx, session, last); image != "" {
			return image, nil
		}
		return "", fmt.Errorf("115 登录二维码读取失败，请稍后重试")
	case "expired":
		return "", fmt.Errorf("115 登录二维码已失效且刷新失败，请稍后重试")
	case "waiting":
		return "", fmt.Errorf("115 登录二维码未就绪，请稍后重试")
	default:
		return "", fmt.Errorf("115 登录页未找到二维码，请确认 115 浏览器已打开 115.com 且未登录")
	}
}

// screenshotLoginQR crops the QR element out of the page, which covers pages
// that render the code as a remote or blob image instead of a data URL.
func screenshotLoginQR(ctx context.Context, session *cloud.Session, probe loginQRProbe) string {
	if probe.Width < 80 || probe.Height < 80 {
		return ""
	}
	png, err := session.ScreenshotClip(ctx, probe.X, probe.Y, probe.Width, probe.Height, 2)
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}

// loginTarget reuses the unclosable 115.com tab 115Browser keeps open and only
// opens a new tab when the browser has no 115 page at all. The short wait covers
// a browser that is still restoring its default tab right after launch.
func (s *CloudDownloadService) loginTarget(ctx context.Context) (cloud.Target, error) {
	deadline := time.Now().Add(8 * time.Second)
	for {
		targets, err := s.client.Browser.Targets(ctx)
		if err != nil {
			return cloud.Target{}, err
		}
		if tab, ok := preferredLoginTarget(targets); ok {
			return tab, nil
		}
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return cloud.Target{}, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	return s.client.Browser.OpenTab(ctx, cloudLoginPageURL)
}

func preferredLoginTarget(targets []cloud.Target) (cloud.Target, bool) {
	var best cloud.Target
	bestScore := 0
	for _, target := range targets {
		if target.Type != "page" {
			continue
		}
		if score := loginPageScore(target.URL); score > bestScore {
			best = target
			bestScore = score
		}
	}
	return best, bestScore > 0
}

// loginPageScore ranks 115 tabs. A query-less home page is the default
// 115Browser page and wins; the pan view still works but is ranked lower.
func loginPageScore(raw string) int {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return 0
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "115.com", "www.115.com":
	default:
		return 0
	}
	if parsed.Path == "/login" {
		// The current 115 site answers /login with 404, so it cannot show a QR.
		return 0
	}
	if parsed.Path == "" || parsed.Path == "/" {
		if strings.TrimSpace(parsed.RawQuery) == "" {
			return 3
		}
		return 2
	}
	if strings.EqualFold(parsed.Query().Get("ac"), "login") {
		return 2
	}
	return 1
}

func (s *CloudDownloadService) logInfo(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Info(msg, args...)
	}
}

func (s *CloudDownloadService) logWarn(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Warn(msg, args...)
	}
}

func truncateMessage(message string, maxRunes int) string {
	runes := []rune(message)
	if len(runes) <= maxRunes {
		return message
	}
	return string(runes[:maxRunes]) + "…"
}

// liveCloudSession adapts the CDP session to the cloudSession interface.
type liveCloudSession struct {
	session *cloud.Session
}

func (l liveCloudSession) Close() { l.session.Close() }

func (l liveCloudSession) FindUniqueTask(ctx context.Context, infoHash string) (*cloud.Task, error) {
	return cloud.FindUniqueTaskDeep(ctx, l.session, infoHash, 1)
}

func (l liveCloudSession) DeleteTaskByHash(ctx context.Context, infoHash string) error {
	return cloud.DeleteTaskByHash(ctx, l.session, infoHash)
}

func (l liveCloudSession) Quota(ctx context.Context) (cloud.Quota, error) {
	return cloud.QuotaInfo(ctx, l.session)
}

func (l liveCloudSession) TargetDirID(ctx context.Context) (string, error) {
	return cloud.TargetDirID(ctx, l.session)
}

func (l liveCloudSession) SubmitURLs(ctx context.Context, links []string, wpPathID string) (cloud.SubmitResult, error) {
	return cloud.SubmitURLs(ctx, l.session, links, wpPathID)
}

func (l liveCloudSession) FindTask(ctx context.Context, infoHash string) (*cloud.Task, error) {
	return cloud.FindTask(ctx, l.session, infoHash)
}

func (l liveCloudSession) WaitForTask(ctx context.Context, infoHash string, interval time.Duration, onProgress func(cloud.Task)) (*cloud.Task, error) {
	return cloud.WaitForTask(ctx, l.session, infoHash, interval, onProgress)
}

func (l liveCloudSession) CheckDriveFile(ctx context.Context, file *cloud.DriveFile) error {
	return l.session.CheckDriveFile(ctx, file)
}

func (l liveCloudSession) CreateDownloadTask(ctx context.Context, name, pickCode string) error {
	return cloud.CreateDownloadTask(ctx, l.session, name, pickCode)
}
