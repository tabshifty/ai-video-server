package handlers

import (
	"testing"
	"time"

	"video-server/internal/models"
)

func TestTVImportFileScope(t *testing.T) {
	task := models.CloudDownloadTask{Status: "completed", Protocol: "magnet", CloudOnly: true, CloudFileCategory: 1,
		CloudUserID: "91", CloudFileID: "43", CloudParentID: "2", PickCode: "test", DeclaredName: "第二季第九集.mkv", Target: models.CloudTarget{ID: "2", Account: "91"}}
	if file, err := tvMagnetResult(task, "91"); err != nil || !file.Valid() || file.Parent != "2" || time.Since(file.SeenAt) > time.Minute {
		t.Fatal("未识别单文件", err)
	}
	task.CloudFileCategory = 0
	if file, err := tvMagnetResult(task, "91"); err != nil || !file.Folder || file.ID != "43" {
		t.Fatal("未识别结果目录", err)
	}
	for _, f := range []func(*models.CloudDownloadTask){
		func(t *models.CloudDownloadTask) { t.CloudFileID = t.CloudParentID },
		func(t *models.CloudDownloadTask) { t.CloudParentID = "5"; t.CloudFileID = t.Target.ID },
		func(t *models.CloudDownloadTask) { t.CloudFileID = "0" },
		func(t *models.CloudDownloadTask) { t.CloudUserID = "27" },
		func(t *models.CloudDownloadTask) { t.Target.Account = "27" },
		func(t *models.CloudDownloadTask) { t.CloudParentID = "" },
		func(t *models.CloudDownloadTask) { t.CloudFileCategory = 9 },
		func(t *models.CloudDownloadTask) { t.CloudOnly = false },
		func(t *models.CloudDownloadTask) { t.Status = "failed" },
		func(t *models.CloudDownloadTask) { t.CloudParentID = ""; t.Target.ID = "" },
	} {
		bad := task
		f(&bad)
		if _, err := tvMagnetResult(bad, "91"); err == nil {
			t.Fatalf("错误导入 %+v", bad)
		}
	}
}
