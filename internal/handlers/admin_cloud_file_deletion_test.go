package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/models"
)

type fakeCloudFileDeletionService struct {
	task    models.CloudDownloadTask
	err     error
	calls   int
	gotID   int64
	gotIDs  []int64
	gotUser *uuid.UUID
}

func (f *fakeCloudFileDeletionService) DeleteCloudFile(_ context.Context, taskID int64, requestedBy *uuid.UUID) (models.CloudDownloadTask, error) {
	f.calls++
	f.gotID = taskID
	f.gotIDs = append(f.gotIDs, taskID)
	f.gotUser = requestedBy
	return f.task, f.err
}

func newCloudFileDeletionTestRouter(svc cloudFileDeletionService) *gin.Engine {
	api := &API{cloudDownload: &fakeBatchCloudDownloadService{}, cloudFileDeletion: svc}
	router := gin.New()
	router.POST("/cloud-downloads/:id/cloud-file/delete", api.AdminCloudDownloadDeleteCloudFile)
	return router
}

func doCloudFileDeletionRequest(t *testing.T, router *gin.Engine, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestAdminCloudDeleteFileRequiresConfirmation(t *testing.T) {
	t.Parallel()

	fake := &fakeCloudFileDeletionService{}
	router := newCloudFileDeletionTestRouter(fake)
	rec := doCloudFileDeletionRequest(t, router, "/cloud-downloads/7/cloud-file/delete", `{}`)
	if got := decodeCloudImportEnvelope(t, rec).Code; got != 400 {
		t.Fatalf("code = %d, want 400; body=%s", got, rec.Body.String())
	}
	if fake.calls != 0 {
		t.Fatalf("service calls = %d, want 0", fake.calls)
	}
}

func TestAdminCloudDeleteFileRejectsInvalidID(t *testing.T) {
	t.Parallel()

	fake := &fakeCloudFileDeletionService{}
	router := newCloudFileDeletionTestRouter(fake)
	rec := doCloudFileDeletionRequest(t, router, "/cloud-downloads/not-a-number/cloud-file/delete", `{"confirm":true}`)
	if got := decodeCloudImportEnvelope(t, rec).Code; got != 400 {
		t.Fatalf("code = %d, want 400", got)
	}
	if fake.calls != 0 {
		t.Fatalf("service calls = %d, want 0", fake.calls)
	}
}

func TestAdminCloudDeleteFileReturnsTask(t *testing.T) {
	t.Parallel()

	fake := &fakeCloudFileDeletionService{task: models.CloudDownloadTask{
		ID:     7,
		Status: models.CloudDownloadCompleted,
		FileDeletion: &models.CloudDownloadFileDeletionSummary{
			Status: models.CloudFileDeleted,
		},
	}}
	router := newCloudFileDeletionTestRouter(fake)
	rec := doCloudFileDeletionRequest(t, router, "/cloud-downloads/7/cloud-file/delete", `{"confirm":true}`)
	envelope := decodeCloudImportEnvelope(t, rec)
	if envelope.Code != 0 {
		t.Fatalf("code = %d, want 0; body=%s", envelope.Code, rec.Body.String())
	}
	if fake.calls != 1 || fake.gotID != 7 {
		t.Fatalf("calls=%d taskID=%d", fake.calls, fake.gotID)
	}
}

func TestAdminCloudDeleteFileMapsErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "not found", err: models.ErrCloudFileDeleteNotFound, want: 404},
		{name: "not completed", err: models.ErrCloudFileDeleteNotCompleted, want: 409},
		{name: "in progress", err: models.ErrCloudFileDeleteInProgress, want: 409},
		{name: "unavailable", err: models.ErrCloudFileDeleteUnavailable, want: 409},
		{name: "已关联云盘播放", err: models.ErrCloudFileDeleteReferenced, want: 409},
		{name: "local missing", err: models.ErrCloudFileDeleteLocalMissing, want: 410},
		{name: "browser down", err: models.ErrCloudFileDeleteBrowserDown, want: 503},
		{name: "login required", err: models.ErrCloudFileDeleteLoginRequired, want: 503},
		{name: "timeout", err: models.ErrCloudFileDeleteTimeout, want: 504},
		{name: "115 rejected", err: models.ErrCloudFileDeleteFailed, want: 502},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeCloudFileDeletionService{err: tc.err}
			router := newCloudFileDeletionTestRouter(fake)
			rec := doCloudFileDeletionRequest(t, router, "/cloud-downloads/7/cloud-file/delete", `{"confirm":true}`)
			if got := decodeCloudImportEnvelope(t, rec).Code; got != tc.want {
				t.Fatalf("code = %d, want %d; body=%s", got, tc.want, rec.Body.String())
			}
		})
	}
}

func TestCloudFileDeletionRouteIsRegistered(t *testing.T) {
	t.Parallel()

	api := &API{
		cloudDownload:     &fakeBatchCloudDownloadService{},
		cloudFileDeletion: &fakeCloudFileDeletionService{},
	}
	router := gin.New()
	api.Register(router)
	for _, route := range router.Routes() {
		if route.Method == http.MethodPost && route.Path == "/api/v1/admin/cloud-downloads/:id/cloud-file/delete" {
			return
		}
	}
	t.Fatalf("cloud file deletion route is not registered")
}

func TestAdminCloudDeleteFileReturns503WhenDisabled(t *testing.T) {
	t.Parallel()

	api := &API{cloudDownload: &fakeBatchCloudDownloadService{}}
	router := gin.New()
	router.POST("/cloud-downloads/:id/cloud-file/delete", api.AdminCloudDownloadDeleteCloudFile)
	rec := doCloudFileDeletionRequest(t, router, "/cloud-downloads/7/cloud-file/delete", `{"confirm":true}`)
	if got := decodeCloudImportEnvelope(t, rec).Code; got != 503 {
		t.Fatalf("code = %d, want 503", got)
	}
}

func newCloudFileDeletionBatchTestRouter(svc cloudFileDeletionService) *gin.Engine {
	api := &API{cloudDownload: &fakeBatchCloudDownloadService{}, cloudFileDeletion: svc}
	router := gin.New()
	router.POST("/cloud-downloads/batch/cloud-file-delete", api.AdminCloudDownloadBatchDeleteCloudFile)
	return router
}

func doCloudFileDeletionBatchRequest(t *testing.T, router *gin.Engine, taskIDs []int64, confirm bool) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]any{"task_ids": taskIDs, "confirm": confirm})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/cloud-downloads/batch/cloud-file-delete", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestAdminCloudBatchDeleteFileRequiresConfirmation(t *testing.T) {
	t.Parallel()

	fake := &fakeCloudFileDeletionService{}
	router := newCloudFileDeletionBatchTestRouter(fake)
	rec := doCloudFileDeletionBatchRequest(t, router, []int64{7, 8}, false)
	if got := decodeCloudImportEnvelope(t, rec).Code; got != 400 {
		t.Fatalf("code = %d, want 400; body=%s", got, rec.Body.String())
	}
	if fake.calls != 0 {
		t.Fatalf("service calls = %d, want 0", fake.calls)
	}
}

func TestAdminCloudBatchDeleteFileRejectsEmptyAndOversizedBatches(t *testing.T) {
	t.Parallel()

	fake := &fakeCloudFileDeletionService{}
	router := newCloudFileDeletionBatchTestRouter(fake)
	if got := decodeCloudImportEnvelope(t, doCloudFileDeletionBatchRequest(t, router, nil, true)).Code; got != 400 {
		t.Fatalf("empty batch code = %d, want 400", got)
	}
	oversized := make([]int64, models.CloudFileDeletionBatchLimit+1)
	for i := range oversized {
		oversized[i] = int64(i + 1)
	}
	if got := decodeCloudImportEnvelope(t, doCloudFileDeletionBatchRequest(t, router, oversized, true)).Code; got != 400 {
		t.Fatalf("oversized batch code = %d, want 400", got)
	}
	if fake.calls != 0 {
		t.Fatalf("service calls = %d, want 0", fake.calls)
	}
}

func TestAdminCloudBatchDeleteFileDeduplicatesAndReturnsPerTaskResults(t *testing.T) {
	t.Parallel()

	fake := &fakeCloudFileDeletionService{task: models.CloudDownloadTask{
		ID:     7,
		Status: models.CloudDownloadCompleted,
		FileDeletion: &models.CloudDownloadFileDeletionSummary{
			Status: models.CloudFileDeleted,
		},
	}}
	router := newCloudFileDeletionBatchTestRouter(fake)
	rec := doCloudFileDeletionBatchRequest(t, router, []int64{7, 7, 8}, true)
	envelope := decodeCloudImportEnvelope(t, rec)
	if envelope.Code != 0 {
		t.Fatalf("code = %d, want 0; body=%s", envelope.Code, rec.Body.String())
	}
	if fake.calls != 2 {
		t.Fatalf("service calls = %d, want 2", fake.calls)
	}
	if len(fake.gotIDs) != 2 || fake.gotIDs[0] != 7 || fake.gotIDs[1] != 8 {
		t.Fatalf("task ids = %v, want [7 8]", fake.gotIDs)
	}
	var result models.CloudDownloadFileDeletionBatchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &struct {
		Data *models.CloudDownloadFileDeletionBatchResult `json:"data"`
	}{Data: &result}); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if result.Summary.Total != 2 || result.Summary.Deleted != 2 || result.Summary.Failed != 0 {
		t.Fatalf("summary = %+v", result.Summary)
	}
	if len(result.Items) != 2 || result.Items[0].TaskID != 7 || result.Items[1].TaskID != 8 {
		t.Fatalf("items = %+v", result.Items)
	}
}

func TestAdminCloudBatchDeleteFileExplainsPlaybackProtection(t *testing.T) {
	router := newCloudFileDeletionBatchTestRouter(&fakeCloudFileDeletionService{err: models.ErrCloudFileDeleteReferenced})
	rec := doCloudFileDeletionBatchRequest(t, router, []int64{7}, true)
	if !bytes.Contains(rec.Body.Bytes(), []byte("已关联云盘播放")) {
		t.Fatalf("批量清理未提示播放关联：%s", rec.Body.String())
	}
}

func TestAdminCloudBatchDeleteFileKeepsPerTaskFailure(t *testing.T) {
	t.Parallel()

	fake := &fakeCloudFileDeletionService{err: models.ErrCloudFileDeleteBrowserDown}
	router := newCloudFileDeletionBatchTestRouter(fake)
	rec := doCloudFileDeletionBatchRequest(t, router, []int64{7, 8}, true)
	if got := decodeCloudImportEnvelope(t, rec).Code; got != 0 {
		t.Fatalf("code = %d, want 0; body=%s", got, rec.Body.String())
	}
	if fake.calls != 2 {
		t.Fatalf("service calls = %d, want 2", fake.calls)
	}
	var result models.CloudDownloadFileDeletionBatchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &struct {
		Data *models.CloudDownloadFileDeletionBatchResult `json:"data"`
	}{Data: &result}); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if result.Summary.Total != 2 || result.Summary.Failed != 2 || result.Summary.Deleted != 0 {
		t.Fatalf("summary = %+v", result.Summary)
	}
	for _, item := range result.Items {
		if item.Status != models.CloudFileBatchFailed || item.Message == "" {
			t.Fatalf("failed item = %+v", item)
		}
	}
}

func TestAdminCloudBatchDeleteFileReturns503WhenDisabled(t *testing.T) {
	t.Parallel()

	api := &API{cloudDownload: &fakeBatchCloudDownloadService{}}
	router := gin.New()
	router.POST("/cloud-downloads/batch/cloud-file-delete", api.AdminCloudDownloadBatchDeleteCloudFile)
	rec := doCloudFileDeletionBatchRequest(t, router, []int64{7}, true)
	if got := decodeCloudImportEnvelope(t, rec).Code; got != 503 {
		t.Fatalf("code = %d, want 503", got)
	}
}

func TestCloudFileDeletionBatchRouteIsRegistered(t *testing.T) {
	t.Parallel()

	api := &API{
		cloudDownload:     &fakeBatchCloudDownloadService{},
		cloudFileDeletion: &fakeCloudFileDeletionService{},
	}
	router := gin.New()
	api.Register(router)
	for _, route := range router.Routes() {
		if route.Method == http.MethodPost && route.Path == "/api/v1/admin/cloud-downloads/batch/cloud-file-delete" {
			return
		}
	}
	t.Fatalf("cloud file deletion batch route is not registered")
}
