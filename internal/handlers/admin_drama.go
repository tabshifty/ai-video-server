package handlers

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/response"
)

const (
	maxDramaCoverBytes = 15 << 20
	maxDramaTitleRunes = 200
	maxDramaTags       = 10
	maxDramaTagRunes   = 30
)

var dramaCoverExts = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".webp": true,
}

func (a *API) AdminListDramas(c *gin.Context) {
	items, total, err := a.repo.ListDramas(c.Request.Context(), models.DramaListFilter{
		Keyword:  c.Query("keyword"),
		Status:   c.Query("status"),
		Page:     parsePage(c.Query("page"), 1),
		PageSize: parsePageSize(c.Query("page_size"), 20),
	})
	if err != nil {
		response.Error(c, 1201, err.Error())
		return
	}
	for i := range items {
		decorateDrama(&items[i])
	}
	ok(c, gin.H{
		"items": items,
		"total": total,
	})
}

func (a *API) AdminDramaDetail(c *gin.Context) {
	dramaID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid drama id")
		return
	}
	drama, err := a.repo.GetDrama(c.Request.Context(), dramaID)
	if err != nil {
		writeDramaError(c, err)
		return
	}
	episodes, err := a.repo.ListDramaEpisodes(c.Request.Context(), dramaID)
	if err != nil {
		response.Error(c, 1202, err.Error())
		return
	}
	decorateDrama(&drama)
	for i := range episodes {
		episodes[i].ThumbnailURL = episodeThumbnailURL(episodes[i])
	}
	ok(c, models.DramaDetail{Drama: drama, Episodes: episodes})
}

type dramaPayload struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Year        *int     `json:"year"`
	Region      string   `json:"region"`
	Tags        []string `json:"tags"`
	Status      string   `json:"status"`
}

func (p *dramaPayload) normalize() error {
	p.Title = strings.TrimSpace(p.Title)
	if p.Title == "" {
		return errors.New("标题不能为空")
	}
	if len([]rune(p.Title)) > maxDramaTitleRunes {
		return fmt.Errorf("标题不能超过 %d 个字符", maxDramaTitleRunes)
	}
	p.Description = strings.TrimSpace(p.Description)
	if len([]rune(p.Description)) > 2000 {
		return errors.New("简介不能超过 2000 个字符")
	}
	p.Region = strings.TrimSpace(p.Region)
	if len([]rune(p.Region)) > 60 {
		return errors.New("地区不能超过 60 个字符")
	}
	if p.Year != nil && (*p.Year < 1900 || *p.Year > 2100) {
		return errors.New("年份需在 1900 到 2100 之间")
	}
	switch p.Status {
	case "":
		p.Status = "ongoing"
	case "ongoing", "completed":
	default:
		return errors.New("状态只能是 ongoing 或 completed")
	}
	tags := make([]string, 0, len(p.Tags))
	seen := map[string]bool{}
	for _, raw := range p.Tags {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		if len([]rune(tag)) > maxDramaTagRunes {
			return fmt.Errorf("单个标签不能超过 %d 个字符", maxDramaTagRunes)
		}
		key := strings.ToLower(tag)
		if seen[key] {
			continue
		}
		seen[key] = true
		tags = append(tags, tag)
		if len(tags) > maxDramaTags {
			return fmt.Errorf("标签不能超过 %d 个", maxDramaTags)
		}
	}
	p.Tags = tags
	return nil
}

func (a *API) AdminCreateDrama(c *gin.Context) {
	var payload dramaPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		bad(c, "invalid payload")
		return
	}
	if err := payload.normalize(); err != nil {
		bad(c, err.Error())
		return
	}
	drama := models.Drama{
		Title:       payload.Title,
		Description: payload.Description,
		Year:        payload.Year,
		Region:      payload.Region,
		Tags:        payload.Tags,
		Status:      payload.Status,
	}
	if err := a.repo.CreateDrama(c.Request.Context(), &drama); err != nil {
		response.Error(c, 1203, err.Error())
		return
	}
	decorateDrama(&drama)
	ok(c, drama)
}

func (a *API) AdminUpdateDrama(c *gin.Context) {
	dramaID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid drama id")
		return
	}
	var payload dramaPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		bad(c, "invalid payload")
		return
	}
	if err := payload.normalize(); err != nil {
		bad(c, err.Error())
		return
	}
	drama := models.Drama{
		ID:          dramaID,
		Title:       payload.Title,
		Description: payload.Description,
		Year:        payload.Year,
		Region:      payload.Region,
		Tags:        payload.Tags,
		Status:      payload.Status,
	}
	if _, err := a.repo.UpdateDrama(c.Request.Context(), drama); err != nil {
		writeDramaError(c, err)
		return
	}
	current, err := a.repo.GetDrama(c.Request.Context(), dramaID)
	if err != nil {
		writeDramaError(c, err)
		return
	}
	decorateDrama(&current)
	ok(c, current)
}

func (a *API) AdminDeleteDrama(c *gin.Context) {
	dramaID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid drama id")
		return
	}
	episodes, err := a.repo.ListDramaEpisodes(c.Request.Context(), dramaID)
	if err != nil {
		writeDramaError(c, err)
		return
	}
	locks := make([]func(), 0, len(episodes))
	for _, episode := range episodes {
		unlock, lockErr := a.repo.LockVideoFiles(c.Request.Context(), episode.VideoID)
		if lockErr != nil {
			for _, release := range locks {
				release()
			}
			response.Error(c, 409, "有短剧集正在转码或处理中，请稍后重试")
			return
		}
		locks = append(locks, unlock)
	}
	defer func() {
		for _, release := range locks {
			release()
		}
	}()
	videoIDs, err := a.repo.DeleteDrama(c.Request.Context(), dramaID)
	if err != nil {
		writeDramaError(c, err)
		return
	}
	for _, videoID := range videoIDs {
		a.removeDramaVideoFiles(videoID)
	}
	if err := os.RemoveAll(filepath.Join(a.storageRoot, "dramas", dramaID.String())); err != nil {
		a.logger.Warn("delete drama cover dir failed", "drama_id", dramaID, "error", err)
	}
	ok(c, gin.H{"deleted": true, "deleted_episodes": len(videoIDs)})
}

func (a *API) AdminUploadDramaCover(c *gin.Context) {
	dramaID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid drama id")
		return
	}
	current, err := a.repo.GetDrama(c.Request.Context(), dramaID)
	if err != nil {
		writeDramaError(c, err)
		return
	}
	fileHeader, err := c.FormFile("file")
	if err != nil {
		bad(c, "file is required")
		return
	}
	if fileHeader.Size <= 0 || fileHeader.Size > maxDramaCoverBytes {
		bad(c, "封面不能超过 15 MB")
		return
	}
	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if !dramaCoverExts[ext] {
		bad(c, "封面仅支持 jpg、jpeg、png、webp")
		return
	}
	src, err := fileHeader.Open()
	if err != nil {
		response.Error(c, 1204, err.Error())
		return
	}
	defer src.Close()

	header := make([]byte, 512)
	n, err := io.ReadFull(src, header)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		response.Error(c, 1204, err.Error())
		return
	}
	if !strings.HasPrefix(http.DetectContentType(header[:n]), "image/") {
		bad(c, "文件内容不是图片")
		return
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		response.Error(c, 1204, err.Error())
		return
	}

	dir := filepath.Join(a.storageRoot, "dramas", dramaID.String())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		response.Error(c, 1205, err.Error())
		return
	}
	targetPath := filepath.Join(dir, "cover"+ext)
	dst, err := os.CreateTemp(dir, "cover-*")
	if err != nil {
		response.Error(c, 1205, err.Error())
		return
	}
	tempName := dst.Name()
	defer func() { _ = os.Remove(tempName) }()
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		response.Error(c, 1205, err.Error())
		return
	}
	if err := dst.Close(); err != nil {
		response.Error(c, 1205, err.Error())
		return
	}
	if err := replaceFileAtomic(tempName, targetPath); err != nil {
		response.Error(c, 1205, err.Error())
		return
	}
	if old := strings.TrimSpace(current.CoverPath); old != "" && !samePath(old, targetPath) {
		_ = os.Remove(old)
	}

	updatedAt, err := a.repo.SetDramaCover(c.Request.Context(), dramaID, targetPath)
	if err != nil {
		writeDramaError(c, err)
		return
	}
	drama := current
	drama.CoverPath = targetPath
	drama.UpdatedAt = updatedAt
	decorateDrama(&drama)
	ok(c, drama)
}

// DramaCover serves the drama cover publicly; covers are not sensitive.
func (a *API) DramaCover(c *gin.Context) {
	dramaID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid drama id")
		return
	}
	drama, err := a.repo.GetDrama(c.Request.Context(), dramaID)
	if err != nil {
		if errors.Is(err, repository.ErrDramaNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"msg": "drama not found"})
			return
		}
		response.Error(c, 1206, err.Error())
		return
	}
	coverPath := strings.TrimSpace(drama.CoverPath)
	if coverPath == "" {
		c.JSON(http.StatusNotFound, gin.H{"msg": "cover not found"})
		return
	}
	file, info, err := openLocalImageFile(c.Request.Context(), coverPath)
	if err != nil {
		writeLocalImageOpenError(c, err, "cover not found", "cover temporarily unavailable")
		return
	}
	defer file.Close()
	c.Header("Cache-Control", "private, max-age=60")
	serveOpenedLocalImage(c, coverPath, file, info)
}

func (a *API) AdminUpdateDramaEpisode(c *gin.Context) {
	dramaID, okDrama := parseUUID(c.Param("id"))
	videoID, okVideo := parseUUID(c.Param("video_id"))
	if !okDrama || !okVideo {
		bad(c, "invalid id")
		return
	}
	var req struct {
		Title string `json:"title"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		bad(c, "invalid payload")
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		bad(c, "标题不能为空")
		return
	}
	if len([]rune(title)) > maxDramaTitleRunes {
		bad(c, fmt.Sprintf("标题不能超过 %d 个字符", maxDramaTitleRunes))
		return
	}
	if err := a.repo.UpdateDramaEpisodeTitle(c.Request.Context(), dramaID, videoID, title); err != nil {
		writeDramaError(c, err)
		return
	}
	ok(c, gin.H{"video_id": videoID, "title": title})
}

func (a *API) AdminDeleteDramaEpisode(c *gin.Context) {
	dramaID, okDrama := parseUUID(c.Param("id"))
	videoID, okVideo := parseUUID(c.Param("video_id"))
	if !okDrama || !okVideo {
		bad(c, "invalid id")
		return
	}
	unlock, lockErr := a.repo.LockVideoFiles(c.Request.Context(), videoID)
	if lockErr != nil {
		response.Error(c, 409, "该集正在转码或处理中，请稍后重试")
		return
	}
	defer unlock()
	if err := a.repo.DeleteDramaEpisode(c.Request.Context(), dramaID, videoID); err != nil {
		writeDramaError(c, err)
		return
	}
	a.removeDramaVideoFiles(videoID)
	ok(c, gin.H{"deleted": true})
}

func (a *API) AdminCompactDramaEpisodes(c *gin.Context) {
	dramaID, okID := parseUUID(c.Param("id"))
	if !okID {
		bad(c, "invalid drama id")
		return
	}
	if err := a.repo.CompactDramaEpisodes(c.Request.Context(), dramaID); err != nil {
		writeDramaError(c, err)
		return
	}
	episodes, err := a.repo.ListDramaEpisodes(c.Request.Context(), dramaID)
	if err != nil {
		response.Error(c, 1207, err.Error())
		return
	}
	for i := range episodes {
		episodes[i].ThumbnailURL = episodeThumbnailURL(episodes[i])
	}
	ok(c, gin.H{"episodes": episodes})
}

func decorateDrama(d *models.Drama) {
	version := d.UpdatedAt.Unix()
	if version <= 0 {
		version = time.Now().Unix()
	}
	if strings.TrimSpace(d.CoverPath) == "" {
		d.CoverURL = ""
		return
	}
	d.CoverURL = fmt.Sprintf("/api/v1/dramas/%s/cover?v=%d", d.ID.String(), version)
}

func episodeThumbnailURL(e models.DramaEpisode) string {
	if strings.TrimSpace(e.ThumbnailPath) == "" {
		return ""
	}
	return fmt.Sprintf("/api/v1/videos/%s/thumbnail?v=%d", e.VideoID.String(), e.CreatedAt.Unix())
}

func writeDramaError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrDramaNotFound):
		response.Error(c, 404, "短剧不存在")
	case errors.Is(err, repository.ErrDramaEpisodeNotFound):
		response.Error(c, 404, "短剧集不存在")
	default:
		response.Error(c, 1200, err.Error())
	}
}

func samePath(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b)
}
