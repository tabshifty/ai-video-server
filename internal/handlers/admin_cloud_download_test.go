package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

type fakeBatchCloudDownloadService struct {
	result     models.CloudDownloadBatchResult
	err        error
	links      []string
	filter     models.CloudDownloadFilter
	archiveIDs []int64
	archived   bool

	ingestInput  models.CloudIngestBatchInput
	ingestBatch  models.CloudIngestBatch
	ingestResult models.CloudDownloadBatchResult
	ingestErr    error
}

func (f *fakeBatchCloudDownloadService) SubmitMagnet(_ context.Context, link string, _ models.CloudTarget, _ *uuid.UUID) (models.CloudDownloadTask, bool, error) {
	f.links = append(f.links, link)
	return models.CloudDownloadTask{ID: 12, Status: "queued", SourceURL: link}, true, f.err
}

func (f *fakeBatchCloudDownloadService) Submit(context.Context, *uuid.UUID, string, *uuid.UUID, string) (models.CloudDownloadTask, bool, error) {
	return models.CloudDownloadTask{}, false, nil
}

func (f *fakeBatchCloudDownloadService) SubmitBatch(_ context.Context, links []string, _ *uuid.UUID) (models.CloudDownloadBatchResult, error) {
	f.links = append([]string(nil), links...)
	return f.result, f.err
}

func (f *fakeBatchCloudDownloadService) Retry(context.Context, int64) (models.CloudDownloadTask, error) {
	return models.CloudDownloadTask{}, nil
}

func (f *fakeBatchCloudDownloadService) Redownload(_ context.Context, id int64) (models.CloudDownloadTask, error) {
	return models.CloudDownloadTask{ID: id, Status: models.CloudDownloadPending}, f.err
}

func (f *fakeBatchCloudDownloadService) ForceRetry(context.Context, int64) (models.CloudDownloadTask, error) {
	return models.CloudDownloadTask{}, f.err
}

func (f *fakeBatchCloudDownloadService) List(_ context.Context, filter models.CloudDownloadFilter, _, _ int) ([]models.CloudDownloadTask, int, error) {
	f.filter = filter
	return nil, 0, nil
}

func (f *fakeBatchCloudDownloadService) SetArchived(_ context.Context, ids []int64, archived bool) (int64, error) {
	f.archiveIDs, f.archived = ids, archived
	return int64(len(ids)), f.err
}

func (f *fakeBatchCloudDownloadService) SubmitIngestBatch(_ context.Context, input models.CloudIngestBatchInput, _ *uuid.UUID) (models.CloudIngestBatch, models.CloudDownloadBatchResult, error) {
	f.ingestInput = input
	return f.ingestBatch, f.ingestResult, f.ingestErr
}

func (f *fakeBatchCloudDownloadService) SubmitDriveIngestBatch(ctx context.Context, input models.CloudIngestBatchInput, files []cloud.DriveFile, owner uuid.UUID) (models.CloudIngestBatch, models.CloudDownloadBatchResult, error) {
	return f.SubmitIngestBatch(ctx, input, &owner)
}

func (f *fakeBatchCloudDownloadService) StatusByHashes(context.Context, []string) (map[string]models.CloudDownloadStatus, error) {
	return map[string]models.CloudDownloadStatus{}, nil
}

func (f *fakeBatchCloudDownloadService) BrowserState(context.Context) cloud.State {
	return cloud.State{}
}

func (f *fakeBatchCloudDownloadService) LoginQR(context.Context) (string, error) {
	return "", nil
}

func newBatchTestRouter(svc cloudDownloadService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	api := &API{cloudDownload: svc}
	router := gin.New()
	router.POST("/batch", api.AdminCloudDownloadBatchCreate)
	return router
}

func postBatch(t *testing.T, router *gin.Engine, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/batch", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestAdminCloudDownloadBatchCreateKeepsEmptyEntries(t *testing.T) {
	fake := &fakeBatchCloudDownloadService{
		result: models.CloudDownloadBatchResult{
			Items: []models.CloudDownloadBatchItem{
				{Link: "", Status: models.CloudBatchInvalid},
				{Link: "ed2k://|file|a.mkv|1|0123456789abcdef0123456789abcdef|/", Status: models.CloudBatchSubmitted},
			},
			Summary: models.CloudDownloadBatchSummary{Total: 2, Submitted: 1, Invalid: 1},
		},
	}
	router := newBatchTestRouter(fake)

	rec := postBatch(t, router, `{"links":["","ed2k://|file|a.mkv|1|0123456789abcdef0123456789abcdef|/"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("http status = %d, want 200", rec.Code)
	}
	var envelope struct {
		Code int                             `json:"code"`
		Data models.CloudDownloadBatchResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if envelope.Code != 0 {
		t.Fatalf("code = %d, msg = %s", envelope.Code, rec.Body.String())
	}
	if len(fake.links) != 2 || fake.links[0] != "" {
		t.Fatalf("service links = %#v, want the empty entry preserved", fake.links)
	}
	if envelope.Data.Summary.Total != 2 || envelope.Data.Summary.Invalid != 1 {
		t.Fatalf("summary = %+v", envelope.Data.Summary)
	}
}

func TestAdminCloudDownloadBatchCreateAcceptsFifty(t *testing.T) {
	fake := &fakeBatchCloudDownloadService{}
	router := newBatchTestRouter(fake)
	links := make([]string, models.CloudDownloadBatchLimit)
	for index := range links {
		links[index] = "ed2k://|file|a.mkv|1|0123456789abcdef0123456789abcdef|/"
	}
	body, err := json.Marshal(map[string]any{"links": links})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	rec := postBatch(t, router, string(body))
	var envelope struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if envelope.Code != 0 {
		t.Fatalf("code = %d, want 0", envelope.Code)
	}
	if len(fake.links) != models.CloudDownloadBatchLimit {
		t.Fatalf("service links = %d, want %d", len(fake.links), models.CloudDownloadBatchLimit)
	}
}

func TestAdminCloudDownloadBatchCreateReturns503WhenDisabled(t *testing.T) {
	router := newBatchTestRouter(nil)

	rec := postBatch(t, router, `{"links":["ed2k://|file|a.mkv|1|0123456789abcdef0123456789abcdef|/"]}`)
	var envelope struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if envelope.Code != 503 {
		t.Fatalf("code = %d, want 503", envelope.Code)
	}
}

func TestAdminCloudDownloadBatchCreateRejectsEmptyAndOversizedRequests(t *testing.T) {
	fake := &fakeBatchCloudDownloadService{}
	router := newBatchTestRouter(fake)

	rec := postBatch(t, router, `{"links":[]}`)
	var envelope struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode empty response: %v", err)
	}
	if envelope.Code != 400 {
		t.Fatalf("empty links code = %d, want 400", envelope.Code)
	}
	if len(fake.links) != 0 {
		t.Fatalf("service called for empty links: %#v", fake.links)
	}

	links := make([]string, models.CloudDownloadBatchLimit+1)
	body, err := json.Marshal(map[string]any{"links": links})
	if err != nil {
		t.Fatalf("marshal oversized request: %v", err)
	}
	rec = postBatch(t, router, string(body))
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode oversized response: %v", err)
	}
	if envelope.Code != 400 {
		t.Fatalf("oversized links code = %d, want 400", envelope.Code)
	}
	if len(fake.links) != 0 {
		t.Fatalf("service called for oversized links: %#v", fake.links)
	}
}

func TestAdminCloudDownloadBatchCreateMapsServiceError(t *testing.T) {
	fake := &fakeBatchCloudDownloadService{err: errors.New("database down")}
	router := newBatchTestRouter(fake)

	rec := postBatch(t, router, `{"links":["ed2k://|file|a.mkv|1|0123456789abcdef0123456789abcdef|/"]}`)
	var envelope struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if envelope.Code != 500 {
		t.Fatalf("code = %d, want 500", envelope.Code)
	}
}

func newIngestBatchTestRouter(svc cloudDownloadService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	api := &API{cloudDownload: svc}
	router := gin.New()
	router.POST("/ingest-batches", api.AdminCloudDownloadIngestBatchCreate)
	return router
}

func postIngestBatch(t *testing.T, router *gin.Engine, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/ingest-batches", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestAdminCloudDownloadIngestBatchCreateForwardsInput(t *testing.T) {
	fake := &fakeBatchCloudDownloadService{
		ingestBatch: models.CloudIngestBatch{ID: uuid.MustParse("22222222-2222-4222-8222-222222222222")},
		ingestResult: models.CloudDownloadBatchResult{
			Items: []models.CloudDownloadBatchItem{
				{Link: "ed2k://|file|a.mkv|1|0123456789abcdef0123456789abcdef|/", Status: models.CloudBatchSubmitted},
				{Link: "ed2k://|file|b.unknownext|1|0123456789abcdef0123456789abcdee|/", Status: models.CloudBatchSubmitted, Forced: true},
			},
			Summary: models.CloudDownloadBatchSummary{Total: 2, Submitted: 2, Forced: 1},
		},
	}
	router := newIngestBatchTestRouter(fake)

	rec := postIngestBatch(t, router, `{
		"title_mode":"filename",
		"video_type":"short",
		"links":[
			{"link":"ed2k://|file|a.mkv|1|0123456789abcdef0123456789abcdef|/","title":"A"},
			{"link":"ed2k://|file|b.unknownext|1|0123456789abcdef0123456789abcdee|/","title":"B","forced":true}
		]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("http status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if fake.ingestInput.TitleMode != models.CloudIngestTitleFilename {
		t.Fatalf("title_mode = %q", fake.ingestInput.TitleMode)
	}
	if len(fake.ingestInput.Links) != 2 || !fake.ingestInput.Links[1].Forced {
		t.Fatalf("forced link not forwarded: %+v", fake.ingestInput.Links)
	}
	if !strings.Contains(rec.Body.String(), "22222222") {
		t.Fatalf("batch id missing from response: %s", rec.Body.String())
	}
}

func TestAdminCloudDownloadIngestBatchCreateRejectsEmptyLinks(t *testing.T) {
	router := newIngestBatchTestRouter(&fakeBatchCloudDownloadService{})
	// 业务错误走 {code,msg,data} 信封，HTTP 仍是 200。
	rec := postIngestBatch(t, router, `{"links":[]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("http status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"code":400`) {
		t.Fatalf("want business code 400, got %s", rec.Body.String())
	}
}

func TestAdminCloudDownloadRedownload(t *testing.T) {
	for _, tc := range []struct {
		id   string
		err  error
		code int
	}{
		{"0", nil, 400},
		{"17", models.ErrCloudDownloadNotFound, 404},
		{"17", models.ErrCloudDownloadNotRetryable, 409},
		{"17", models.ErrCloudLocalFileExists, 409},
		{"17", nil, 0},
	} {
		api := &API{cloudDownload: &fakeBatchCloudDownloadService{err: tc.err}}
		router := gin.New()
		router.POST("/:id/redownload", api.AdminCloudDownloadRedownload)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/"+tc.id+"/redownload", nil))
		var envelope struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil || envelope.Code != tc.code {
			t.Fatalf("id=%s error=%v status=%d body=%s", tc.id, tc.err, rec.Code, rec.Body.String())
		}
		if tc.code == 0 && !strings.Contains(rec.Body.String(), `"id":17`) {
			t.Fatal(rec.Body.String())
		}
	}
}

func TestAdminCloudDownloadArchive(t *testing.T) {
	fake := &fakeBatchCloudDownloadService{}
	api := &API{cloudDownload: fake}
	router := gin.New()
	router.GET("/list", api.AdminCloudDownloadList)
	router.POST("/batch", api.AdminCloudDownloadArchive)
	for _, body := range []string{
		`{"task_ids":[1]}`, `{"task_ids":[],"archived":true}`,
		`{"task_ids":[1,-1],"archived":true}`,
		`{"task_ids":[` + strings.Repeat("1,", 100) + `1],"archived":true}`,
	} {
		if rec := postBatch(t, router, body); decodeCloudImportEnvelope(t, rec).Code != 400 || fake.archiveIDs != nil {
			t.Fatalf("归档参数校验失败 %s", rec.Body.String())
		}
	}
	for _, archived := range []bool{true, false} {
		body, err := json.Marshal(gin.H{"task_ids": []int64{7, 8}, "archived": archived})
		if err != nil {
			t.Fatal(err)
		}
		rec := postBatch(t, router, string(body))
		if decodeCloudImportEnvelope(t, rec).Code != 0 || len(fake.archiveIDs) != 2 || fake.archived != archived || !bytes.Contains(rec.Body.Bytes(), []byte(`"updated_count":2`)) {
			t.Fatalf("归档操作失败 %s", rec.Body.String())
		}
	}
	id := uuid.New()
	list := func(query string) int {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/list"+query, nil))
		return decodeCloudImportEnvelope(t, rec).Code
	}
	if list("?archived=true&status=failed&ingest_batch_id="+id.String()) != 0 || !fake.filter.Archived || fake.filter.Status != "failed" || fake.filter.IngestBatchID == nil || *fake.filter.IngestBatchID != id {
		t.Fatalf("归档筛选未传递 %+v", fake.filter)
	}
	if list("?q=%20Movie%25_1%20&archived=true") != 0 || fake.filter.Filename != "Movie%_1" || !fake.filter.Archived {
		t.Fatalf("文件名与归档联合筛选失败 %+v", fake.filter)
	}
	if list("?q="+strings.Repeat("片", 201)) != 400 || list("?q=%00") != 400 || list("?q=%FF") != 400 {
		t.Fatal("应拒绝过长或无效的文件名")
	}
	if list("") != 0 || fake.filter.Archived || list("?archived=invalid") != 400 {
		t.Fatal("默认范围或非法归档参数处理不正确")
	}
}
