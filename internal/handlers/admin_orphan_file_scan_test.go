package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"log/slog"

	"video-server/internal/models"
	"video-server/internal/queue"
	"video-server/internal/repository"
)

type orphanFileScanRepoStub struct {
	beginPrev    models.AdminOrphanFileScan
	beginErr     error
	restorePrev  models.AdminOrphanFileScan
	restoreErr   error
	latest       models.AdminOrphanFileScan
	latestErr    error
	deletedCount int64
	beginCalls   int
	restoreCalls int
	latestCalls  int
	deleteCalls  int
}

func (s *orphanFileScanRepoStub) GetOrphanFileScan(context.Context) (models.AdminOrphanFileScan, error) {
	s.latestCalls++
	return s.latest, s.latestErr
}

func (s *orphanFileScanRepoStub) BeginOrphanFileScan(context.Context) (models.AdminOrphanFileScan, error) {
	s.beginCalls++
	return s.beginPrev, s.beginErr
}

func (s *orphanFileScanRepoStub) RestoreOrphanFileScan(_ context.Context, prev models.AdminOrphanFileScan) error {
	s.restoreCalls++
	s.restorePrev = prev
	return s.restoreErr
}

func (s *orphanFileScanRepoStub) DeleteOrphanFileScanFiles(_ context.Context, _ time.Time, remove func() (int64, error)) (int64, error) {
	s.deleteCalls++
	var err error
	s.deletedCount, err = remove()
	return s.deletedCount, err
}

type orphanScanEnqueuerStub struct {
	orphanScanCalls int
	orphanScanErr   error
}

func (s *orphanScanEnqueuerStub) EnqueueTranscode(queue.TranscodePayload) error {
	return nil
}

func (s *orphanScanEnqueuerStub) EnqueueScrapeMovie(queue.ScrapePayload) error {
	return nil
}

func (s *orphanScanEnqueuerStub) EnqueueScrapeTV(queue.ScrapePayload) error {
	return nil
}

func (s *orphanScanEnqueuerStub) EnqueueScrapeAV(queue.ScrapePayload) error {
	return nil
}

func (s *orphanScanEnqueuerStub) EnqueueScrapeRetag(queue.RetagScrapePayload) error {
	return nil
}

func (s *orphanScanEnqueuerStub) EnqueueOrphanFileScan() error {
	s.orphanScanCalls++
	return s.orphanScanErr
}

func TestAdminStartOrphanFileScanQueuesTaskAndReturnsPending(t *testing.T) {
	t.Parallel()

	prev := models.AdminOrphanFileScan{
		ID:     1,
		Status: "completed",
	}
	repo := &orphanFileScanRepoStub{beginPrev: prev}
	enqueuer := &orphanScanEnqueuerStub{}
	api := &API{
		orphanFileScanRepo: repo,
		enqueuer:           enqueuer,
		logger:             slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/system/orphan-files/scan", nil)

	api.AdminStartOrphanFileScan(ctx)

	var resp apiEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Code != 0 {
		t.Fatalf("expected code=0, got=%d body=%s", resp.Code, rec.Body.String())
	}
	if resp.Data["status"] != "pending" {
		t.Fatalf("expected pending response, got=%v", resp.Data["status"])
	}
	if repo.beginCalls != 1 || enqueuer.orphanScanCalls != 1 || repo.restoreCalls != 0 {
		t.Fatalf("unexpected call counts: begin=%d enqueue=%d restore=%d", repo.beginCalls, enqueuer.orphanScanCalls, repo.restoreCalls)
	}
}

func TestAdminStartOrphanFileScanRestoresPreviousStateOnQueueFailure(t *testing.T) {
	t.Parallel()

	prev := models.AdminOrphanFileScan{
		ID:     1,
		Status: "completed",
	}
	repo := &orphanFileScanRepoStub{beginPrev: prev}
	enqueuer := &orphanScanEnqueuerStub{orphanScanErr: context.DeadlineExceeded}
	api := &API{
		orphanFileScanRepo: repo,
		enqueuer:           enqueuer,
		logger:             slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/system/orphan-files/scan", nil)

	api.AdminStartOrphanFileScan(ctx)

	var resp apiEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Code != 1069 {
		t.Fatalf("expected code=1069, got=%d body=%s", resp.Code, rec.Body.String())
	}
	if repo.restoreCalls != 1 {
		t.Fatalf("expected restore call after enqueue failure, got %d", repo.restoreCalls)
	}
	if repo.restorePrev.Status != prev.Status {
		t.Fatalf("expected restore previous state to be preserved, got=%+v", repo.restorePrev)
	}
}

func TestAdminLatestOrphanFileScanReturnsLatestSnapshot(t *testing.T) {
	t.Parallel()

	repo := &orphanFileScanRepoStub{
		latest: models.AdminOrphanFileScan{
			ID:          1,
			Status:      "completed",
			OrphanFiles: 2,
			Items: []models.AdminOrphanFileScanItem{
				{ID: 11, FilePath: "/storage/images/a.jpg", RelativePath: "images/a.jpg"},
			},
		},
	}
	api := &API{orphanFileScanRepo: repo}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/system/orphan-files/latest", nil)

	api.AdminLatestOrphanFileScan(ctx)

	var resp apiEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Code != 0 {
		t.Fatalf("expected code=0, got=%d body=%s", resp.Code, rec.Body.String())
	}
	if resp.Data["status"] != "completed" {
		t.Fatalf("expected completed response, got=%v", resp.Data["status"])
	}
	if repo.latestCalls != 1 {
		t.Fatalf("expected one latest call, got %d", repo.latestCalls)
	}
}

func orphanTestItem(t *testing.T, path string) models.AdminOrphanFileScanItem {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return models.AdminOrphanFileScanItem{FilePath: path, SizeBytes: info.Size(), ModTime: info.ModTime()}
}

func TestOrphanDeleteRejectsStalePreview(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snapshot")
	if err := os.WriteFile(path, []byte("a"), 0600); err != nil {
		t.Fatal(err)
	}
	item := orphanTestItem(t, path)
	repo := &orphanFileScanRepoStub{latest: models.AdminOrphanFileScan{ID: 1, UpdatedAt: time.Now(), Status: "completed", OrphanFiles: 1, Items: []models.AdminOrphanFileScanItem{item}}}
	api := &API{orphanFileScanRepo: repo}
	for _, pathQuery := range []string{"/", "/?revision=2020-01-01T00:00:00Z"} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodDelete, pathQuery, nil)
		api.AdminDeleteLatestOrphanFileScan(c)
		if _, err := os.Stat(path); err != nil || repo.deleteCalls != 0 {
			t.Fatal("旧预览不得删除新结果")
		}
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if count, err := deleteOrphanFileScanItems([]models.AdminOrphanFileScanItem{item}); err != nil || count != 0 {
		t.Fatal("文件已被替换")
	}
}

func TestAdminDeleteLatestOrphanFileScanDeletesAllFiles(t *testing.T) {
	t.Parallel()

	storageRoot := t.TempDir()
	first := filepath.Join(storageRoot, "videos", "orphan-1.mp4")
	second := filepath.Join(storageRoot, "images", "orphan-2.jpg")
	if err := os.MkdirAll(filepath.Dir(first), 0o755); err != nil {
		t.Fatalf("mkdir first path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(second), 0o755); err != nil {
		t.Fatalf("mkdir second path: %v", err)
	}
	if err := os.WriteFile(first, []byte("first"), 0o644); err != nil {
		t.Fatalf("write first file: %v", err)
	}
	if err := os.WriteFile(second, []byte("second"), 0o644); err != nil {
		t.Fatalf("write second file: %v", err)
	}

	repo := &orphanFileScanRepoStub{
		latest: models.AdminOrphanFileScan{
			ID:          1,
			Status:      "completed",
			OrphanFiles: 2,
			UpdatedAt:   time.Unix(0, 0),
			Items: []models.AdminOrphanFileScanItem{
				orphanTestItem(t, first),
				orphanTestItem(t, second),
			},
		},
	}
	api := &API{orphanFileScanRepo: repo}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/system/orphan-files/latest?revision=1970-01-01T00:00:00Z", nil)

	api.AdminDeleteLatestOrphanFileScan(ctx)

	var resp apiEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Code != 0 {
		t.Fatalf("expected code=0, got=%d body=%s", resp.Code, rec.Body.String())
	}
	if resp.Data["status"] != "deleted" {
		t.Fatalf("expected deleted response, got=%v", resp.Data["status"])
	}
	if repo.deleteCalls != 1 || repo.deletedCount != 2 {
		t.Fatalf("unexpected delete calls/count: calls=%d deleted=%d", repo.deleteCalls, repo.deletedCount)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatalf("expected first file to be removed, stat err=%v", err)
	}
	if _, err := os.Stat(second); !os.IsNotExist(err) {
		t.Fatalf("expected second file to be removed, stat err=%v", err)
	}
}

func TestAdminDeleteLatestOrphanFileScanRejectsIncompleteScan(t *testing.T) {
	t.Parallel()

	repo := &orphanFileScanRepoStub{
		latest: models.AdminOrphanFileScan{
			ID:     1,
			Status: "running",
		},
	}
	api := &API{orphanFileScanRepo: repo}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/system/orphan-files/latest", nil)

	api.AdminDeleteLatestOrphanFileScan(ctx)

	var resp apiEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Code != 1070 {
		t.Fatalf("expected code=1070, got=%d body=%s", resp.Code, rec.Body.String())
	}
	if repo.deleteCalls != 0 {
		t.Fatalf("expected no delete call, got %d", repo.deleteCalls)
	}
}

func TestOrphanDeleteSkipsNewlyReferencedRotationOutput(t *testing.T) {
	dir := t.TempDir()
	active := filepath.Join(dir, "rotation-active.mp4")
	orphan := filepath.Join(dir, "orphan.mp4")
	for _, path := range []string{active, orphan} {
		if err := os.WriteFile(path, []byte("sample"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	snapshot := []models.AdminOrphanFileScanItem{orphanTestItem(t, active), orphanTestItem(t, orphan)}
	items := unreferencedOrphanItems(snapshot, map[string]struct{}{active: {}})
	deleted, err := deleteOrphanFileScanItems(items)
	if err != nil || deleted != 1 {
		t.Fatalf("deleted %d: %v", deleted, err)
	}
	if _, err = os.Stat(active); err != nil {
		t.Fatal("newly referenced output removed")
	}
	if _, err = os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatal("orphan not removed")
	}
}

func TestOrphanFileScanDeleteRevision(t *testing.T) {
	repo := repository.NewVideoRepository(adminMediaTestDB(t))
	ctx := context.Background()
	if err := repo.CompleteOrphanFileScan(ctx, 0, 0, 0, nil); err != nil {
		t.Fatal(err)
	}
	scan, err := repo.GetOrphanFileScan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	remove := func() (int64, error) { calls++; return 0, nil }
	if _, err = repo.DeleteOrphanFileScanFiles(ctx, scan.UpdatedAt.Add(-time.Second), remove); err == nil || calls != 0 {
		t.Fatal("过期确认不能进入文件处理")
	}
	if _, err = repo.DeleteOrphanFileScanFiles(ctx, scan.UpdatedAt, remove); err != nil || calls != 1 {
		t.Fatal(err, calls)
	}
	if _, err = repo.DeleteOrphanFileScanFiles(ctx, scan.UpdatedAt, remove); err == nil || calls != 1 {
		t.Fatal("同一版扫描最多处理一次")
	}
}
