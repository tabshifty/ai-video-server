package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"video-server/internal/models"
)

type taskOverviewStub struct {
	t    *testing.T
	fail string
}

func (s taskOverviewStub) AdminListTranscodingTasks(_ context.Context, status, videoID string, page, size int) ([]models.AdminTaskListItem, int, error) {
	if status != "running" || videoID != "" || page != 1 || size != 3 {
		s.t.Fatalf("概览读取参数错误 %q %q %d %d", status, videoID, page, size)
	}
	if s.fail == "列表" {
		return nil, 0, errors.New("列表不可用")
	}
	return []models.AdminTaskListItem{{ID: 7, VideoTitle: "测试影片", Error: "内部日志"}}, 5, nil
}

func (s taskOverviewStub) AdminTranscodeFailures(_ context.Context, videoID string) (models.TranscodeFailureSummary, error) {
	if videoID != "" || s.fail == "列表" {
		s.t.Fatal("不应读取单片摘要或在列表失败后继续查询")
	}
	if s.fail == "摘要" {
		return models.TranscodeFailureSummary{}, errors.New("摘要不可用")
	}
	return models.TranscodeFailureSummary{Unresolved: 2, Attempts: 8}, nil
}

func TestTaskOverviewRequiresLogin(t *testing.T) {
	router := gin.New()
	(&API{}).Register(router)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/tasks/overview", nil))
	var response struct{ Code int }
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || response.Code != 401 {
		t.Fatalf("未登录应拒绝读取任务概览 %s", rec.Body)
	}
}

func TestTaskOverview(t *testing.T) {
	for _, tc := range []struct{ name, fail string }{
		{"全库统计与记录分开返回", ""},
		{"列表不可用", "列表"},
		{"摘要不可用", "摘要"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/admin/tasks/overview?status=failed&page_size=99", nil)
			taskOverview(taskOverviewStub{t, tc.fail})(c)
			var result struct {
				Code int
				Data *struct {
					Items    []map[string]any
					Total    int                            `json:"total_count"`
					Failures models.TranscodeFailureSummary `json:"failure_summary"`
				}
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if tc.fail != "" {
				if result.Code != 1018 || result.Data == nil || result.Data.Items != nil {
					t.Fatalf("读取失败应明确报错 %s", rec.Body)
				}
				return
			}
			data := result.Data
			if result.Code != 0 || data == nil || data.Total != 5 || len(data.Items) != 1 ||
				data.Items[0]["video_title"] != "测试影片" || data.Items[0]["error"] != nil ||
				data.Failures.Unresolved != 2 {
				t.Fatalf("任务概览返回错误 %s", rec.Body)
			}
		})
	}
}
