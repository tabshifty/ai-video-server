package handlers

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/middleware"
	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/response"
)

func (a *API) SetDrive(d *cloud.Drive, t *repository.CloudDownloadRepository) {
	a.drive = d
	a.driveTasks = t
}

func (a *API) requireDrive(c *gin.Context) bool {
	if a.drive == nil || a.driveTasks == nil {
		response.Error(c, 503, "请启用 115 云下载并配置浏览器")
		return false
	}
	return true
}

func (a *API) driveBrowse(c *gin.Context) {
	if !a.requireDrive(c) {
		return
	}
	owner, _ := middleware.UserIDFromContext(c)
	dir, account := c.DefaultQuery("dir", "0"), ""
	if raw := c.Query("magnet_id"); raw != "" {
		t, ok := a.readDriveMagnet(c, raw)
		if !ok {
			return
		}
		if magnetResult(t) != "folder" {
			bad(c, "当前任务没有可浏览的结果目录")
			return
		}
		account = t.CloudUserID
		if !c.Request.URL.Query().Has("dir") {
			dir = t.CloudFileID
		}
	}
	page, err := a.drive.BrowseAccount(c.Request.Context(), owner, dir, strings.TrimSpace(c.Query("q")), parsePage(c.Query("page"), 1), account, c.Query("include_others") == "true")
	if err != nil {
		response.Error(c, 500, err.Error())
		return
	}
	c.Header("Cache-Control", "no-store")
	items, err := a.repo.CloudVideoEntries(c.Request.Context(), page.Items)
	if err != nil {
		response.Error(c, 500, "读取视频关联状态失败，请刷新重试")
		return
	}
	ok(c, gin.H{"items": items, "total": page.Total})
}

func (a *API) drivePreview(c *gin.Context) {
	if a.drive == nil {
		c.Status(503)
		return
	}
	owner, _ := middleware.UserIDFromContext(c)
	file, found := a.drive.PreviewFile(owner, c.Param("token"))
	if !found {
		c.Status(410)
		return
	}
	a.drivePart(c, file)
}

func (a *API) cloudVideoPart(c *gin.Context) {
	if a.drive == nil {
		a.cloudPlaybackError(c, "CLOUD_DISABLED", 503, nil)
		c.Status(503)
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.Status(400)
		return
	}
	file, err := a.repo.CloudSource(c.Request.Context(), id)
	if err != nil {
		a.cloudPlaybackError(c, "CLOUD_SOURCE", 404, err)
		c.Status(404)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Request = c.Request.WithContext(a.drive.Playback(c.Request.Context()))
	switch c.Param("part") {
	case "direct.json":
		playlist, err := a.drive.DirectTrack(c.Request.Context(), file, c.Query("quality"), c.Query("track"))
		if err != nil {
			a.cloudPlaybackError(c, "CLOUD_DIRECT", 502, err)
			c.Status(http.StatusBadGateway)
			return
		}
		ok(c, playlist)
	case "qualities.json":
		a.cloudQualities(c, file)
	case "original":
		a.cloudOriginal(c, file)
	default:
		a.drivePart(c, file)
	}
}

func (a *API) drivePart(c *gin.Context, file cloud.DriveFile) {
	c.Header("Cache-Control", "private, no-store")
	part := c.Param("part")
	idx := -1
	if part != "index.m3u8" {
		n, err := strconv.Atoi(strings.TrimSuffix(part, ".ts"))
		if err != nil || n < 0 || part != strconv.Itoa(n)+".ts" {
			c.Status(404)
			return
		}
		idx = n
	}
	p, b, err := a.drive.ReadPlaybackTrack(c.Request.Context(), file, idx, c.Query("quality"), c.Query("track"))
	if err != nil {
		if idx >= 0 && errors.Is(err, cloud.ErrSegmentTooLarge) {
			c.Header("X-Cloud-Error", "segment_too_large")
		}
		if c.Param("id") != "" {
			stage := "CLOUD_SEGMENT"
			if idx < 0 {
				stage = "CLOUD_PLAYLIST"
			}
			a.cloudPlaybackError(c, stage, 502, err)
		}
		c.Status(502)
		return
	}
	if idx < 0 {
		c.Data(200, "application/vnd.apple.mpegurl", []byte(p.Text))
		return
	}
	c.Header("Content-Type", "video/mp2t")
	http.ServeContent(c.Writer, c.Request, part, time.Time{}, bytes.NewReader(b))
}

func (a *API) driveImport(c *gin.Context) {
	if !a.requireDrive(c) {
		return
	}
	var in struct {
		repository.CloudVideoInput
		Token string `json:"token"`
		Task  int64  `json:"task_id"`
	}
	if c.ShouldBindJSON(&in) != nil || (in.Task > 0) == (in.Token != "") || (in.Type != "av" && in.Type != "movie") {
		bad(c, "请选择单个视频和入库类型")
		return
	}
	ctx := c.Request.Context()
	owner, _ := middleware.UserIDFromContext(c)
	f, found := a.drive.Selected(owner, in.Token)
	if in.Task > 0 {
		t, err := a.driveTasks.GetByID(ctx, in.Task)
		if err != nil || t.Protocol == models.CloudProtocolDrive || t.Status != models.CloudDownloadCompleted || t.CloudFileCategory != 1 || (t.CloudOnly && !t.DriveMagnet()) {
			bad(c, "请选择已完成且仍有云端源的单文件任务")
			return
		}
		f = taskDriveFile(t)
		found = f.Valid()
	}
	if !found {
		bad(c, "选择已过期或无可用的单文件标识，请从网盘重新选择")
		return
	}
	if err := a.drive.Check(ctx, f); err != nil {
		bad(c, err.Error())
		return
	}
	id, dup, err := a.repo.AddCloudVideo(ctx, &owner, f, in.CloudVideoInput, 0)
	if err != nil {
		response.Error(c, 409, "云端入库失败，请检查文件是否被清理、类型冲突或关联资料失效")
		return
	}
	ok(c, gin.H{"id": id, "duplicate": dup})
}

func (a *API) driveShortIngest(c *gin.Context) {
	if !a.requireDrive(c) || !a.requireCloudDownload(c) {
		return
	}
	owner, ok := middleware.UserIDFromContext(c)
	if !ok || owner == uuid.Nil {
		response.Error(c, 401, "请重新登录")
		return
	}
	var in struct {
		models.CloudIngestBatchInput
		Files []struct {
			Token string `json:"token"`
			Title string `json:"title"`
		} `json:"files"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if c.ShouldBindJSON(&in) != nil || len(in.Links) != 0 || len(in.Files) == 0 || len(in.Files) > models.CloudDownloadBatchLimit {
		bad(c, "请从 115 网盘选择 1 至 50 个视频")
		return
	}
	// 每个文件仅接收标题和选择令牌。失效的令牌按原位置返回失败，其他文件仍可入队。
	files := make([]cloud.DriveFile, len(in.Files))
	for i, item := range in.Files {
		if file, found := a.drive.Selected(owner, item.Token); found {
			files[i] = file
		}
		in.Links = append(in.Links, models.CloudIngestBatchLink{Title: item.Title})
	}
	if !a.confirmLocalBatch(c, nil, files) {
		return
	}
	batch, result, err := a.cloudDownload.SubmitDriveIngestBatch(c.Request.Context(), in.CloudIngestBatchInput, files, owner)
	if errors.Is(err, models.ErrCloudIngestBatchInvalidInput) {
		bad(c, err.Error())
		return
	}
	if err != nil {
		response.Error(c, 500, "创建本地入库批失败，请核对入库资料和任务列表")
		return
	}
	writeIngestBatch(c, batch, result)
}

func (a *API) driveBind(c *gin.Context) {
	if !a.requireDrive(c) {
		return
	}
	var in struct {
		Task  int64  `json:"task_id"`
		Token string `json:"token"`
	}
	if c.ShouldBindJSON(&in) != nil || in.Task <= 0 || in.Token == "" {
		bad(c, "请选择预入库任务和一个网盘文件")
		return
	}
	ctx := c.Request.Context()
	owner, _ := middleware.UserIDFromContext(c)
	file, found := a.drive.Selected(owner, in.Token)
	if !found {
		bad(c, "选择已过期，请从网盘重新选择")
		return
	}
	if err := a.drive.Check(ctx, file); err != nil {
		bad(c, err.Error())
		return
	}
	id, err := a.repo.BindPreIngest(ctx, owner, in.Task, file)
	if errors.Is(err, repository.ErrPreIngestSourceExists) {
		response.Error(c, 409, err.Error())
		return
	}
	if err != nil {
		response.Error(c, 409, "关联失败，请确认任务仍为失败或阻塞、视频仍待关联且文件可用")
		return
	}
	ok(c, gin.H{"id": id})
}

func (a *API) localizeVideo(c *gin.Context) {
	if !a.requireDrive(c) {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		bad(c, "视频标识无效")
		return
	}
	if err = a.repo.QueueCloudCopy(c.Request.Context(), id); err != nil {
		bad(c, err.Error())
		return
	}
	ok(c, gin.H{"queued": true})
}

func (a *API) cloudCover(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		bad(c, "视频标识无效")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxDramaCoverBytes+65536)
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		bad(c, "请选择 15 MB 以内的图片")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxDramaCoverBytes+1))
	ext := map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp"}[http.DetectContentType(data)]
	if err != nil || len(data) > maxDramaCoverBytes || ext == "" {
		bad(c, "封面仅支持 15 MB 以内的 JPEG、PNG 或 WebP")
		return
	}
	dir := filepath.Join(a.storageRoot, "videos", id.String())
	if os.MkdirAll(dir, 0755) != nil {
		bad(c, "无法创建目录")
		return
	}
	prefix, save := "cover-", a.repo.SetCloudCover
	if c.Query("source") == "frame" {
		prefix, save = "cloud-frame-", a.repo.SetCloudFrame
	}
	path := filepath.Join(dir, prefix+uuid.NewString()+"."+ext)
	err = os.WriteFile(path, data, 0644)
	if err == nil {
		err = save(c.Request.Context(), id, path)
	}
	if err != nil {
		os.Remove(path)
		if errors.Is(err, repository.ErrCloudFrameBlocked) {
			bad(c, err.Error())
			return
		}
		bad(c, "封面保存失败")
		return
	}
	ok(c, gin.H{"saved": true, "thumbnail_path": path})
}

func (a *API) driveFolders(c *gin.Context) {
	if !a.requireDrive(c) {
		return
	}
	page, err := a.drive.Folders(c.Request.Context(), c.DefaultQuery("dir", "0"), c.Query("account"), parsePage(c.Query("page"), 1))
	if err != nil {
		response.Error(c, 400, err.Error())
		return
	}
	c.Header("Cache-Control", "no-store")
	ok(c, page)
}

func (a *API) driveCreateFolder(c *gin.Context) {
	if !a.requireDrive(c) {
		return
	}
	var input struct{ Account, Parent, Name string }
	if c.ShouldBindJSON(&input) != nil {
		response.Error(c, 400, "文件夹参数无效")
		return
	}
	folder, err := a.drive.CreateFolder(c.Request.Context(), input.Account, input.Parent, input.Name)
	if err != nil {
		response.Error(c, 400, err.Error())
		return
	}
	ok(c, folder)
}
