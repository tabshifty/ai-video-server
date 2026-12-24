package handlers

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
)

func TestMagnetResult(t *testing.T) {
	task := models.CloudDownloadTask{CloudOnly: true, Protocol: "magnet", Status: "completed", CloudFileID: "19", CloudParentID: "4", CloudUserID: "16", DeclaredName: "标题.mp4"}
	for _, tc := range []struct {
		label, want string
		change      func(*models.CloudDownloadTask)
	}{
		{"目录不按名字关联", "folder", func(t *models.CloudDownloadTask) {}},
		{"单文件", "video", func(t *models.CloudDownloadTask) { t.CloudFileCategory = 1; t.PickCode = "p" }},
		{"附件", "other", func(t *models.CloudDownloadTask) {
			t.CloudFileCategory = 1
			t.PickCode = "p"
			t.DeclaredName = "字幕.ass"
		}},
		{"父目录", "unknown", func(t *models.CloudDownloadTask) { t.CloudFileID = "4" }},
		{"缺账号", "unknown", func(t *models.CloudDownloadTask) { t.CloudUserID = "" }},
		{"未完成", "", func(t *models.CloudDownloadTask) { t.Status = "queued" }},
		{"已关联", "linked", func(t *models.CloudDownloadTask) { t.CloudPlaybackLinked = true }},
	} {
		t.Run(tc.label, func(t *testing.T) {
			v := task
			tc.change(&v)
			if got := magnetResult(v); got != tc.want {
				t.Fatal(got)
			}
		})
	}
}

func TestDriveActions(t *testing.T) {
	fake := &fakeBatchCloudDownloadService{}
	a := &API{cloudDownload: fake, drive: cloud.NewDrive(nil), driveTasks: repository.NewCloudDownloadRepository(nil)}
	r := gin.New()
	r.POST("/magnet", a.driveMagnetCreate)
	r.POST("/recycle", a.driveRecycle)
	for _, tc := range []struct{ path, body, want string }{
		{"/magnet", `{"link":"magnet:?xt=urn:btih:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`, `"status":"queued"`},
		{"/magnet", `{"link":"magnet:?xt=urn:btih:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","target":{"id":"0"}}`, "请重新选择 115 保存目录"},
		{"/recycle", `{"token":"unknown"}`, "请确认"},
		{"/recycle", `{"confirm":true,"file_id":"19"}`, "文件选择失效"},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body))
		r.ServeHTTP(rec, req)
		if body := rec.Body.String(); !strings.Contains(body, tc.want) || strings.Contains(body, "magnet:?") {
			t.Fatal(body)
		}
	}
}

func TestDriveMagnetTargetResponse(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	writeMagnet(c, models.CloudDownloadTask{Target: models.CloudTarget{ID: "9876543210123456789", Account: "12345678", Path: "我的云盘 / 原目录"}}, true)
	body := rec.Body.String()
	if !strings.Contains(body, `"target_path":"我的云盘 / 原目录"`) || !strings.Contains(body, `"reused":true`) || strings.Contains(body, "9876543210123456789") || strings.Contains(body, "12345678") {
		t.Fatal(body)
	}
}
