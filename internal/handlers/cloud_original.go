package handlers

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"video-server/internal/cloud"
)

func (a *API) cloudQualities(c *gin.Context, file cloud.DriveFile) {
	// 双端接口超时为 8 秒。为原画探测预留有限时间，单路失败仍返回可用档位。
	ctx, cancel := context.WithTimeout(c.Request.Context(), 6*time.Second)
	defer cancel()
	online := make(chan []cloud.Quality, 1)
	go func() {
		list, _ := a.drive.Qualities(ctx, file)
		online <- list
	}()
	original := false
	if src, err := a.drive.Original(ctx, file); err == nil {
		body, e := src.Open(ctx, 0, 0)
		if e == nil {
			defer body.Close()
			if n, e := io.Copy(io.Discard, body); e == nil && n == 1 {
				original = true
			}
		} else if ctx.Err() == nil {
			a.drive.InvalidateOriginal(file, src)
		}
	}
	var list []cloud.Quality
	select {
	case list = <-online:
	case <-ctx.Done():
		// 时间耗尽时仍保留已经完成的在线查询。
		select {
		case list = <-online:
		default:
		}
	}
	if original {
		list = append(list, cloud.Quality{ID: "original", Label: "原画（原文件）"})
	}
	if len(list) == 0 {
		c.Status(502)
		return
	}
	ok(c, list)
}

func originalRange(raw string, size int64) (int64, int64, bool) {
	if raw == "" {
		return 0, size - 1, size > 0
	}
	spec, ok := strings.CutPrefix(raw, "bytes=")
	if !ok {
		return 0, 0, false
	}
	left, right, found := strings.Cut(spec, "-")
	if !found {
		return 0, 0, false
	}
	start, end := int64(0), size-1
	if right != "" {
		n, err := strconv.ParseUint(right, 10, 63)
		if err != nil {
			return 0, 0, false
		}
		if left == "" {
			start = max(size-int64(n), 0)
		} else {
			end = min(end, int64(n))
		}
	}
	if left != "" {
		n, err := strconv.ParseUint(left, 10, 63)
		if err != nil {
			return 0, 0, false
		}
		start = int64(n)
	}
	return start, end, (left != "" || right != "") && start <= end
}

func (a *API) cloudOriginal(c *gin.Context, file cloud.DriveFile) {
	ctx := c.Request.Context()
	src, err := a.drive.Original(ctx, file)
	if err != nil {
		c.Status(502)
		return
	}
	size := src.Size
	raw := c.GetHeader("Range")
	start, end, valid := originalRange(raw, size)
	c.Header("Accept-Ranges", "bytes")
	if !valid || len(c.Request.Header.Values("Range")) > 1 {
		c.Header("Content-Range", fmt.Sprintf("bytes */%d", size))
		c.Status(416)
		return
	}
	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(file.Name)))
	if !strings.HasPrefix(contentType, "video/") {
		contentType = "application/octet-stream"
	}
	headers := func() {
		c.Header("Content-Type", contentType)
		c.Header("Content-Length", strconv.FormatInt(end-start+1, 10))
		if raw != "" {
			c.Header("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, size))
			c.Status(206)
		} else {
			c.Status(200)
		}
	}
	if c.Request.Method == http.MethodHead {
		headers()
		return
	}
	// 限制单次上游读取，取消拖动即终止。只在失效时按已写字节续取一次。
	const chunk = 8 << 20
	refreshed := false
	for pos := start; pos <= end && ctx.Err() == nil; {
		if src.Expired() {
			src, err = a.drive.Original(ctx, file)
			if err != nil || src.Size != size {
				break
			}
		}
		last := pos + min(end-pos, int64(chunk-1))
		body, readErr := src.Open(ctx, pos, last)
		if readErr == nil {
			if pos == start {
				headers()
			}
			n, e := io.CopyN(c.Writer, body, last-pos+1)
			body.Close()
			pos += n
			if e == nil {
				continue
			}
			if e != io.EOF && e != io.ErrUnexpectedEOF {
				return
			}
		}
		if refreshed || ctx.Err() != nil {
			break
		}
		refreshed = true
		a.drive.InvalidateOriginal(file, src)
		src, err = a.drive.Original(ctx, file)
		if err != nil || src.Size != size {
			break
		}
	}
	if !c.Writer.Written() {
		c.Status(502)
	}
}
