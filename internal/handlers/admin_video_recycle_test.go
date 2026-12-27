package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"

	"video-server/internal/cloud"
	"video-server/internal/repository"
)

// 仅模拟本机浏览器协议，校验实际提交给 115 的父目录和单文件编号。
func videoRecycleBrowser(t *testing.T, writes *atomic.Int32) *cloud.Drive {
	t.Helper()
	detailID := regexp.MustCompile(`cid=([0-9]+)`)
	deleteID := regexp.MustCompile(`body.set\('fid\[0\]', "([0-9]+)"\)`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/json/version":
			_ = json.NewEncoder(w).Encode(gin.H{"Browser": "115Browser"})
		case "/json/list":
			_ = json.NewEncoder(w).Encode([]cloud.Target{{Type: "page", URL: cloud.PanPageURL, WebSocketDebuggerURL: "ws://" + r.Host + "/page"}})
		case "/page":
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			// 客户端完成会话后先断开连接，服务端仅清理残留的套接字。
			defer func() { _ = conn.CloseNow() }()
			var req struct {
				ID     int
				Params struct{ Expression string }
			}
			ctx := r.Context()
			for wsjson.Read(ctx, conn, &req) == nil {
				var out gin.H
				switch expr := req.Params.Expression; {
				case strings.Contains(expr, "USER_ID"):
					out = gin.H{"userId": "17", "loggedIn": true, "lixianKey": true, "download": true}
				case strings.Contains(expr, "category/get"):
					m := detailID.FindStringSubmatch(expr)
					if m == nil {
						t.Error("未核对文件编号")
						return
					}
					out = gin.H{"ok": true, "id": m[1], "parent": "42", "pick": "pc" + m[1]}
				case strings.Contains(expr, "webapi.115.com/rb/delete"):
					writes.Add(1)
					m := deleteID.FindStringSubmatch(expr)
					if m == nil || !strings.Contains(expr, `body.set('pid', "42")`) {
						t.Error("回收编号或父目录错误")
						return
					}
					switch m[1] {
					case "22", "24":
						out = gin.H{"state": true, "http_status": 200, "json_parsed": true}
					case "25":
						out = gin.H{"state": false, "http_status": 200, "json_parsed": true, "error": "private"}
					case "26":
						out = gin.H{"state": true, "http_status": 200, "json_parsed": false}
					default:
						t.Errorf("误回收文件 %s", m[1])
						return
					}
				default:
					t.Error("意外的 115 操作")
					return
				}
				if wsjson.Write(ctx, conn, gin.H{"id": req.ID, "result": gin.H{"result": gin.H{"value": out}}}) != nil {
					return
				}
			}
		}
	}))
	t.Cleanup(srv.Close)
	return cloud.NewDrive(cloud.NewClient(srv.URL, ""))
}

func TestAdminVideoRecycle(t *testing.T) {
	db := tvHTTPTestPool(t)
	ctx := context.Background()
	owner := uuid.New()
	var writes atomic.Int32
	api := &API{repo: repository.NewVideoRepository(db)}
	api.SetDrive(videoRecycleBrowser(t, &writes), repository.NewCloudDownloadRepository(db))
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("auth_user_id", owner) })
	r.GET("/videos", api.AdminVideos)
	r.DELETE("/videos/:id", api.AdminDeleteVideo)
	r.POST("/videos/batch-delete", api.AdminBatchDeleteVideos)
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	call := func(t *testing.T, method, path string, body any, success bool) string {
		t.Helper()
		b, err := json.Marshal(body)
		must(t, err)
		req := httptest.NewRequest(method, "/videos"+path, bytes.NewReader(b))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var response struct {
			Code int
			Data json.RawMessage
		}
		must(t, json.Unmarshal(rec.Body.Bytes(), &response))
		if (response.Code == 0) != success || strings.Contains(rec.Body.String(), "private") {
			t.Fatalf("响应不符 %s", rec.Body.String())
		}
		return string(response.Data)
	}
	add := func(t *testing.T, file string) string {
		t.Helper()
		f := cloud.DriveFile{Account: "17", ID: file, Pick: "pc" + file, Name: "视频" + file + ".mp4", Parent: "42"}
		id, _, err := api.repo.AddCloudVideo(ctx, nil, f, repository.CloudVideoInput{Type: "av"}, 0)
		must(t, err)
		return id.String()
	}
	check := func(t *testing.T, file, status string, linked bool) {
		t.Helper()
		var exists bool
		var got string
		must(t, db.QueryRow(ctx, `WITH source AS (SELECT account_id FROM video_cloud_sources WHERE file_id=$1)
SELECT EXISTS(SELECT FROM source), COALESCE((SELECT status FROM cloud_drive_recycle
 WHERE file_id=$1 AND account_id=COALESCE((SELECT account_id FROM source),'17')
 AND parent_id='42' AND requested_by=$2),'')`, file, owner).Scan(&exists, &got))
		if exists != linked || status != got {
			t.Fatalf("文件 %s 关联 %v 回收 %q", file, exists, got)
		}
	}

	t.Run("未勾选不回收", func(t *testing.T) {
		call(t, "DELETE", "/"+add(t, "20"), nil, true)
		call(t, "DELETE", "/"+add(t, "21")+"?recycle_cloud_file=false", nil, true)
		check(t, "20", "", false)
		check(t, "21", "", false)
		if writes.Load() != 0 {
			t.Fatal("未勾选时调用了回收")
		}
	})
	t.Run("转本地后仍能确认回收并补齐历史父目录", func(t *testing.T) {
		id := add(t, "22")
		_, err := db.Exec(ctx, "UPDATE video_cloud_sources SET localized=true,subtitle_parent='' WHERE video_id=$1", id)
		must(t, err)
		list := call(t, "GET", "", nil, true)
		if !strings.Contains(list, `"cloud_linked":true`) || strings.Contains(list, `"cloud_only":true`) || strings.Contains(list, "pc22") {
			t.Errorf("列表未正确区分播放与关联 %s", list)
		}
		data := call(t, "DELETE", "/"+id+"?recycle_cloud_file=true", nil, true)
		if !strings.Contains(data, `"cloud_recycled":true`) {
			t.Fatalf("未返回回收结果 %s", data)
		}
		check(t, "22", "deleted", false)
	})
	t.Run("混合批量只回收指定项并保留失败项", func(t *testing.T) {
		keep, move, fail := add(t, "23"), add(t, "24"), add(t, "25")
		local := uuid.NewString()
		_, err := db.Exec(ctx, "INSERT INTO videos(id,title,type,status) VALUES($1,'普通视频','movie','ready')", local)
		must(t, err)
		call(t, "POST", "/batch-delete", gin.H{"video_ids": []string{keep}, "recycle_cloud_video_ids": []string{move}}, false)
		check(t, "23", "", true)
		var result adminBatchDeleteResult
		data := call(t, "POST", "/batch-delete", gin.H{"video_ids": []string{fail, keep, local, move}, "recycle_cloud_video_ids": []string{move, fail}}, true)
		must(t, json.Unmarshal([]byte(data), &result))
		if result.SuccessCount != 3 || result.FailureCount != 1 || len(result.Results) != 4 ||
			result.Results[0].Deleted || !strings.Contains(result.Results[0].Message, "115") ||
			result.Results[1].CloudRecycled || result.Results[2].CloudRecycled || !result.Results[3].CloudRecycled {
			t.Errorf("批量结果 %s", data)
		}
		check(t, "23", "", false)
		check(t, "24", "deleted", false)
		check(t, "25", "failed", true)
	})
	t.Run("结果不明不重复发起回收", func(t *testing.T) {
		id := add(t, "26")
		start := writes.Load()
		for i := 0; i < 2; i++ {
			call(t, "DELETE", "/"+id+"?recycle_cloud_file=true", nil, false)
			check(t, "26", "deleting", true)
		}
		if writes.Load() != start+1 {
			t.Fatal("重复回收")
		}
	})
	t.Run("账号或文件不匹配时不回收不删视频", func(t *testing.T) {
		for _, tc := range []struct{ file, account, pick string }{{"27", "18", "pc27"}, {"28", "17", "old"}} {
			id := add(t, tc.file)
			_, err := db.Exec(ctx, "UPDATE video_cloud_sources SET account_id=$2,pick_code=$3 WHERE video_id=$1", id, tc.account, tc.pick)
			must(t, err)
			call(t, "DELETE", "/"+id+"?recycle_cloud_file=true", nil, false)
			check(t, tc.file, "failed", true)
		}
	})
	t.Run("回收参数有歧义或服务未启用时保留视频", func(t *testing.T) {
		id := add(t, "29")
		call(t, "DELETE", "/"+id+"?recycle_cloud_file=true&recycle_cloud_file=false", nil, false)
		call(t, "DELETE", "/"+id+"?recycle_cloud_file=invalid", nil, false)
		drive := api.drive
		api.drive = nil
		defer func() { api.drive = drive }()
		call(t, "DELETE", "/"+id+"?recycle_cloud_file=true", nil, false)
		check(t, "29", "", true)
		call(t, "DELETE", "/"+id, nil, true)
		check(t, "29", "", false)
	})
}
