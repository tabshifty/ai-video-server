package handlers

import (
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"video-server/internal/models"
	"video-server/internal/repository"
	"video-server/internal/services"
)

func (a *API) AVImage(c *gin.Context) {
	id, valid := parseUUID(c.Param("id"))
	if !valid {
		c.Status(404)
		return
	}
	image, valid := parseUUID(c.Param("image"))
	if !valid {
		c.Status(404)
		return
	}
	kind := a.repo.AVMediaKind(c.Request.Context(), id, image)
	if kind == "" {
		c.Status(404)
		return
	}
	c.Header("Cache-Control", "private, max-age=86400")
	c.Header("X-Content-Type-Options", "nosniff")
	if kind == "cover" && c.Query("variant") == models.AVPortraitVariant {
		if path, err := a.scrapeSvc.AVPortraitPath(c.Request.Context(), image); err == nil {
			c.File(path)
			return
		}
		// 缓存盘暂不可写时仍能显示原图，避免长期缓存降级结果。
		c.Header("Cache-Control", "private, no-store")
	}
	if kind == "trailer" {
		c.Header("Content-Type", "video/mp4")
	}
	c.File(a.scrapeSvc.AVMediaPath(image, kind))
}

func (a *API) AVJobs(c *gin.Context) {
	ctx := c.Request.Context()
	if c.Request.Method == "GET" {
		jobs, e := a.repo.AVJobs(ctx)
		if e != nil {
			bad(c, "无法读取任务")
			return
		}
		ok(c, jobs)
		return
	}
	var in struct {
		IDs        []uuid.UUID
		Mode, Site string
		Commit     bool
	}
	if c.ShouldBindJSON(&in) != nil || len(in.IDs) < 1 || len(in.IDs) > 100 || !slices.Contains([]string{"fc2_missing", "missing", "refresh", "retry", "preview", "preview_retry"}, in.Mode) {
		bad(c, "请选择 1 至 100 部影片及操作方式")
		return
	}
	batch := uuid.New()
	var rows []gin.H
	seen := map[uuid.UUID]bool{}
	for _, id := range in.IDs {
		p, sites, e := a.scrapeSvc.AVPlan(ctx, a.repo, id, in.Mode, in.Site)
		msg := "待抓取"
		switch {
		case e == services.ErrLTXAVOnly:
			msg = e.Error()
		case e != nil:
			msg = "请核对番号、类型和发布状态"
		case p.ID != uuid.Nil && seen[p.ID]:
			msg = "同一发行，复用结果"
		case len(sites) == 0:
			msg = "无需抓取"
		case in.Commit:
			if e = a.repo.EnqueueAV(ctx, id, batch, in.Mode, in.Site); e != nil {
				msg = "入队失败"
			} else {
				msg = "已排队或已有任务"
			}
		}
		if in.Commit && msg != "入队失败" && msg != "已排队或已有任务" {
			if a.repo.SkipAV(ctx, id, batch, in.Mode, msg) != nil {
				msg = "入队失败"
			}
		}
		if e == nil {
			seen[p.ID] = true
		}
		rows = append(rows, gin.H{"id": id, "code": p.Code, "sites": sites, "message": msg})
	}
	ok(c, rows)
}

func (a *API) AVProfile(c *gin.Context) {
	ctx := c.Request.Context()
	id, valid := parseUUID(c.Param("id"))
	if !valid {
		bad(c, "视频编号无效")
		return
	}
	name, e := a.repo.AVFilename(ctx, id)
	if e != nil {
		bad(c, "仅支持已发布的 AV 视频")
		return
	}
	p, e := a.repo.AVProfile(ctx, id)
	if e != nil {
		bad(c, "读取资料失败")
		return
	}
	if c.Request.Method == "GET" {
		if q := c.Query("review_job"); q != "" {
			job, err := strconv.ParseInt(q, 10, 64)
			if err != nil || job <= 0 {
				bad(c, "无效任务")
				return
			}
			options := a.scrapeSvc.AVDateChoices(p, job)
			if len(options) == 0 {
				bad(c, "当前发行没有该任务的日期候选，请刷新资料")
				return
			}
			ok(c, gin.H{
				"profile": p.ID, "revision": p.Revision, "code": services.AVLookupCode(p, name),
				"date": p.Fields["release_date"], "locked": p.Locks["release_date"],
				"versions": len(p.Versions), "choices": options,
			})
			return
		}
		code := p.Code
		if code == "" {
			code = services.RecognizeAVCode(name)
		}
		if c.Query("code") != "" {
			code = services.RecognizeAVCode(c.Query("code"))
		}
		matches, e := a.repo.AVMatches(ctx, code)
		if e != nil {
			bad(c, "查询发行失败")
			return
		}
		actors, e := a.repo.ListVideoActors(ctx, id)
		if e != nil {
			bad(c, "读取演员失败")
			return
		}
		original := services.AVLookupCode(p, name)
		if c.Query("code") != "" {
			original = services.OriginalAVCode(c.Query("code"))
		}
		for i := range matches {
			matches[i] = services.AVMediaView(matches[i])
		}
		ok(c, gin.H{"stashdb_enabled": a.scrapeSvc.StashDBEnabled(), "profile": services.AVMediaView(p), "code": code, "original_code": original, "matches": matches, "actors": actors})
		return
	}
	var in struct {
		Action, Code, Field, Site, Name, MediaKey string
		JobID                                     int64 `json:"job_id"`
		Date                                      string
		Choice                                    int
		SelectionKey                              string `json:"selection_key"`
		TargetRevision                            int64  `json:"target_revision"`
		Target, From, Profile                     uuid.UUID
		Index                                     int
		Separate, Crop, Confirm                   bool
		Revision                                  int64
		Fields, Sources                           map[string]string
		Locks                                     map[string]bool
		Orders                                    map[string][]string
	}
	if c.ShouldBindJSON(&in) != nil {
		bad(c, "参数无效")
		return
	}
	if p.ID != in.Profile || p.Revision != in.Revision {
		bad(c, "资料已变化，请刷新")
		return
	}
	if in.Action == "adopt" {
		warning, err := a.scrapeSvc.AdoptAVSelection(ctx, a.repo, id, p, services.AVSelection{
			Key: in.SelectionKey, Code: in.Code, Fields: in.Fields,
			Target: in.Target, TargetRevision: in.TargetRevision, Separate: in.Separate,
		})
		if err != nil {
			bad(c, err.Error())
			return
		}
		ok(c, gin.H{"warning": warning})
		return
	}
	if in.Action == "link" || in.Action == "unlink" {
		code := services.RecognizeAVCode(in.Code)
		if in.Action == "unlink" {
			code = ""
		} else if code == "" {
			bad(c, "请填写唯一有效的番号")
			return
		}
		_, e = a.repo.LinkAVOriginal(ctx, id, code, in.Target, in.Separate, services.OriginalAVCode(in.Code))
		if e != nil {
			bad(c, "关联失败，请重新查询并核对同号发行")
			return
		}
		ok(c, true)
		return
	}
	if p.ID == uuid.Nil {
		bad(c, "请先关联发行")
		return
	}
	if p.Fields == nil {
		p.Fields = map[string]string{}
	}
	if p.Sources == nil {
		p.Sources = map[string]string{}
	}
	switch in.Action {
	case "confirm_date":
		warning, err := a.scrapeSvc.ConfirmAVDate(ctx, a.repo, id, p, in.JobID, in.Date, in.Site, in.Index)
		if err != nil {
			bad(c, err.Error())
			return
		}
		ok(c, gin.H{"warning": warning})
		return
	case "aggregate":
		p.Orders = in.Orders
		p.Locks = in.Locks
		services.AggregateAV(&p)
		ok(c, services.AVMediaView(p))
		return
	case "save":
		if value, provided := in.Fields["poster_url"]; provided {
			resolved, found := services.AVPosterValue(p, value)
			if !found {
				bad(c, "海报来源已变化，请刷新")
				return
			}
			in.Fields["poster_url"] = resolved
		}
		p.Orders = in.Orders
		proposal := models.AVProfile{Code: p.Code, AVContent: models.AVContent{Orders: in.Orders}, History: p.History}
		services.AggregateAV(&proposal)
		for _, key := range services.AVFields {
			if value, provided := in.Fields[key]; provided && value != p.Fields[key] {
				if p.Locks[key] && in.Locks[key] {
					bad(c, "请先解锁字段")
					return
				}
				p.Fields[key] = value
				p.Sources[key] = "手动"
				if value == proposal.Fields[key] && in.Sources[key] == proposal.Sources[key] {
					p.Sources[key] = in.Sources[key]
				}
				for _, x := range p.History {
					if x.Site == in.Sources[key] && x.Fields[key] == value {
						p.Sources[key] = x.Site
						break
					}
				}
			}
		}
		p.Locks = in.Locks
	case "translate":
		out, e := a.scrapeSvc.AVTranslate(ctx, a.repo, in.Field, p.Fields[in.Field], strings.Split(p.Fields["actors"], "、")...)
		if e != nil {
			bad(c, e.Error())
			return
		}
		ok(c, gin.H{"text": out})
		return
	case "download":
		var added []models.AVArtwork
		if in.JobID > 0 {
			added, e = a.scrapeSvc.AVChoiceMedia(ctx, p, in.JobID, in.Site, in.Choice, in.Field, in.Index, in.Crop, in.MediaKey)
		} else {
			added, e = a.scrapeSvc.AVProfileMedia(ctx, p, in.Site, in.Field, in.Index, in.Crop, in.MediaKey)
		}
		if e != nil {
			if in.Field == "trailer_url" {
				bad(c, "预告片缓存失败，仅支持不超过 64 MiB 的 MP4 直链，请检查来源及代理")
			} else {
				bad(c, "图片下载或解码失败，请检查来源及代理")
			}
			return
		}
		if len(added) == 0 {
			ok(c, true)
			return
		}
		p.Artwork = append(p.Artwork, added...)
		if e = a.repo.SaveAV(ctx, p); e != nil {
			for _, art := range added {
				os.Remove(a.scrapeSvc.AVMediaPath(art.ID, art.Kind))
			}
			bad(c, "保存失败，请刷新")
			return
		}
		ok(c, true)
		return
	case "cover", "trailer":
		if !slices.ContainsFunc(p.Artwork, func(art models.AVArtwork) bool {
			if art.ID != in.Target {
				return false
			}
			if in.Action == "trailer" {
				return art.Kind == "trailer"
			}
			return art.Kind == "poster" || art.Kind == "cover"
		}) {
			bad(c, "缓存资源不存在")
			return
		}
		p.Fields[in.Action] = in.Target.String()
	case "actor":
		if !slices.Contains(strings.Split(p.Fields["actors"], "、"), in.Name) || in.Name == "" {
			bad(c, "演员不在发行资料中")
			return
		}
		actor, e := a.repo.GetActorByName(ctx, in.Name)
		if repository.IsNotFound(e) {
			if !in.Confirm {
				ok(c, models.AdminActor{Name: in.Name, Source: "新建"})
				return
			}
			if in.Target != uuid.Nil {
				bad(c, "演员身份已变化")
				return
			}
			actor, e = a.repo.CreateActor(ctx, models.AdminActorInput{Name: in.Name, Source: "scrape_av", Active: true})
		} else if actor.ID != in.Target && in.Confirm {
			bad(c, "演员身份已变化")
			return
		}
		if e != nil || !actor.Active || strings.Contains(actor.Source, "tmdb") || actor.Source == "scrape_movie" {
			bad(c, "请核对同名演员")
			return
		}
		if !in.Confirm {
			ok(c, actor)
			return
		}
		ids := []uuid.UUID{actor.ID}
		if e = a.repo.LinkAVActors(ctx, id, ids); e != nil {
			bad(c, "关联演员失败")
			return
		}
		warning := ""
		if e = a.scrapeSvc.CompleteAVActor(ctx, actor); e != nil {
			warning = "头像暂未补全，可在演员管理中补充"
		}
		a.confirmedAVActors(c, id, actor.ID, warning)
		return
	case "merge":
		actors, e := a.repo.ListVideoActors(ctx, id)
		if e != nil || !slices.ContainsFunc(actors, func(v models.AdminVideoActor) bool { return v.ID == in.From }) {
			bad(c, "请选择已关联的演员")
			return
		}
		names, e := a.repo.MergeAVActor(ctx, in.From, in.Target, in.Confirm)
		if e != nil {
			bad(c, "无法合并，请检查演员及关联类型")
			return
		}
		if !in.Confirm {
			ok(c, names)
			return
		}
		a.confirmedAVActors(c, id, in.Target, "")
		return
	default:
		bad(c, "未知操作")
		return
	}
	if e = a.repo.SaveAV(ctx, p); e != nil {
		bad(c, "资料保存失败，请刷新")
		return
	}
	ok(c, true)
}

// 关联与合并已经独立提交。只返回当前视频实际关联的演员，头像失败不撤销关联。
func (a *API) confirmedAVActors(c *gin.Context, video, target uuid.UUID, warning string) {
	actors, err := a.repo.ListVideoActors(c.Request.Context(), video)
	if err != nil || !slices.ContainsFunc(actors, func(actor models.AdminVideoActor) bool { return actor.ID == target }) {
		bad(c, "无法确认最新演员关联，请刷新资料核对")
		return
	}
	ok(c, gin.H{"actors": actors, "avatar_warning": warning})
}
