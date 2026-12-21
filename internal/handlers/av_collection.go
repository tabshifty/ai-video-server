package handlers

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"video-server/internal/middleware"
	"video-server/internal/models"
	"video-server/internal/response"
)

// TVAVCollections 只返回目录卡片所需字段。
func (a *API) TVAVCollections(c *gin.Context) {
	page, size := parsePage(c.Query("page"), 1), parsePageSize(c.Query("page_size"), 24)
	list, err := a.repo.AVCollections(c.Request.Context(), true, "", "", page, size)
	if err != nil {
		response.Error(c, 2104, "加载 AV 合集失败")
		return
	}
	out := models.PageResult[models.TvCatalogWallItemDto]{Items: []models.TvCatalogWallItemDto{}, TotalCount: list.TotalCount, Page: page, PageSize: size}
	for _, item := range list.Items {
		out.Items = append(out.Items, models.TvCatalogWallItemDto{ID: item.ID.String(), Type: "av_collection", Title: item.Title, PosterURL: item.PosterURL, VideoCount: item.VideoCount})
	}
	ok(c, out)
}

// TVAVMembers 专用路径避免旧服务端忽略筛选后意外返回全库。
func (a *API) TVAVMembers(c *gin.Context) {
	id, valid := avCollectionID(c)
	if !valid {
		return
	}
	user, exists := middleware.UserIDFromContext(c)
	if !exists {
		response.Error(c, 401, "请登录")
		return
	}
	a.tvAVCards(c, user, &id, parsePage(c.Query("page"), 1), parsePageSize(c.Query("page_size"), 24))
}

// AVCollectionCover 返回登录可见的本地封面。
func (a *API) AVCollectionCover(c *gin.Context) {
	id, valid := avCollectionID(c)
	if !valid {
		return
	}
	role, _ := middleware.RoleFromContext(c)
	data, err := a.repo.AVCollectionCover(c.Request.Context(), id, role == "admin")
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "private, no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, http.DetectContentType(data), data)
}

func avCollectionID(c *gin.Context) (uuid.UUID, bool) {
	id, valid := parseUUID(c.Param("id"))
	if !valid || id == uuid.Nil {
		response.Error(c, 400, "合集编号无效")
		return uuid.Nil, false
	}
	return id, true
}

// AdminAVCollections 包含空合集和停用合集。
func (a *API) AdminAVCollections(c *gin.Context) {
	data, err := a.repo.AVCollections(c.Request.Context(), false, strings.TrimSpace(c.Query("q")), c.Query("active"), parsePage(c.Query("page"), 1), parsePageSize(c.Query("page_size"), 20))
	if err != nil {
		response.Error(c, 500, "读取合集失败")
		return
	}
	ok(c, data)
}

func validAVCover(in models.AVCollectionInput, creating bool) bool {
	switch in.CoverAction {
	case "", "auto":
		return in.CoverData == nil && in.CoverVideoID == nil
	case "video":
		return !creating && in.CoverData == nil && in.CoverVideoID != nil && *in.CoverVideoID != uuid.Nil
	case "upload":
		if in.CoverVideoID != nil || len(in.CoverData) > 2<<20 {
			return false
		}
		cfg, kind, err := image.DecodeConfig(bytes.NewReader(in.CoverData))
		if err != nil || (kind != "jpeg" && kind != "png") || cfg.Width > 4096 || cfg.Height > 4096 {
			return false
		}
		_, _, err = image.Decode(bytes.NewReader(in.CoverData))
		return err == nil
	default:
		return false
	}
}

// AdminSaveAVCollection 创建或修改合集及其封面。
func (a *API) AdminSaveAVCollection(c *gin.Context) {
	var id uuid.UUID
	if c.Request.Method == http.MethodPut {
		var valid bool
		id, valid = avCollectionID(c)
		if !valid {
			return
		}
	}
	var in models.AVCollectionInput
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 3<<20)
	if c.ShouldBindJSON(&in) != nil {
		response.Error(c, 400, "参数错误或封面过大")
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 120 || utf8.RuneCountInString(in.Description) > 2000 {
		response.Error(c, 400, "标题需为 1 至 120 字，简介最多 2000 字")
		return
	}
	if !validAVCover(in, id == uuid.Nil) {
		response.Error(c, 400, "请选择成员海报或不超过 2 MB、4096 × 4096 的 JPG、PNG 图片")
		return
	}
	saved, err := a.repo.SaveAVCollection(c.Request.Context(), id, in)
	if err != nil {
		response.Error(c, 500, "保存失败，请检查合集及封面影片是否仍然可用")
		return
	}
	ok(c, gin.H{"id": saved})
}

// AdminDeleteAVCollection 删除合集并保留原片。
func (a *API) AdminDeleteAVCollection(c *gin.Context) {
	id, valid := avCollectionID(c)
	if !valid {
		return
	}
	if err := a.repo.DeleteAVCollection(c.Request.Context(), id); err != nil {
		response.Error(c, 500, "删除合集失败")
		return
	}
	ok(c, gin.H{})
}

// AdminAVCandidates 搜索所有 AV 或当前成员。
func (a *API) AdminAVCandidates(c *gin.Context) {
	id, valid := avCollectionID(c)
	if !valid {
		return
	}
	out, err := a.repo.AVCandidates(c.Request.Context(), id, c.Query("members") == "1", strings.TrimSpace(c.Query("q")), c.Query("region"), strings.TrimSpace(c.Query("tag")), parsePage(c.Query("page"), 1), parsePageSize(c.Query("page_size"), 20))
	if err != nil {
		response.Error(c, 500, "查询影片失败")
		return
	}
	ok(c, out)
}

// AdminChangeAVMembers 批量追加或移出指定成员。
func (a *API) AdminChangeAVMembers(c *gin.Context) {
	id, valid := avCollectionID(c)
	if !valid {
		return
	}
	var in struct {
		Action string      `json:"action"`
		IDs    []uuid.UUID `json:"video_ids"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	if c.ShouldBindJSON(&in) != nil || len(in.IDs) == 0 || len(in.IDs) > 100 || (in.Action != "add" && in.Action != "remove") {
		response.Error(c, 400, "请选择 1 至 100 部影片和有效操作")
		return
	}
	if err := a.repo.ChangeAVMembers(c.Request.Context(), id, in.IDs, in.Action == "add"); err != nil {
		response.Error(c, 400, "更新失败，请刷新并检查合集和所选影片")
		return
	}
	ok(c, gin.H{})
}
