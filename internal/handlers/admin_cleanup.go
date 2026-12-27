package handlers

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"video-server/internal/response"
)

type cleanupCandidate struct {
	path string
	info os.FileInfo
}

type cleanupPreview struct {
	files          []cleanupCandidate
	Count          int    `json:"candidate_count"`
	TotalBytes     int64  `json:"total_bytes"`
	OlderThanHours int    `json:"older_than_hours"`
	Revision       string `json:"revision"`
}

// 只返回范围摘要。确认时再次盘点，新增、重写或移除候选均要求重新预览。
func (a *API) cleanupCandidates(ctx context.Context, hours int) (cleanupPreview, error) {
	preview := cleanupPreview{OlderThanHours: hours}
	deadline := time.Now().Add(-time.Duration(hours) * time.Hour)
	digest := sha256.New()
	fmt.Fprintln(digest, hours)
	err := filepath.WalkDir(a.uploadTempDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.ModTime().Before(deadline) {
			preview.files = append(preview.files, cleanupCandidate{path, info})
			preview.TotalBytes += info.Size()
			fmt.Fprintf(digest, "%q %d %d\n", path, info.Size(), info.ModTime().UnixNano())
		}
		return nil
	})
	preview.Count = len(preview.files)
	preview.Revision = fmt.Sprintf("%x", digest.Sum(nil))
	return preview, err
}

// AdminPreviewSystemCleanup 只统计上传暂存目录，不执行清理。
func (a *API) AdminPreviewSystemCleanup(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	hours, err := strconv.Atoi(c.DefaultQuery("older_than_hours", "24"))
	if err != nil || hours < 1 || hours > int((1<<63-1)/time.Hour) {
		bad(c, "请指定有效的暂存小时数")
		return
	}
	preview, err := a.cleanupCandidates(c.Request.Context(), hours)
	if err != nil {
		response.Error(c, 1019, "无法完整读取上传暂存目录，请检查磁盘和目录权限")
		return
	}
	ok(c, preview)
}

// AdminSystemCleanup 只处理与已确认预览一致的普通文件，逐个跳过检查后变化的文件。
func (a *API) AdminSystemCleanup(c *gin.Context) {
	var req struct {
		OlderThanHours int    `json:"older_than_hours"`
		Revision       string `json:"revision"`
	}
	if c.ShouldBindJSON(&req) != nil || req.Revision == "" || req.OlderThanHours < 1 || req.OlderThanHours > int((1<<63-1)/time.Hour) {
		bad(c, "请先预览清理范围")
		return
	}
	preview, err := a.cleanupCandidates(c.Request.Context(), req.OlderThanHours)
	if err != nil || preview.Revision != req.Revision {
		response.Error(c, 1019, "暂存目录已变化或不可读，未执行清理，请重新预览")
		return
	}
	deleted := 0
	for _, f := range preview.files {
		if c.Request.Context().Err() != nil {
			break
		}
		current, err := os.Lstat(f.path)
		if err != nil || !os.SameFile(f.info, current) || !current.ModTime().Equal(f.info.ModTime()) || current.Size() != f.info.Size() {
			continue
		}
		if os.Remove(f.path) == nil {
			deleted++
		}
	}
	ok(c, gin.H{"deleted": deleted, "skipped": preview.Count - deleted, "older_than_hours": req.OlderThanHours})
}
