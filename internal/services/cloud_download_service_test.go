package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

type fakeCloudRepo struct {
	forumLinks        []string
	task              models.CloudDownloadTask
	getErr            error
	createErr         error
	createCreated     bool
	lastCreate        models.CloudDownloadTask
	statuses          []string
	reasons           []string
	messages          []string
	progress          []float64
	readyPickCodes    []string
	localPaths        []string
	bumpRetryCalls    int
	bumpRetryDenied   bool
	triggerClaims     int
	triggerClaimed    bool
	triggerHook       func()
	unfinished        []models.CloudDownloadTask
	statusByHash      map[string]models.CloudDownloadStatus
	statusErr         error
	nextCreatedID     int64
	listTasks         []models.CloudDownloadTask
	touchCalls        int
	requeueStaleCalls int
	requeueStaleRetry int
	requeueStaleOK    bool
	setStatusHook     func(ctx context.Context, status string) error
}

type fakeCloudImportSummaryRepo struct {
	summaries map[int64]models.CloudDownloadImportSummary
	err       error
	gotIDs    []int64
}

func (f *fakeCloudImportSummaryRepo) ListSummariesByTaskIDs(_ context.Context, taskIDs []int64) (map[int64]models.CloudDownloadImportSummary, error) {
	f.gotIDs = append([]int64(nil), taskIDs...)
	return f.summaries, f.err
}

func (f *fakeCloudRepo) CreateOrGet(_ context.Context, task models.CloudDownloadTask) (models.CloudDownloadTask, bool, error) {
	if f.createErr != nil {
		return models.CloudDownloadTask{}, false, f.createErr
	}
	f.lastCreate = task
	if f.createCreated {
		if f.nextCreatedID > 0 {
			task.ID = f.nextCreatedID
		}
		f.task = task
		return task, true, nil
	}
	return f.task, false, nil
}

func (f *fakeCloudRepo) GetByID(_ context.Context, _ int64) (models.CloudDownloadTask, error) {
	if f.getErr != nil {
		return models.CloudDownloadTask{}, f.getErr
	}
	return f.task, nil
}

func (f *fakeCloudRepo) SetArchived(context.Context, []int64, bool) (int64, error) {
	return 0, nil
}

func (f *fakeCloudRepo) List(context.Context, models.CloudDownloadFilter, int, int) ([]models.CloudDownloadTask, int, error) {
	return f.listTasks, len(f.listTasks), nil
}

func (f *fakeCloudRepo) ForumED2KLinks(context.Context, uuid.UUID) ([]string, error) {
	return f.forumLinks, nil
}

func (f *fakeCloudRepo) StatusByHashes(_ context.Context, _ []string) (map[string]models.CloudDownloadStatus, error) {
	if f.statusErr != nil {
		return nil, f.statusErr
	}
	if f.statusByHash == nil {
		return map[string]models.CloudDownloadStatus{}, nil
	}
	return f.statusByHash, nil
}

func (f *fakeCloudRepo) SetStatus(ctx context.Context, _ int64, status, reason, message string) error {
	if f.setStatusHook != nil {
		if err := f.setStatusHook(ctx, status); err != nil {
			return err
		}
	}
	f.statuses = append(f.statuses, status)
	f.reasons = append(f.reasons, reason)
	f.messages = append(f.messages, message)
	f.task.Status = status
	f.task.BlockedReason = reason
	f.task.ErrorMessage = message
	return nil
}

func (f *fakeCloudRepo) SetProgress(_ context.Context, _ int64, percent float64, status string) error {
	f.progress = append(f.progress, percent)
	f.task.ProgressPercent = &percent
	f.task.CloudStatus = status
	return nil
}

func (f *fakeCloudRepo) SetReady(_ context.Context, _ int64, pickCode, cloudFileID, cloudParentID, cloudUserID string, cloudFileCategory int) error {
	f.readyPickCodes = append(f.readyPickCodes, pickCode)
	f.task.PickCode = pickCode
	f.task.CloudFileID = cloudFileID
	f.task.CloudParentID = cloudParentID
	f.task.CloudUserID = cloudUserID
	f.task.CloudFileCategory = cloudFileCategory
	f.task.Status = models.CloudDownloadReady
	return nil
}

func (f *fakeCloudRepo) SetLocalPath(_ context.Context, _ int64, localPath string) error {
	f.localPaths = append(f.localPaths, localPath)
	f.task.LocalFileDeletedAt = nil
	f.task.LocalFileDeletedBy = nil
	f.task.LocalPath = localPath
	f.task.Status = models.CloudDownloadCompleted
	return nil
}

func (f *fakeCloudRepo) BumpRetry(_ context.Context, _ int64) (bool, error) {
	f.bumpRetryCalls++
	if f.bumpRetryDenied {
		// Simulate another request having already moved the row to pending.
		f.task.Status = models.CloudDownloadPending
		return false, nil
	}
	f.task.RetryCount++
	f.task.Status = models.CloudDownloadPending
	f.task.BlockedReason = ""
	f.task.ErrorMessage = ""
	f.task.FinishedAt = nil
	return true, nil
}

func (f *fakeCloudRepo) ReopenDownload(ctx context.Context, id int64, retryCount int) (bool, error) {
	if f.task.Status != models.CloudDownloadCompleted || f.task.RetryCount != retryCount {
		return false, nil
	}
	f.task.DownloadTriggeredAt = nil
	return f.BumpRetry(ctx, id)
}

func (f *fakeCloudRepo) ClaimDownloadTrigger(_ context.Context, _ int64, previous *time.Time) (bool, error) {
	f.triggerClaims++
	if !f.triggerClaimed || previous != f.task.DownloadTriggeredAt {
		return false, nil
	}
	now := time.Now()
	f.task.DownloadTriggeredAt = &now
	return true, nil
}

func (f *fakeCloudRepo) Touch(_ context.Context, _ int64) error {
	f.touchCalls++
	return nil
}

func (f *fakeCloudRepo) RequeueStale(_ context.Context, _ int64, _ time.Time) (int, bool, error) {
	f.requeueStaleCalls++
	if !f.requeueStaleOK {
		return 0, false, nil
	}
	f.task.Status = models.CloudDownloadPending
	f.task.RetryCount = f.requeueStaleRetry
	return f.requeueStaleRetry, true, nil
}

func (f *fakeCloudRepo) ListUnfinished(_ context.Context, _ int) ([]models.CloudDownloadTask, error) {
	return f.unfinished, nil
}

type fakeCloudSession struct {
	quota         cloud.Quota
	quotaErr      error
	submittedDir  string
	dirID         string
	dirErr        error
	submitResult  cloud.SubmitResult
	submitErr     error
	submitted     int
	deleteCalls   int
	submitResults []cloud.SubmitResult
	findTask      *cloud.Task
	findErr       error
	finds         int
	waitTask      *cloud.Task
	waitErr       error
	cancelOnWait  context.CancelFunc
	triggerErr    error
	triggered     int
	triggeredName string
	triggerHook   func()
}

func (f *fakeCloudSession) Close() {}

func (f *fakeCloudSession) Quota(_ context.Context) (cloud.Quota, error) {
	return f.quota, f.quotaErr
}

func (f *fakeCloudSession) TargetDirID(_ context.Context) (string, error) {
	return f.dirID, f.dirErr
}

func (f *fakeCloudSession) SubmitURLs(_ context.Context, _ []string, dir string) (cloud.SubmitResult, error) {
	f.submittedDir = dir
	f.submitted++
	if len(f.submitResults) > 0 {
		result := f.submitResults[0]
		f.submitResults = f.submitResults[1:]
		return result, f.submitErr
	}
	return f.submitResult, f.submitErr
}

func (f *fakeCloudSession) FindTask(_ context.Context, _ string) (*cloud.Task, error) {
	f.finds++
	return f.findTask, f.findErr
}

func (f *fakeCloudSession) WaitForTask(_ context.Context, _ string, _ time.Duration, _ func(cloud.Task)) (*cloud.Task, error) {
	if f.cancelOnWait != nil {
		f.cancelOnWait()
	}
	return f.waitTask, f.waitErr
}

func (f *fakeCloudSession) CreateDownloadTask(_ context.Context, name, _ string) error {
	f.triggered++
	f.triggeredName = name
	if f.triggerHook != nil {
		f.triggerHook()
	}
	return f.triggerErr
}

func (f *fakeCloudSession) FindUniqueTask(_ context.Context, _ string) (*cloud.Task, error) {
	return f.findTask, f.findErr
}

func (f *fakeCloudSession) DeleteTaskByHash(_ context.Context, _ string) error {
	f.deleteCalls++

	return nil
}

type fakeCloudEnqueuer struct {
	ids    []int64
	retrys []int
	err    error
}

func (f *fakeCloudEnqueuer) EnqueueCloudDownload(taskID int64, retryCount int) error {
	f.ids = append(f.ids, taskID)
	f.retrys = append(f.retrys, retryCount)
	return f.err
}

func newCloudTestService(repo *fakeCloudRepo, session *fakeCloudSession, enq *fakeCloudEnqueuer, dir string) *CloudDownloadService {
	return &CloudDownloadService{
		repo:             repo,
		downloadDir:      dir,
		enqueuer:         enq,
		pollInterval:     time.Millisecond,
		filePollInterval: 5 * time.Millisecond,
		fileWaitTimeout:  2 * time.Second,
		ensureSession: func(context.Context) (cloudSession, cloud.State, error) {
			return session, cloud.State{Up: true, LoggedIn: true}, nil
		},
	}
}

func int64Ptr(value int64) *int64 { return &value }

func testED2KLink(name, hash string) string {
	return fmt.Sprintf("ed2k://|file|%s|1|%s|/", name, hash)
}

func writeDownloadFile(t *testing.T, dir, name string, size int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), make([]byte, size), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func TestProcessResubmitsSubmittingTask(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "movie.zip", 5)

	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{
			ID:           1,
			Status:       models.CloudDownloadSubmitting,
			InfoHash:     "0123456789abcdef0123456789abcdef",
			SourceURL:    "ed2k://|file|movie.zip|5|0123456789abcdef0123456789abcdef|/",
			DeclaredName: "movie.zip",
			DeclaredSize: int64Ptr(5),
		},
		triggerClaimed: true,
	}
	session := &fakeCloudSession{
		quota:        cloud.Quota{Known: true, SurplusKnown: true, Surplus: 10},
		dirID:        "123",
		submitResult: cloud.SubmitResult{State: true},
		waitTask: &cloud.Task{
			InfoHash: "0123456789abcdef0123456789abcdef",
			Name:     "movie.zip",
			Size:     5,
			Status:   "finished",
			PickCode: "pick-code",
			Percent:  100,
		},
	}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, dir)

	if err := svc.Process(context.Background(), 1); err != nil {
		t.Fatalf("Process returned error: %v", err)
	}
	if session.submitted != 1 {
		t.Fatalf("submitted = %d, want 1 (submitting must be re-submitted)", session.submitted)
	}
	if repo.triggerClaims != 1 || session.triggered != 1 {
		t.Fatalf("trigger claims = %d, triggered = %d, want 1/1", repo.triggerClaims, session.triggered)
	}
	if repo.task.Status != models.CloudDownloadCompleted {
		t.Fatalf("status = %q, want completed", repo.task.Status)
	}
	if len(repo.localPaths) != 1 || repo.localPaths[0] != filepath.Join(dir, "movie.zip") {
		t.Fatalf("local paths = %v", repo.localPaths)
	}
}

func TestProcessSkipsSubmitWhenSubmittingTaskExistsOn115(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "movie.zip", 5)
	const hash = "0123456789abcdef0123456789abcdef"

	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{
			ID:           12,
			Status:       models.CloudDownloadSubmitting,
			InfoHash:     hash,
			SourceURL:    "ed2k://|file|movie.zip|5|0123456789abcdef0123456789abcdef|/",
			DeclaredName: "movie.zip",
			DeclaredSize: int64Ptr(5),
		},
		triggerClaimed: true,
	}
	finished := &cloud.Task{
		InfoHash: hash,
		Name:     "movie.zip",
		Size:     5,
		Status:   "finished",
		PickCode: "pick-code",
		Percent:  100,
	}
	session := &fakeCloudSession{
		quota:    cloud.Quota{Known: true, SurplusKnown: true, Surplus: 10},
		findTask: finished,
		waitTask: finished,
	}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, dir)

	if err := svc.Process(context.Background(), 12); err != nil {
		t.Fatalf("Process returned error: %v", err)
	}
	if session.finds != 1 {
		t.Fatalf("FindTask calls = %d, want 1", session.finds)
	}
	if session.submitted != 0 {
		t.Fatalf("submitted = %d, want 0 when 115 already has the task", session.submitted)
	}
	if repo.task.Status != models.CloudDownloadCompleted {
		t.Fatalf("status = %q, want completed", repo.task.Status)
	}
}

func TestProcessSkipsSubmitWhenRetriedPendingTaskExistsOn115(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "movie.zip", 5)
	const hash = "0123456789abcdef0123456789abcdef"

	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{
			ID:           13,
			Status:       models.CloudDownloadPending,
			RetryCount:   1,
			InfoHash:     hash,
			SourceURL:    "ed2k://|file|movie.zip|5|0123456789abcdef0123456789abcdef|/",
			DeclaredName: "movie.zip",
			DeclaredSize: int64Ptr(5),
		},
		triggerClaimed: true,
	}
	finished := &cloud.Task{
		InfoHash: hash,
		Name:     "movie.zip",
		Size:     5,
		Status:   "finished",
		PickCode: "pick-code",
		Percent:  100,
	}
	session := &fakeCloudSession{
		quota:    cloud.Quota{Known: true, SurplusKnown: true, Surplus: 10},
		findTask: finished,
		waitTask: finished,
	}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, dir)

	if err := svc.Process(context.Background(), 13); err != nil {
		t.Fatalf("Process returned error: %v", err)
	}
	if session.finds != 1 {
		t.Fatalf("FindTask calls = %d, want 1", session.finds)
	}
	if session.submitted != 0 {
		t.Fatalf("submitted = %d, want 0 when 115 already has the retried task", session.submitted)
	}
	if repo.task.Status != models.CloudDownloadCompleted {
		t.Fatalf("status = %q, want completed", repo.task.Status)
	}
}

func TestProcessWritesBlockedStatusAfterCanceledWait(t *testing.T) {
	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{
			ID:       2,
			Status:   models.CloudDownloadQueued,
			InfoHash: "0123456789abcdef0123456789abcdef",
		},
		setStatusHook: func(ctx context.Context, _ string) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			return nil
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	session := &fakeCloudSession{
		quota:        cloud.Quota{Known: true, SurplusKnown: true, Surplus: 10},
		waitErr:      context.Canceled,
		cancelOnWait: cancel,
	}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, t.TempDir())

	if err := svc.Process(ctx, 2); err != nil {
		t.Fatalf("Process returned error: %v", err)
	}
	if repo.task.Status != models.CloudDownloadBlocked {
		t.Fatalf("status = %q, want blocked", repo.task.Status)
	}
	if repo.task.BlockedReason != models.CloudBlockedNeedsAttention {
		t.Fatalf("blocked reason = %q", repo.task.BlockedReason)
	}
}

func TestProcessBlocksWhenQuotaIsKnownExhausted(t *testing.T) {
	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{
			ID:        10,
			Status:    models.CloudDownloadPending,
			InfoHash:  "0123456789abcdef0123456789abcdef",
			SourceURL: "ed2k://|file|a.zip|1|0123456789abcdef0123456789abcdef|/",
		},
	}
	session := &fakeCloudSession{quota: cloud.Quota{Known: true, SurplusKnown: true, Surplus: 0}}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, t.TempDir())

	if err := svc.Process(context.Background(), 10); err != nil {
		t.Fatalf("Process returned error: %v", err)
	}
	if repo.task.Status != models.CloudDownloadBlocked || repo.task.BlockedReason != models.CloudBlockedQuotaExhausted {
		t.Fatalf("task = %+v, want blocked quota_exhausted", repo.task)
	}
	if session.submitted != 0 {
		t.Fatalf("submitted = %d, want 0", session.submitted)
	}
}

func TestProcessDoesNotBlockWhenSurplusIsUnknown(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "a.zip", 1)
	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{
			ID:           11,
			Status:       models.CloudDownloadPending,
			InfoHash:     "0123456789abcdef0123456789abcdef",
			SourceURL:    "ed2k://|file|a.zip|1|0123456789abcdef0123456789abcdef|/",
			DeclaredName: "a.zip",
			DeclaredSize: int64Ptr(1),
		},
		triggerClaimed: true,
	}
	session := &fakeCloudSession{
		quota:        cloud.Quota{Known: true, SurplusKnown: false},
		dirID:        "123",
		submitResult: cloud.SubmitResult{State: true},
		waitTask: &cloud.Task{
			InfoHash: "0123456789abcdef0123456789abcdef",
			Name:     "a.zip",
			Size:     1,
			Status:   "finished",
			PickCode: "pick-code",
			Percent:  100,
		},
	}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, dir)

	if err := svc.Process(context.Background(), 11); err != nil {
		t.Fatalf("Process returned error: %v", err)
	}
	if session.submitted != 1 {
		t.Fatalf("submitted = %d, want 1 (unknown surplus must not block)", session.submitted)
	}
	if repo.task.Status != models.CloudDownloadCompleted {
		t.Fatalf("status = %q, want completed", repo.task.Status)
	}
}

func TestProcessSkipsTriggerWhenAlreadyClaimed(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "movie.zip", 5)
	now := time.Now()

	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{
			ID:                  3,
			Status:              models.CloudDownloadDownloading,
			InfoHash:            "0123456789abcdef0123456789abcdef",
			DeclaredName:        "movie.zip",
			DeclaredSize:        int64Ptr(5),
			DownloadTriggeredAt: &now,
		},
		triggerClaimed: false,
	}
	session := &fakeCloudSession{
		quota: cloud.Quota{Known: true, Surplus: 10},
		waitTask: &cloud.Task{
			InfoHash: "0123456789abcdef0123456789abcdef",
			Name:     "movie.zip",
			Size:     5,
			Status:   "finished",
			PickCode: "pick-code",
			Percent:  100,
		},
	}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, dir)

	if err := svc.Process(context.Background(), 3); err != nil {
		t.Fatalf("Process returned error: %v", err)
	}
	if session.triggered != 0 {
		t.Fatalf("triggered = %d, want 0 when the claim is already taken", session.triggered)
	}
	if repo.task.Status != models.CloudDownloadCompleted {
		t.Fatalf("status = %q, want completed", repo.task.Status)
	}
}

func TestProcessReclaimsStaleTriggerWhenDownloadNeverStarted(t *testing.T) {
	dir := t.TempDir()
	oldTrigger := time.Now().Add(-10 * time.Minute)
	handle := "0123456789abcdef0123456789abcdef"
	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{
			ID:                  21,
			Status:              models.CloudDownloadDownloading,
			InfoHash:            handle,
			DeclaredName:        "movie.zip",
			DeclaredSize:        int64Ptr(5),
			DownloadTriggeredAt: &oldTrigger,
		},
		triggerClaimed: true,
	}
	session := &fakeCloudSession{
		quota: cloud.Quota{Known: true, Surplus: 10},
		waitTask: &cloud.Task{
			InfoHash: handle,
			Name:     "movie.zip",
			Size:     5,
			Status:   "finished",
			PickCode: "pick-code",
			Percent:  100,
		},
		triggerHook: func() {
			_ = os.WriteFile(filepath.Join(dir, "movie.zip"), []byte("12345"), 0o644)
		},
	}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, dir)
	svc.fileStartTimeout = 20 * time.Millisecond
	svc.fileWaitTimeout = 500 * time.Millisecond
	svc.filePollInterval = 5 * time.Millisecond
	svc.fileSizeMismatchGrace = 10 * time.Millisecond

	if err := svc.Process(context.Background(), 21); err != nil {
		t.Fatalf("Process returned error: %v", err)
	}
	if repo.triggerClaims != 1 {
		t.Fatalf("trigger claims = %d, want 1", repo.triggerClaims)
	}
	if session.triggered != 1 {
		t.Fatalf("download triggers = %d, want 1", session.triggered)
	}
	if repo.task.Status != models.CloudDownloadCompleted {
		t.Fatalf("status = %q, want completed", repo.task.Status)
	}
}

func TestProcessDeletesFailed115TaskBeforeRetry(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "movie.zip", 5)
	const hash = "0123456789abcdef0123456789abcdef"
	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{
			ID:           22,
			Status:       models.CloudDownloadPending,
			RetryCount:   1,
			InfoHash:     hash,
			SourceURL:    "ed2k://|file|movie.zip|5|0123456789abcdef0123456789abcdef|/",
			DeclaredName: "movie.zip",
			DeclaredSize: int64Ptr(5),
		},
		triggerClaimed: true,
	}
	session := &fakeCloudSession{
		quota:        cloud.Quota{Known: true, Surplus: 10},
		dirID:        "123",
		submitResult: cloud.SubmitResult{State: true},
		findTask:     &cloud.Task{InfoHash: hash, Status: "failed", StatusText: "download failed"},
		waitTask: &cloud.Task{
			InfoHash: hash, Name: "movie.zip", Size: 5, Status: "finished", PickCode: "pick-code", Percent: 100,
		},
	}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, dir)

	if err := svc.Process(context.Background(), 22); err != nil {
		t.Fatalf("Process returned error: %v", err)
	}
	if session.deleteCalls != 1 {
		t.Fatalf("DeleteTaskByHash calls = %d, want 1", session.deleteCalls)
	}
	if session.submitted != 1 {
		t.Fatalf("SubmitURLs calls = %d, want 1", session.submitted)
	}
	if repo.task.Status != models.CloudDownloadCompleted {
		t.Fatalf("status = %q, want completed", repo.task.Status)
	}
}

func TestProcessDeletesFailed115TaskReturnedByDuplicateSubmit(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "movie.zip", 5)
	const hash = "0123456789abcdef0123456789abcdef"
	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{
			ID:           23,
			Status:       models.CloudDownloadPending,
			InfoHash:     hash,
			SourceURL:    "ed2k://|file|movie.zip|5|0123456789abcdef0123456789abcdef|/",
			DeclaredName: "movie.zip",
			DeclaredSize: int64Ptr(5),
		},
		triggerClaimed: true,
	}
	session := &fakeCloudSession{
		quota: cloud.Quota{Known: true, Surplus: 10},
		dirID: "123",
		submitResults: []cloud.SubmitResult{
			{State: false, ErrCode: cloud.ErrCodeTaskExists},
			{State: true},
		},
		findTask: &cloud.Task{InfoHash: hash, Status: "failed", StatusText: "download failed"},
		waitTask: &cloud.Task{
			InfoHash: hash, Name: "movie.zip", Size: 5, Status: "finished", PickCode: "pick-code", Percent: 100,
		},
	}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, dir)

	if err := svc.Process(context.Background(), 23); err != nil {
		t.Fatalf("Process returned error: %v", err)
	}
	if session.deleteCalls != 1 {
		t.Fatalf("DeleteTaskByHash calls = %d, want 1", session.deleteCalls)
	}
	if session.submitted != 2 {
		t.Fatalf("SubmitURLs calls = %d, want 2", session.submitted)
	}
	if repo.task.Status != models.CloudDownloadCompleted {
		t.Fatalf("status = %q, want completed", repo.task.Status)
	}
}

func TestRetryRejectsCompletedTask(t *testing.T) {
	repo := &fakeCloudRepo{task: models.CloudDownloadTask{ID: 4, Status: models.CloudDownloadCompleted}}
	enq := &fakeCloudEnqueuer{}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())

	_, err := svc.Retry(context.Background(), 4)
	if !errors.Is(err, models.ErrCloudDownloadNotRetryable) {
		t.Fatalf("error = %v, want ErrCloudDownloadNotRetryable", err)
	}
	if len(enq.ids) != 0 || repo.bumpRetryCalls != 0 {
		t.Fatalf("completed task must not be retried")
	}
}

func TestRetryMapsMissingTask(t *testing.T) {
	repo := &fakeCloudRepo{getErr: fmt.Errorf("get: %w", pgx.ErrNoRows)}
	svc := newCloudTestService(repo, &fakeCloudSession{}, &fakeCloudEnqueuer{}, t.TempDir())

	_, err := svc.Retry(context.Background(), 99)
	if !errors.Is(err, models.ErrCloudDownloadNotFound) {
		t.Fatalf("error = %v, want ErrCloudDownloadNotFound", err)
	}
}

func TestSubmitResetsBlockedTask(t *testing.T) {
	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{ID: 5, Status: models.CloudDownloadBlocked, BlockedReason: models.CloudBlockedLoginRequired, RetryCount: 1},
	}
	enq := &fakeCloudEnqueuer{}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())

	task, created, err := svc.Submit(context.Background(), nil, "ed2k://|file|a.zip|1|0123456789abcdef0123456789abcdef|/", nil, models.CloudDownloadSourceManual)
	if err != nil {
		t.Fatalf("Submit returned error: %v", err)
	}
	if created {
		t.Fatalf("created = true, want false for an existing task")
	}
	if repo.bumpRetryCalls != 1 {
		t.Fatalf("bumpRetryCalls = %d, want 1", repo.bumpRetryCalls)
	}
	if task.Status != models.CloudDownloadPending || task.RetryCount != 2 {
		t.Fatalf("task = %+v, want pending retry_count=2", task)
	}
	if len(enq.ids) != 1 || enq.ids[0] != 5 || enq.retrys[0] != 2 {
		t.Fatalf("enqueue calls = %+v, want id=5 retry=2", enq)
	}
}

func TestSubmitKeepsForumPostUUID(t *testing.T) {
	repo := &fakeCloudRepo{createCreated: true}
	enq := &fakeCloudEnqueuer{}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())
	postID := uuid.New()

	task, created, err := svc.Submit(context.Background(), &postID, "ed2k://|file|a.zip|1|0123456789abcdef0123456789abcdef|/", nil, models.CloudDownloadSourceForumPost)
	if err != nil {
		t.Fatalf("Submit returned error: %v", err)
	}
	if !created {
		t.Fatalf("created = false, want true")
	}
	if repo.lastCreate.PostID == nil || *repo.lastCreate.PostID != postID {
		t.Fatalf("stored post_id = %v, want %s", repo.lastCreate.PostID, postID)
	}
	if repo.lastCreate.Source != models.CloudDownloadSourceForumPost {
		t.Fatalf("stored source = %q, want %q", repo.lastCreate.Source, models.CloudDownloadSourceForumPost)
	}
	if task.PostID == nil || *task.PostID != postID {
		t.Fatalf("returned post_id = %v, want %s", task.PostID, postID)
	}
}

func TestSubmitBatchDedupesAndCreatesIndependentTasks(t *testing.T) {
	const (
		hashA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	)
	repo := &fakeCloudRepo{createCreated: true}
	enq := &fakeCloudEnqueuer{}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())

	result, err := svc.SubmitBatch(context.Background(), []string{
		testED2KLink("a.mkv", hashA),
		testED2KLink("a-copy.mkv", hashA),
		"not-an-ed2k-link",
	}, nil)
	if err != nil {
		t.Fatalf("SubmitBatch returned error: %v", err)
	}
	if result.Summary.Total != 3 || result.Summary.Submitted != 1 ||
		result.Summary.Duplicate != 1 || result.Summary.Invalid != 1 {
		t.Fatalf("summary = %+v, want 3 total / 1 submitted / 1 duplicate / 1 invalid", result.Summary)
	}
	if len(result.Items) != 3 {
		t.Fatalf("items = %d, want 3", len(result.Items))
	}
	if result.Items[0].Status != models.CloudBatchSubmitted {
		t.Fatalf("item 0 status = %q, want submitted", result.Items[0].Status)
	}
	if result.Items[1].Status != models.CloudBatchDuplicate || result.Items[1].InfoHash != hashA {
		t.Fatalf("item 1 = %+v, want duplicate with info hash", result.Items[1])
	}
	if result.Items[2].Status != models.CloudBatchInvalid {
		t.Fatalf("item 2 status = %q, want invalid", result.Items[2].Status)
	}
	if repo.lastCreate.Source != models.CloudDownloadSourceToolbox {
		t.Fatalf("created source = %q, want %q", repo.lastCreate.Source, models.CloudDownloadSourceToolbox)
	}
	if len(enq.ids) != 1 {
		t.Fatalf("enqueue calls = %v, want exactly 1", enq.ids)
	}
}

func TestSubmitBatchSkipsTerminalAndRetriesFailed(t *testing.T) {
	const (
		hashA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		hashB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		hashC = "cccccccccccccccccccccccccccccccc"
	)
	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{
			ID:         7,
			InfoHash:   hashB,
			Status:     models.CloudDownloadFailed,
			RetryCount: 1,
		},
		statusByHash: map[string]models.CloudDownloadStatus{
			hashA: {TaskID: 1, Status: models.CloudDownloadCompleted},
			hashB: {TaskID: 7, Status: models.CloudDownloadFailed},
			hashC: {TaskID: 3, Status: models.CloudDownloadQueued},
		},
	}
	enq := &fakeCloudEnqueuer{}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())

	result, err := svc.SubmitBatch(context.Background(), []string{
		testED2KLink("a.mkv", hashA),
		testED2KLink("b.mkv", hashB),
		testED2KLink("c.mkv", hashC),
	}, nil)
	if err != nil {
		t.Fatalf("SubmitBatch returned error: %v", err)
	}
	want := []string{
		models.CloudBatchSkippedCompleted,
		models.CloudBatchRetried,
		models.CloudBatchSkippedActive,
	}
	for index, status := range want {
		if result.Items[index].Status != status {
			t.Fatalf("item %d status = %q, want %q", index, result.Items[index].Status, status)
		}
	}
	if result.Items[0].TaskID == nil || *result.Items[0].TaskID != 1 ||
		result.Items[1].TaskID == nil || *result.Items[1].TaskID != 7 ||
		result.Items[2].TaskID == nil || *result.Items[2].TaskID != 3 {
		t.Fatalf("task ids = %+v", result.Items)
	}
	if repo.bumpRetryCalls != 1 {
		t.Fatalf("bumpRetryCalls = %d, want 1", repo.bumpRetryCalls)
	}
	if len(enq.ids) != 1 || enq.ids[0] != 7 {
		t.Fatalf("enqueue calls = %v, want [7]", enq.ids)
	}
}

func TestSubmitBatchContinuesAfterItemFailure(t *testing.T) {
	const (
		hashA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		hashB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	)
	repo := &fakeCloudRepo{
		createCreated: true,
		statusByHash: map[string]models.CloudDownloadStatus{
			hashB: {TaskID: 2, Status: models.CloudDownloadCompleted},
		},
	}
	enq := &fakeCloudEnqueuer{err: errors.New("redis down")}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())

	result, err := svc.SubmitBatch(context.Background(), []string{
		testED2KLink("a.mkv", hashA),
		testED2KLink("b.mkv", hashB),
	}, nil)
	if err != nil {
		t.Fatalf("SubmitBatch returned error for a per-item failure: %v", err)
	}
	if result.Items[0].Status != models.CloudBatchFailed || result.Items[0].Message == "" {
		t.Fatalf("item 0 = %+v, want failed with message", result.Items[0])
	}
	if result.Items[1].Status != models.CloudBatchSkippedCompleted {
		t.Fatalf("item 1 status = %q, want skipped_completed", result.Items[1].Status)
	}
	if result.Summary.Failed != 1 || result.Summary.SkippedCompleted != 1 {
		t.Fatalf("summary = %+v", result.Summary)
	}
}

func TestSubmitMarksFailedWhenEnqueueFails(t *testing.T) {
	repo := &fakeCloudRepo{createCreated: true}
	enq := &fakeCloudEnqueuer{err: errors.New("redis down")}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())

	_, _, err := svc.Submit(context.Background(), nil,
		"ed2k://|file|a.zip|1|0123456789abcdef0123456789abcdef|/", nil,
		models.CloudDownloadSourceManual)
	if err == nil {
		t.Fatalf("Submit returned nil error")
	}
	if repo.task.Status != models.CloudDownloadFailed {
		t.Fatalf("persisted status = %q, want failed", repo.task.Status)
	}
	if repo.task.ErrorMessage == "" {
		t.Fatalf("persisted error message is empty")
	}
}

func TestSubmitBatchHandlesConcurrentCreate(t *testing.T) {
	const hash = "dddddddddddddddddddddddddddddddd"
	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{ID: 9, InfoHash: hash, Status: models.CloudDownloadQueued},
	}
	enq := &fakeCloudEnqueuer{}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())

	result, err := svc.SubmitBatch(context.Background(), []string{
		testED2KLink("d.mkv", hash),
	}, nil)
	if err != nil {
		t.Fatalf("SubmitBatch returned error: %v", err)
	}
	if result.Items[0].Status != models.CloudBatchSkippedActive {
		t.Fatalf("status = %q, want skipped_active", result.Items[0].Status)
	}
	if result.Items[0].TaskID == nil || *result.Items[0].TaskID != 9 {
		t.Fatalf("task id = %v, want 9", result.Items[0].TaskID)
	}
	if len(enq.ids) != 0 {
		t.Fatalf("enqueue calls = %v, want none", enq.ids)
	}
}

func TestSubmitBatchAcceptsFiftyLinks(t *testing.T) {
	repo := &fakeCloudRepo{createCreated: true}
	enq := &fakeCloudEnqueuer{}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())
	links := make([]string, models.CloudDownloadBatchLimit)
	for index := range links {
		links[index] = testED2KLink(fmt.Sprintf("f%d.mkv", index), fmt.Sprintf("%032x", index+1))
	}

	result, err := svc.SubmitBatch(context.Background(), links, nil)
	if err != nil {
		t.Fatalf("SubmitBatch returned error: %v", err)
	}
	if result.Summary.Submitted != models.CloudDownloadBatchLimit || len(enq.ids) != models.CloudDownloadBatchLimit {
		t.Fatalf("summary = %+v, enqueues = %d", result.Summary, len(enq.ids))
	}
}

func TestSubmitBatchReturnsStatusLookupError(t *testing.T) {
	repo := &fakeCloudRepo{statusErr: errors.New("database down")}
	enq := &fakeCloudEnqueuer{}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())

	_, err := svc.SubmitBatch(context.Background(), []string{
		testED2KLink("a.mkv", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"),
	}, nil)
	if err == nil {
		t.Fatalf("SubmitBatch returned nil error")
	}
	if len(enq.ids) != 0 {
		t.Fatalf("enqueue calls = %v, want none", enq.ids)
	}
}

func TestSubmitBatchDoesNotDuplicateAlreadyClaimedRetry(t *testing.T) {
	const hash = "ffffffffffffffffffffffffffffffff"
	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{
			ID:         8,
			InfoHash:   hash,
			Status:     models.CloudDownloadFailed,
			RetryCount: 2,
		},
		statusByHash: map[string]models.CloudDownloadStatus{
			hash: {TaskID: 8, Status: models.CloudDownloadFailed},
		},
		bumpRetryDenied: true,
	}
	enq := &fakeCloudEnqueuer{}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())

	result, err := svc.SubmitBatch(context.Background(), []string{
		testED2KLink("f.mkv", hash),
	}, nil)
	if err != nil {
		t.Fatalf("SubmitBatch returned error: %v", err)
	}
	if result.Items[0].Status != models.CloudBatchRetried {
		t.Fatalf("status = %q, want retried", result.Items[0].Status)
	}
	if len(enq.ids) != 0 {
		t.Fatalf("enqueue calls = %v, want none for an already-claimed retry", enq.ids)
	}
}

func TestSubmitBatchDoesNotRewriteExistingSource(t *testing.T) {
	const hash = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	repo := &fakeCloudRepo{
		task: models.CloudDownloadTask{
			ID:         7,
			InfoHash:   hash,
			Status:     models.CloudDownloadFailed,
			RetryCount: 1,
			Source:     models.CloudDownloadSourceForumPost,
		},
		statusByHash: map[string]models.CloudDownloadStatus{
			hash: {TaskID: 7, Status: models.CloudDownloadFailed},
		},
	}
	enq := &fakeCloudEnqueuer{}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())

	result, err := svc.SubmitBatch(context.Background(), []string{
		testED2KLink("e.mkv", hash),
	}, nil)
	if err != nil {
		t.Fatalf("SubmitBatch returned error: %v", err)
	}
	if result.Items[0].Status != models.CloudBatchRetried {
		t.Fatalf("status = %q, want retried", result.Items[0].Status)
	}
	if repo.task.Source != models.CloudDownloadSourceForumPost {
		t.Fatalf("source = %q, want forum_post", repo.task.Source)
	}
}

func TestSubmitBatchRejectsEmptyAndOversizedRequests(t *testing.T) {
	repo := &fakeCloudRepo{}
	svc := newCloudTestService(repo, &fakeCloudSession{}, &fakeCloudEnqueuer{}, t.TempDir())

	if _, err := svc.SubmitBatch(context.Background(), nil, nil); err == nil {
		t.Fatalf("SubmitBatch(nil) returned nil error")
	}
	links := make([]string, models.CloudDownloadBatchLimit+1)
	for index := range links {
		links[index] = testED2KLink("x.mkv", fmt.Sprintf("%032x", index+1))
	}
	if _, err := svc.SubmitBatch(context.Background(), links, nil); err == nil {
		t.Fatalf("SubmitBatch(%d links) returned nil error", len(links))
	}
}

func TestListAttachesImportSummary(t *testing.T) {
	t.Parallel()

	videoID := uuid.New()
	repo := &fakeCloudRepo{listTasks: []models.CloudDownloadTask{{ID: 1}, {ID: 2}}}
	summaries := &fakeCloudImportSummaryRepo{summaries: map[int64]models.CloudDownloadImportSummary{
		1: {ID: 9, Kind: models.CloudImportKindVideo, Status: models.CloudImportImported, VideoID: &videoID},
	}}
	svc := &CloudDownloadService{repo: repo}
	svc.SetImportSummaryRepository(summaries)

	tasks, total, err := svc.List(context.Background(), models.CloudDownloadFilter{}, 1, 20)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if total != 2 || len(tasks) != 2 {
		t.Fatalf("total = %d tasks = %d", total, len(tasks))
	}
	if tasks[0].Import == nil || tasks[0].Import.Status != models.CloudImportImported {
		t.Fatalf("task 1 import = %+v", tasks[0].Import)
	}
	if tasks[0].Import.VideoID == nil || *tasks[0].Import.VideoID != videoID {
		t.Fatalf("task 1 import video = %v", tasks[0].Import.VideoID)
	}
	if tasks[1].Import != nil {
		t.Fatalf("task 2 import = %+v, want nil", tasks[1].Import)
	}
	if len(summaries.gotIDs) != 2 || summaries.gotIDs[0] != 1 || summaries.gotIDs[1] != 2 {
		t.Fatalf("summary ids = %v", summaries.gotIDs)
	}
}

func TestReconcileEnqueuesUnfinishedTasks(t *testing.T) {
	repo := &fakeCloudRepo{unfinished: []models.CloudDownloadTask{
		{ID: 6, RetryCount: 0},
		{ID: 7, RetryCount: 3},
	}}
	enq := &fakeCloudEnqueuer{}
	svc := newCloudTestService(repo, &fakeCloudSession{}, enq, t.TempDir())

	if err := svc.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile returned error: %v", err)
	}
	if len(enq.ids) != 2 || enq.ids[0] != 6 || enq.ids[1] != 7 {
		t.Fatalf("enqueue ids = %v", enq.ids)
	}
	if enq.retrys[0] != 0 || enq.retrys[1] != 3 {
		t.Fatalf("enqueue retries = %v", enq.retrys)
	}
}

func TestMarkFailedSkipsBlockedTask(t *testing.T) {
	repo := &fakeCloudRepo{task: models.CloudDownloadTask{ID: 8, Status: models.CloudDownloadBlocked}}
	svc := newCloudTestService(repo, &fakeCloudSession{}, &fakeCloudEnqueuer{}, t.TempDir())

	if err := svc.MarkFailed(context.Background(), 8, "boom"); err != nil {
		t.Fatalf("MarkFailed returned error: %v", err)
	}
	if len(repo.statuses) != 0 {
		t.Fatalf("blocked task must not be overwritten: %v", repo.statuses)
	}
}

func TestMarkFailedRecordsTerminalFailure(t *testing.T) {
	repo := &fakeCloudRepo{task: models.CloudDownloadTask{ID: 9, Status: models.CloudDownloadQueued}}
	svc := newCloudTestService(repo, &fakeCloudSession{}, &fakeCloudEnqueuer{}, t.TempDir())

	if err := svc.MarkFailed(context.Background(), 9, "queue gave up"); err != nil {
		t.Fatalf("MarkFailed returned error: %v", err)
	}
	if repo.task.Status != models.CloudDownloadFailed || repo.task.ErrorMessage != "queue gave up" {
		t.Fatalf("task = %+v", repo.task)
	}
}

func TestFindDownloadedFilePrefersExactAndSkipsPartial(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "movie.zip.crdownload", 5)
	writeDownloadFile(t, dir, "movie.zip.part", 5)
	writeDownloadFile(t, dir, "movie (1).zip", 5)

	path, info, ok := findDownloadedFile(dir, "movie.zip", "movie", int64Ptr(5))
	if !ok || info.Size() != 5 || filepath.Base(path) != "movie (1).zip" {
		t.Fatalf("unexpected duplicate match: %q %v %v", path, info, ok)
	}

	writeDownloadFile(t, dir, "movie.zip", 5)
	path, _, ok = findDownloadedFile(dir, "movie.zip", "movie", int64Ptr(5))
	if !ok || filepath.Base(path) != "movie.zip" {
		t.Fatalf("exact file must win: %q", path)
	}

	if _, _, ok := findDownloadedFile(dir, "movie.zip", "movie", int64Ptr(6)); ok {
		t.Fatalf("size mismatch must not match")
	}
	writeDownloadFile(t, dir, "only-part.zip.part", 5)
	if _, _, ok := findDownloadedFile(dir, "only-part.zip", "only-part", int64Ptr(5)); ok {
		t.Fatalf("only a partial file must not match")
	}
}

func TestExpectedDownloadSizePrefersCloudTaskSize(t *testing.T) {
	declared := int64(5)
	task := &cloud.Task{Size: 7}
	if got := expectedDownloadSize(task, &declared); got == nil || *got != 7 {
		t.Fatalf("got %v, want 7", got)
	}
	if got := expectedDownloadSize(&cloud.Task{}, &declared); got == nil || *got != 5 {
		t.Fatalf("got %v, want 5", got)
	}
	if got := expectedDownloadSize(nil, nil); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}

func TestPreferredLoginTargetPrefersDefaultHomePage(t *testing.T) {
	targets := []cloud.Target{
		{Type: "page", URL: "https://115.com/?cid=0&offset=0&mode=wangpan"},
		{Type: "shared_worker", URL: "https://cdnassets.115.com/login/loginworker/loginWkApi.js"},
		{Type: "page", URL: "https://115.com/"},
		{Type: "page", URL: "https://example.com/"},
	}
	target, ok := preferredLoginTarget(targets)
	if !ok {
		t.Fatal("expected a 115 login target")
	}
	if target.URL != "https://115.com/" {
		t.Fatalf("target = %q, want the query-less home page", target.URL)
	}
}

func TestPreferredLoginTargetReusesReloginRedirectPage(t *testing.T) {
	targets := []cloud.Target{
		{Type: "page", URL: "https://115.com/?goto=http%3A%2F%2F115.com%2F%3Fmode%3Dwangpan"},
	}
	target, ok := preferredLoginTarget(targets)
	if !ok || target.URL == "" {
		t.Fatal("expected the home page redirect target to be reused")
	}
}

func TestPreferredLoginTargetIgnoresDeadLoginRoute(t *testing.T) {
	targets := []cloud.Target{{Type: "page", URL: "https://115.com/login"}}
	if target, ok := preferredLoginTarget(targets); ok {
		t.Fatalf("target = %q, want no match for the 404 /login route", target.URL)
	}
}

func TestLoginPageScoreRanks115Pages(t *testing.T) {
	cases := []struct {
		url  string
		want int
	}{
		{"https://115.com/", 3},
		{"https://www.115.com/", 3},
		{"https://115.com/?goto=http%3A%2F%2F115.com%2F", 2},
		{"https://115.com/?cid=0&offset=0&mode=wangpan", 2},
		{"https://115.com/?ac=login", 2},
		{"https://115.com/storage/allfiles", 1},
		{"https://115.com/login", 0},
		{"https://example.com/", 0},
		{"not a url", 0},
	}
	for _, tc := range cases {
		if got := loginPageScore(tc.url); got != tc.want {
			t.Errorf("loginPageScore(%q) = %d, want %d", tc.url, got, tc.want)
		}
	}
}

func TestFindDownloadedFileMatches115BrowserSuffix(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "movie.zip.115chrome_54_0", 5)

	path, info, ok := findDownloadedFile(dir, "movie.zip", "movie", int64Ptr(5))
	if !ok || info.Size() != 5 || filepath.Base(path) != "movie.zip.115chrome_54_0" {
		t.Fatalf("unexpected match: %q %v %v", path, info, ok)
	}

	final, err := finalizeDownloadedFile(path, info)
	if err != nil {
		t.Fatalf("finalizeDownloadedFile returned error: %v", err)
	}
	if filepath.Base(final) != "movie.zip" {
		t.Fatalf("final = %q, want movie.zip", final)
	}
	if _, err := os.Stat(final); err != nil {
		t.Fatalf("final file missing: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("browser-suffixed file should have been renamed")
	}
}

func TestFindDownloadedFileRejectsPartial115BrowserFile(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "movie.zip.115chrome_54_0", 4)

	if _, _, ok := findDownloadedFile(dir, "movie.zip", "movie", int64Ptr(5)); ok {
		t.Fatalf("size mismatch must not match")
	}
}

func TestFindDownloadedFileMatchesSanitized115Name(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "_www.example.zip", 5)

	path, _, ok := findDownloadedFile(dir, "?www.example.zip", "?www.example", int64Ptr(5))
	if !ok || filepath.Base(path) != "_www.example.zip" {
		t.Fatalf("path = %q ok = %v, want the sanitized file", path, ok)
	}
}

func TestFindDownloadedFileMatches115BrowserWhitespaceRemoval(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "www.example.com@myvideofile.mp4", 5)

	path, _, ok := findDownloadedFile(dir, "www.example.com@my video file.mp4", "www.example.com@my video file", int64Ptr(5))
	if !ok || filepath.Base(path) != "www.example.com@myvideofile.mp4" {
		t.Fatalf("path = %q ok = %v, want the browser-renamed file", path, ok)
	}
}

func TestFinalizeDownloadedFilePrefersExistingCleanFile(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "movie.zip.115chrome_1_0", 5)
	writeDownloadFile(t, dir, "movie.zip", 5)

	suffixed := filepath.Join(dir, "movie.zip.115chrome_1_0")
	info, err := os.Stat(suffixed)
	if err != nil {
		t.Fatalf("stat suffixed file: %v", err)
	}
	final, err := finalizeDownloadedFile(suffixed, info)
	if err != nil {
		t.Fatalf("finalizeDownloadedFile returned error: %v", err)
	}
	if filepath.Base(final) != "movie.zip" {
		t.Fatalf("final = %q, want movie.zip", final)
	}
	if _, err := os.Stat(suffixed); err != nil {
		t.Fatalf("suffixed file should be kept when the clean file exists: %v", err)
	}
}

func TestFindDownloadedFileSkips115BrowserSidecar(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "movie.zip.115chrome_1_0.cfg", 5)
	writeDownloadFile(t, dir, "movie.zip.115chrome_1_0", 5)

	if _, _, ok := findDownloadedFile(dir, "movie.zip", "movie", int64Ptr(5)); ok {
		t.Fatal("文件仍带下载记录，不能判定完成")
	}
	svc := newWaitFileTestService(dir)
	svc.fileWaitTimeout = 50 * time.Millisecond
	target := localDownloadTarget{name: "movie.zip", size: int64Ptr(5), strictSize: true}
	if path, err := svc.waitForFile(context.Background(), target); err == nil || errors.Is(err, ErrDownloadNotStarted) {
		t.Fatalf("下载仍在进行，path=%s err=%v", path, err)
	}
	if err := os.Remove(filepath.Join(dir, "movie.zip.115chrome_1_0.cfg")); err != nil {
		t.Fatal(err)
	}
	svc.fileWaitTimeout = time.Second
	if path, err := svc.waitForFile(context.Background(), target); err != nil || path != filepath.Join(dir, "movie.zip") {
		t.Fatalf("下载记录清除后未正常落盘，path=%s err=%v", path, err)
	}
}

func TestProcessRecoversExistingLocalDownload(t *testing.T) {
	for _, tc := range []struct {
		name, file string
		quota      int64
	}{
		{"已有完整文件", "movie.zip", 1},
		{"浏览器后缀", "movie.zip.115chrome_54_0", 1},
		{"配额耗尽仍可继续", "movie (1).zip", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeDownloadFile(t, dir, tc.file, 5)
			repo := &fakeCloudRepo{task: models.CloudDownloadTask{ID: 1, Status: models.CloudDownloadPending, RetryCount: 1}, triggerClaimed: true}
			finished := &cloud.Task{Name: "movie.zip", Status: "finished", Size: 5, PickCode: "pc"}
			session := &fakeCloudSession{findTask: finished, waitTask: finished, quota: cloud.Quota{Known: true, SurplusKnown: true, Surplus: tc.quota}}
			svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, dir)
			if err := svc.Process(context.Background(), 1); err != nil {
				t.Fatal(err)
			}
			if session.triggered != 0 || session.submitted != 0 || repo.task.Status != models.CloudDownloadCompleted || repo.task.LocalPath == "" {
				t.Fatalf("trigger=%d submit=%d status=%s path=%s", session.triggered, session.submitted, repo.task.Status, repo.task.LocalPath)
			}
		})
	}
}

func TestProcessTriggerResponseLostAfterDownload(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeCloudRepo{task: models.CloudDownloadTask{ID: 1, Status: models.CloudDownloadReady}, triggerClaimed: true}
	session := &fakeCloudSession{waitTask: &cloud.Task{Name: "movie.zip", Status: "finished", Size: 5, PickCode: "pc"},
		triggerHook: func() { writeDownloadFile(t, dir, "movie.zip", 5) }, triggerErr: context.DeadlineExceeded}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, dir)
	if err := svc.Process(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if repo.task.Status != models.CloudDownloadCompleted || session.triggered != 1 {
		t.Fatalf("status=%s triggered=%d", repo.task.Status, session.triggered)
	}
}

func TestRedownloadRestoresDeletedStaging(t *testing.T) {
	for _, recorded := range []bool{false, true} {
		t.Run(fmt.Sprintf("recorded=%v", recorded), func(t *testing.T) {
			ctx := context.Background()
			dir := t.TempDir()
			now := time.Now()
			batch := uuid.New()
			repo := &fakeCloudRepo{task: models.CloudDownloadTask{ID: 9, Status: models.CloudDownloadCompleted, LocalPath: filepath.Join(dir, "movie (1).zip"), IngestBatchID: &batch, DownloadTriggeredAt: &now}, triggerClaimed: true}
			if recorded {
				repo.task.LocalFileDeletedAt = &now
			}
			writeDownloadFile(t, dir, "movie.zip", 5)
			writeDownloadFile(t, dir, "movie (1) (1).zip", 5)
			finished := &cloud.Task{Name: "movie.zip", Size: 5, PickCode: "pc", Status: "finished"}
			session := &fakeCloudSession{findTask: finished, waitTask: finished}
			session.triggerHook = func() { writeDownloadFile(t, dir, session.triggeredName, 5) }
			enq := &fakeCloudEnqueuer{}
			svc := newCloudTestService(repo, session, enq, dir)
			importer := &fakeBatchAutoImporter{}
			svc.SetBatchAutoImporter(importer)
			pending, err := svc.Redownload(ctx, 9)
			if err != nil || pending.Status != models.CloudDownloadPending || pending.DownloadTriggeredAt != nil || len(enq.retrys) != 1 || enq.retrys[0] != 1 {
				t.Fatalf("pending=%+v queue=%v err=%v", pending, enq.retrys, err)
			}
			if _, err := svc.Redownload(ctx, 9); !errors.Is(err, models.ErrCloudDownloadNotRetryable) || len(enq.ids) != 1 {
				t.Fatalf("duplicate reopen: %v %v", err, enq.ids)
			}
			if err := svc.Process(ctx, 9); err != nil {
				t.Fatal(err)
			}
			if session.triggered != 1 || session.submitted != 0 || session.deleteCalls != 0 || session.triggeredName != "movie (1).zip" {
				t.Fatalf("session=%+v", session)
			}
			if repo.task.Status != models.CloudDownloadCompleted || repo.task.LocalFileDeletedAt != nil || repo.task.IngestBatchID != &batch || len(importer.taskIDs) != 1 || importer.taskIDs[0] != 9 {
				t.Fatalf("task=%+v imported=%v", repo.task, importer.taskIDs)
			}
			if _, err := svc.Redownload(ctx, 9); !errors.Is(err, models.ErrCloudLocalFileExists) || len(enq.ids) != 1 {
				t.Fatalf("existing file: %v %v", err, enq.ids)
			}
		})
	}
}

func TestWaitForDownloadRejectsIncompleteCloudFile(t *testing.T) {
	dir := t.TempDir()
	writeDownloadFile(t, dir, "movie.zip.115chrome_1_0", 3)
	svc := newWaitFileTestService(dir)
	svc.fileWaitTimeout = 50 * time.Millisecond
	if path, err := svc.waitForFile(context.Background(), localDownloadTarget{name: "movie.zip", size: int64Ptr(5), strictSize: true}); err == nil || errors.Is(err, ErrDownloadNotStarted) {
		t.Fatalf("path=%s err=%v", path, err)
	}
}

func TestRetryRecoversCompletedFileAfterCloudTaskDisappears(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	now := time.Now()
	writeDownloadFile(t, dir, "movie.zip", 5)
	repo := &fakeCloudRepo{task: models.CloudDownloadTask{
		ID: 1, Status: models.CloudDownloadFailed, DownloadTriggeredAt: &now,
		DeclaredName: "movie.zip", DeclaredSize: int64Ptr(5),
	}}
	session := &fakeCloudSession{}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, dir)
	if _, err := svc.Retry(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if err := svc.Process(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if session.submitted != 0 || session.triggered != 0 || repo.task.Status != models.CloudDownloadCompleted {
		t.Fatalf("submit=%d trigger=%d status=%s", session.submitted, session.triggered, repo.task.Status)
	}
}

func TestTransientCloudLookupDoesNotFailOrResubmit(t *testing.T) {
	repo := &fakeCloudRepo{task: models.CloudDownloadTask{ID: 1, Status: models.CloudDownloadQueued}}
	session := &fakeCloudSession{waitErr: context.DeadlineExceeded}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, t.TempDir())
	if err := svc.Process(context.Background(), 1); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err=%v", err)
	}
	if repo.task.Status != models.CloudDownloadQueued || session.submitted != 0 || session.triggered != 0 {
		t.Fatalf("unexpected status=%s submit=%d trigger=%d", repo.task.Status, session.submitted, session.triggered)
	}
}

func TestDownloadRejectsActiveSiblingAndSparseFile(t *testing.T) {
	dir := t.TempDir()
	name := "movie.zip"
	writeDownloadFile(t, dir, name, 5)
	writeDownloadFile(t, dir, name+".115chrome_1_0", 3)
	writeDownloadFile(t, dir, name+".115chrome_1_0.cfg", 1)
	if _, _, ok := findDownloadedFile(dir, name, "movie", int64Ptr(5)); ok {
		t.Error("同名下载仍在写入")
	}
	sparse := filepath.Join(dir, "other.zip")
	writeDownloadFile(t, dir, "other.zip", 1)
	if err := os.Truncate(sparse, 8<<20); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := findDownloadedFile(dir, "other.zip", "other", int64Ptr(8<<20)); ok {
		t.Error("稀疏文件被当作成品")
	}
}

func TestDownloadShortensLongLocalName(t *testing.T) {
	dir := t.TempDir()
	name := strings.Repeat("超长中文名", 20) + ".zip"
	repo := &fakeCloudRepo{task: models.CloudDownloadTask{ID: 42, Status: models.CloudDownloadReady}, triggerClaimed: true}
	session := &fakeCloudSession{waitTask: &cloud.Task{Name: name, Status: "finished", Size: 5, PickCode: "pc"}}
	session.triggerHook = func() {
		n := session.triggeredName
		if len(n) > 160 || !utf8.ValidString(n) || !strings.HasSuffix(n, "-42.zip") {
			t.Fatalf("下载文件名不符合预期，字节数 %d", len(n))
		}
		writeDownloadFile(t, dir, n+".115chrome_54_0", 5)
	}
	svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, dir)
	if err := svc.Process(context.Background(), 42); err != nil {
		t.Fatal(err)
	}
	if filepath.Base(repo.task.LocalPath) != session.triggeredName {
		t.Fatal("短文件名未正确落盘")
	}
}

func TestCloudTargetRetry(t *testing.T) {
	for _, account := range []string{"42", "43"} {
		repo := &fakeCloudRepo{task: models.CloudDownloadTask{ID: 1, Status: models.CloudDownloadPending, RetryCount: 1, CloudOnly: true, Target: models.CloudTarget{ID: "1234567890123456789", Account: "42", Path: "电影"}}}
		session := &fakeCloudSession{dirErr: errors.New("不应读取默认目录"), submitErr: errors.New("提交后停止")}
		svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, t.TempDir())
		svc.ensureSession = func(context.Context) (cloudSession, cloud.State, error) {
			return session, cloud.State{UserID: account}, nil
		}
		_ = svc.Process(context.Background(), 1)
		if account == "42" && session.submittedDir != "1234567890123456789" || account == "43" && session.submitted != 0 {
			t.Fatalf("账号 %s 提交目录 %s", account, session.submittedDir)
		}
	}
}

func (f *fakeCloudRepo) CompleteMagnet(_ context.Context, id int64, result models.CloudDownloadTask) error {
	f.task.CloudFileID, f.task.DeclaredName = result.CloudFileID, result.DeclaredName
	f.task.Status = models.CloudDownloadCompleted
	return nil
}

func TestDriveMagnet(t *testing.T) {
	ctx := context.Background()
	for _, result := range []cloud.Task{
		{Name: "单片.mkv", FileCategory: 1, DeleteFileID: "21", PickCode: "pick"},
		{Name: "合集", FileID: "22"},
		{Name: "说明.txt", FileCategory: 1, DeleteFileID: "23"},
	} {
		t.Run(result.Name, func(t *testing.T) {
			result.Status = "finished"
			repo := &fakeCloudRepo{createCreated: true, nextCreatedID: 123}
			session := &fakeCloudSession{submitResult: cloud.SubmitResult{State: true}, waitTask: &result}
			svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, t.TempDir())
			svc.ensureSession = func(context.Context) (cloudSession, cloud.State, error) {
				return session, cloud.State{UserID: "1"}, nil
			}
			task, created, err := svc.SubmitMagnet(ctx, "magnet:?xt=urn:btih:"+strings.Repeat("a", 40), models.CloudTarget{}, nil)
			if err != nil || !created || !task.CloudOnly {
				t.Fatal(task, err)
			}
			if err = svc.Process(ctx, task.ID); err != nil || repo.task.Status != "completed" || repo.task.DeclaredName != result.Name || repo.task.CloudFileID == "" || session.triggered != 0 || repo.triggerClaims != 0 {
				t.Fatal(repo.task, err)
			}
		})
	}
	repo := &fakeCloudRepo{task: models.CloudDownloadTask{ID: 3, Status: "failed", Protocol: "magnet"}}
	svc := newCloudTestService(repo, &fakeCloudSession{}, &fakeCloudEnqueuer{}, t.TempDir())
	for _, link := range []string{testED2KLink("x.mp4", strings.Repeat("a", 32)), "magnet:?xt=urn:btih:" + strings.Repeat("b", 40)} {
		if _, _, err := svc.SubmitMagnet(ctx, link, models.CloudTarget{}, nil); err == nil || repo.bumpRetryCalls > 0 {
			t.Fatal("不得提交非磁力链或重启旧本地任务")
		}
	}
}

func TestDriveMagnetTarget(t *testing.T) {
	ctx := context.Background()
	link := "magnet:?xt=urn:btih:" + strings.Repeat("c", 40)
	for _, id := range []string{"", "0", "1234567890123456789"} {
		t.Run("目录"+id, func(t *testing.T) {
			target := models.CloudTarget{}
			wantDir := "55"
			if id != "" {
				target = models.CloudTarget{ID: id, Account: "42", Path: "我的云盘 / 新目录"}
				wantDir = id
			}
			repo := &fakeCloudRepo{createCreated: true, nextCreatedID: 12}
			session := &fakeCloudSession{dirID: "55", submitErr: errors.New("记录提交目录后停止")}
			svc := newCloudTestService(repo, session, &fakeCloudEnqueuer{}, t.TempDir())
			svc.ensureSession = func(context.Context) (cloudSession, cloud.State, error) {
				return session, cloud.State{UserID: "42"}, nil
			}
			task, created, err := svc.SubmitMagnet(ctx, link, target, nil)
			if err != nil || !created || task.Target != target {
				t.Fatal(task, err)
			}
			repo.createCreated = false
			again, created, err := svc.SubmitMagnet(ctx, link, models.CloudTarget{Account: "42", ID: "78", Path: "其他目录"}, nil)
			if err != nil || created || again.Target != target {
				t.Fatal("重复提交改变目录", again, err)
			}
			if err = svc.Process(ctx, task.ID); !errors.Is(err, session.submitErr) || session.submittedDir != wantDir {
				t.Fatal(session.submittedDir, err)
			}
		})
	}
	repo := &fakeCloudRepo{createCreated: true}
	svc := newCloudTestService(repo, nil, &fakeCloudEnqueuer{}, t.TempDir())
	for _, target := range []models.CloudTarget{{ID: "0"}, {ID: "-1", Account: "42", Path: "电影"}, {ID: "12", Account: "0", Path: "电影"}, {ID: "12", Account: "42", Path: " "}} {
		if _, _, err := svc.SubmitMagnet(ctx, link, target, nil); err == nil || repo.lastCreate.SourceURL != "" {
			t.Fatal("无效目录进入队列", target)
		}
	}
}
