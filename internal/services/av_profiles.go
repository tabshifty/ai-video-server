package services

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
	"video-server/internal/repository"
)

var AVFields = []string{"title", "overview", "release_date", "actors", "tags", "poster_url", "studio", "series", "publisher", "directors", "runtime", "rating", "distribution_date"}

func avValues(v any) string {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case []string:
		return strings.Join(val, "、")
	case []any:
		var out []string
		for _, x := range val {
			if t, ok := x.(string); ok {
				out = append(out, t)
			}
		}
		return strings.Join(out, "、")
	}
	return ""
}

func avFields(c avScrapeCandidate) map[string]string {
	sanitizeAVCandidate(&c)
	fields := map[string]string{"code": c.Code, "external_id": c.ExternalID, "title": c.Title, "overview": c.Overview, "poster_url": c.PosterURL, "thumb_url": c.ThumbURL, "release_date": c.ReleaseDate, "actors": avValues(c.Actors)}
	for _, k := range []string{"original_title", "studio", "series", "publisher", "directors", "runtime", "rating", "distribution_date", "content_id", "category", "selection_reason", "trailer_url", "tags", "genres", "samples", "stills", "screenshots", "sample_images", "fanart", "extrafanart"} {
		if val := avValues(c.Raw[k]); val != "" {
			fields[k] = val
		}
	}
	if fields["tags"] == "" {
		fields["tags"] = fields["genres"]
	}
	return fields
}

func latestAV(p models.AVProfile, successOnly bool) map[string]models.AVSnapshot {
	out := map[string]models.AVSnapshot{}
	for _, item := range p.History {
		if _, ok := out[item.Site]; !ok && (!successOnly || item.Result == "成功") {
			out[item.Site] = item
		}
	}
	return out
}

func AVPending(p models.AVProfile, sites []string, mode, site string) []string {
	latest := latestAV(p, false)
	var out []string
	for _, name := range sites {
		x, ok := latest[name]
		switch mode {
		case "fc2_missing":
			if !fc2NeedsSite(p, name) {
				continue
			}
		case "retry", "preview_retry":
			if !ok || x.Result == "成功" || site != "" && site != name {
				continue
			}
		case "refresh", "preview":
			if site != "" && site != name {
				continue
			}
		default:
			if ok && x.Result == "成功" && time.Since(x.At) < 30*24*time.Hour {
				continue
			}
		}
		out = append(out, name)
	}
	return out
}

func AggregateAV(p *models.AVProfile) {
	if p.Fields == nil {
		p.Fields = map[string]string{}
	}
	if p.Sources == nil {
		p.Sources = map[string]string{}
	}
	latest := latestAV(*p, true)
	var names []string
	for name := range latest {
		names = append(names, name)
	}
	slices.Sort(names)
	var candidates []avScrapeCandidate
	for _, name := range names {
		f := latest[name].Fields
		candidates = append(candidates, avScrapeCandidate{Source: name, Code: p.Code, Title: f["title"], Overview: cleanAVField("overview", f["overview"]), PosterURL: cleanAVField("poster_url", f["poster_url"]), ReleaseDate: f["release_date"], Actors: strings.Split(f["actors"], "、")})
	}
	merged, _ := mergeAVCandidatesByField(candidates, p.Code, p.Code)
	best, _ := merged.Raw["field_sources"].(map[string]string)
	for _, field := range AVFields {
		if p.Locks[field] || p.Sources[field] == "手动" {
			continue
		}
		order, custom := p.Orders[field]
		if !custom {
			order = names
			if first := best[field]; first != "" {
				order = append([]string{first}, names...)
			}
		}
		var values, sources []string
		for _, name := range order {
			value := cleanAVField(field, latest[name].Fields[field])
			if value == "" {
				continue
			}
			if field != "actors" && field != "tags" {
				values = []string{value}
				sources = []string{name}
				break
			}
			for _, v := range strings.Split(value, "、") {
				if v = strings.TrimSpace(v); v != "" && !slices.Contains(values, v) {
					values = append(values, v)
					if !slices.Contains(sources, name) {
						sources = append(sources, name)
					}
				}
			}
		}
		if len(values) > 0 {
			p.Fields[field] = strings.Join(values, "、")
			p.Sources[field] = strings.Join(sources, "、")
		} else if p.Sources[field] != "" && cleanAVField(field, p.Fields[field]) == "" {
			delete(p.Fields, field)
			delete(p.Sources, field)
		}
	}
	finalizeAVFields(p)
	for field, adopted := range p.Adopted {
		if p.Locks[field] || p.Sources[field] == "手动" {
			continue
		}
		if p.Sources[field] == "javstash" || p.Sources[field] == avTitleFallback {
			if p.Fields[field] == adopted.Source && adopted.Translated != "" {
				p.Fields[field] = adopted.Translated
				continue
			}
			if p.Fields[field] == adopted.Translated {
				continue
			}
		}
		delete(p.Adopted, field)
	}
}

const avTitleFallback = "标题兜底"

// 仅在发布前补齐，避免单站标题参与简介评分或阻止后续补抓。
func finalizeAVFields(p *models.AVProfile) bool {
	changed := false
	for _, key := range []string{"overview", "actors"} {
		if p.Locks[key] || p.Sources[key] == "手动" {
			continue
		}
		old, source := p.Fields[key], p.Sources[key]
		value := cleanAVField(key, old)
		if key == "overview" && (value == "" || source == avTitleFallback) {
			value, source = strings.TrimSpace(p.Fields["title"]), avTitleFallback
		}
		if value == "" {
			source = ""
		}
		if old == value && p.Sources[key] == source {
			continue
		}
		if value == "" {
			delete(p.Fields, key)
			delete(p.Sources, key)
		} else {
			p.Fields[key], p.Sources[key] = value, source
		}
		changed = true
	}
	return changed
}

var ErrLTXAVOnly = errors.New("请在 LTX 资源库补刮 JAVStash")

func (s *ScraperService) AVPlan(ctx context.Context, r *repository.VideoRepository, id uuid.UUID, mode, site string) (models.AVProfile, []string, error) {
	if owned, err := r.IsLTXVideo(ctx, id); err != nil {
		return models.AVProfile{}, nil, err
	} else if owned {
		return models.AVProfile{}, nil, ErrLTXAVOnly
	}
	return s.avPlan(ctx, r, id, mode, site, &westernInput{})
}

func (s *ScraperService) avPlan(ctx context.Context, r *repository.VideoRepository, id uuid.UUID, mode, site string, w *westernInput) (models.AVProfile, []string, error) {
	v, e := r.GetVideoByID(ctx, id)
	if e != nil || v.Type != "av" || v.Status != "ready" {
		return models.AVProfile{}, nil, errors.New("仅支持已发布的 AV 视频")
	}
	p, e := r.AVProfile(ctx, id)
	if e != nil {
		return p, nil, e
	}
	if mode != "fc2_missing" {
		*w, e = s.westernInput(ctx, r, v, site)
		if e != nil {
			return p, nil, e
		}
		if len(w.sites) > 0 {
			// 首次识别失败或需要确认时没有发行，也没有历史快照可用于重试。
			if p.ID == uuid.Nil {
				return p, w.sites, nil
			}
			w.sites = AVPending(p, w.sites, mode, site)
			return p, w.sites, nil
		}
	}
	if westernSceneCode.MatchString(p.Code) {
		// 来源 ID 只在对应的云端识别路径使用，不能作为普通番号向其它站点检索。
		return p, nil, nil
	}
	if p.OriginalCode == "" {
		name, e := r.AVFilename(ctx, id)
		if e != nil {
			return p, nil, e
		}
		p.OriginalCode = AVLookupCode(p, name)
		if p.ID == uuid.Nil {
			p.Code = RecognizeAVCode(name)
		}
		if p.Code == "" && !AmbiguousAVCode(name) {
			p.Code = RecognizeAVCode(v.Title)
			p.OriginalCode = OriginalAVCode(v.Title)
		}
		if p.Code == "" {
			return p, nil, errors.New("请手动确认番号")
		}
	}
	category := avSiteCategoryFromVideo(v, p.Code)
	if mode == "fc2_missing" {
		if fc2GroupKey(AVLookupCode(p, "")) == "" {
			return p, nil, nil
		}
		category = avSiteCategoryFC2
	}
	plan, e := s.resolveAVSearchPlan(ctx, p.Code, AVPreviewOptions{SiteCategory: category})
	if e != nil {
		return p, nil, e
	}
	sites := plan.Sources
	if site != "" {
		if !slices.Contains(plan.Config.EnabledSites, site) {
			return p, nil, errors.New("站点未启用")
		}
		sites = []string{site}
	}
	return p, AVPending(p, sites, mode, site), nil
}

func (s *ScraperService) scanSite(ctx context.Context, p models.AVProfile, site string) models.AVSnapshot {
	query := AVLookupCode(p, "")
	return s.readAVSite(ctx, query, site).match(p, query)
}

type avSiteScan struct {
	snapshot models.AVSnapshot
	hits     []avScrapeCandidate
}

func (s *ScraperService) readAVSite(ctx context.Context, query, site string) avSiteScan {
	x := models.AVSnapshot{Site: site, Result: "没有匹配", Fields: map[string]string{}}
	plan, e := s.resolveAVSearchPlan(ctx, query, AVPreviewOptions{SiteSource: site})
	if e != nil {
		x.Result = "站点配置异常"
		return avSiteScan{snapshot: x}
	}
	plan.RawOnly = true
	hits, trace, e := s.searchAVCandidatesWithTrace(ctx, query, 6, plan)
	if q, ok := trace["search_queries"].([]string); ok {
		x.Fields["queries"] = strings.Join(q, "、")
	}
	if e != nil {
		x.Result = avSiteFailure(e)
		return avSiteScan{snapshot: x}
	}
	return avSiteScan{snapshot: x, hits: hits}
}

// 一次只将一站与最新发行资料比对，避免并行请求完成顺序影响冲突判定。
func (scan avSiteScan) match(p models.AVProfile, query string) models.AVSnapshot {
	x, hits := scan.snapshot, scan.hits
	site := x.Site
	if len(hits) == 0 {
		return x
	}
	reason, detail := avReviewDecision(hits)
	current := maps.Clone(p.Fields)
	if current != nil {
		current["code"] = query
		if t, ok := p.Adopted["title"]; ok && current["title"] == t.Translated && p.Sources["title"] == "javstash" {
			current["title"] = t.Source
		}
	}
	latest := latestAV(p, true)
	var choices []map[string]string
	for _, hit := range hits {
		if avNumberMatch(hit.Code, query) == avMatchNone {
			continue
		}
		fields := avFields(hit)
		fields["match_reason"] = avValues(hit.Raw["match_reason"])
		fields["queries"] = x.Fields["queries"]
		for _, previous := range latest {
			other := previous.Fields["code"]
			if previous.Site != site && avNumberMatch(other, query) != avMatchNone && avNumberMatch(other, hit.Code) == avMatchNone {
				reason, detail = "发行信息冲突", avConflictText("番号", other, hit.Code)
			}
		}
		if diff := avReleaseDifference(current, fields); diff != "" && detail == "" {
			reason, detail = "发行信息冲突", diff
		}
		choices = append(choices, fields)
	}
	if len(choices) == 0 {
		return x
	}
	if reason != "" {
		media := make([]map[string]string, len(choices))
		for i, choice := range choices {
			media[i] = map[string]string{"poster_url": choice["poster_url"], "thumb_url": choice["thumb_url"], "extrafanart": choice["extrafanart"]}
			text := map[string]string{"code": choice["code"]}
			for _, k := range AVFields {
				if k != "poster_url" && choice[k] != "" {
					text[k] = choice[k]
				}
			}
			choices[i] = text
		}
		// 图片与文字按候选下标对应。私有地址不进入管理端的文字候选。
		images, _ := json.Marshal(media)
		x.Fields["choice_media"] = string(images)
		data, _ := json.Marshal(choices)
		x.Result = reason
		if detail != "" {
			x.Fields["conflict"] = detail
		}
		x.Fields["choices"] = string(data)
		return x
	}
	x.Result = "成功"
	x.Fields = choices[0]
	return x
}

func (s *ScraperService) processAV(ctx context.Context, r *repository.VideoRepository, j models.AVJob) (string, string) {
	var w westernInput
	mode, site := j.Mode, j.Site
	if j.Mode == "ltx" {
		mode, site = "refresh", "javstash"
		if !slices.Contains(s.loadAVScraperSiteConfig(ctx).EnabledSites, site) {
			return "失败", "JAVStash 站点未启用"
		}
		if javStashKey() == "" {
			return "失败", "缺少 JAVStash 密钥"
		}
	}
	p, sites, e := s.avPlan(ctx, r, j.Video, mode, site, &w)
	if e != nil {
		return "失败", "请检查视频及番号"
	}
	if j.Mode == "ltx" && (j.Profile == nil || len(w.sites) != 0 || len(sites) != 1 || sites[0] != "javstash" || !r.LTXAVCurrent(ctx, j, p)) {
		return "失败", "请核对 LTX 发行绑定及站点配置"
	}
	if j.Mode == "fc2_missing" && len(sites) == 0 {
		return "跳过", "无需补抓 FC2 资料"
	}
	if j.Profile != nil && p.ID != *j.Profile {
		return "失败", "视频关联已变化，请重新提交"
	}
	var scans []avSiteScan
	if len(w.sites) > 0 {
		scans = s.westernSearch(ctx, r, w, "")
		code, state, msg := westernEvidence(scans, p)
		if state != "" {
			return state, msg
		}
		if p.ID == uuid.Nil {
			p.Code, p.OriginalCode = code, code
		}
		for _, scan := range scans {
			for i := range scan.hits {
				scan.hits[i].Code = p.Code
				scan.hits[i].Raw["match_reason"] = "原文件指纹匹配"
			}
		}
	}
	if p.ID == uuid.Nil {
		if _, e = r.LinkAVOriginal(ctx, j.Video, p.Code, uuid.Nil, false, p.OriginalCode); e != nil {
			return "失败", "请核对同号发行并手动关联"
		}
		p, e = r.AVProfile(ctx, j.Video)
		if e != nil {
			return "失败", "读取资料失败"
		}
	}
	if len(sites) == 0 {
		// 进程可能在成功保存快照后、发布聚合资料前退出。
		if j.Mode == "missing" && len(p.Fields) == 0 && len(p.History) > 0 {
			AggregateAV(&p)
			if err := r.SaveAV(ctx, p); err != nil {
				return "失败", "资料已变化，请重新聚合"
			}
			return "成功", "已复用站点资料"
		}
		return "跳过", "无需重新获取"
	}
	var outcomes, results []string
	initial := p.Revision
	query := AVLookupCode(p, "")
	readCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	read := orderedAVReads(readCtx, len(sites), avFC2Number.MatchString(query), func(i int) avSiteScan {
		if len(scans) > 0 {
			return scans[i]
		}
		return s.readAVSite(readCtx, query, sites[i])
	})
	for i, site := range sites {
		scan := read(i)
		if ctx.Err() != nil {
			return "失败", "任务超时，请补抓缺失来源"
		}
		if j.Mode == "ltx" && len(scan.hits) > 0 && (len(scan.hits) != 1 || avNumberMatch(scan.hits[0].Code, query) != avMatchExact) {
			for k := range scan.hits {
				if scan.hits[k].Raw == nil {
					scan.hits[k].Raw = map[string]any{}
				}
				scan.hits[k].Raw["match_reason"] = "待人工确认"
			}
		}
		x := scan.match(p, query)
		if e = r.RecordAV(ctx, j, p.ID, x); e != nil {
			return "失败", "写入来源失败"
		}
		summary := site + " " + x.Result
		if detail := x.Fields["conflict"]; detail != "" {
			summary += " · " + detail
		}
		if x.Result == "成功" {
			if missing := avMissingFields(x.Fields); len(missing) > 0 {
				summary += "（缺" + strings.Join(missing, "、") + "）"
			}
		}
		results = append(results, summary)
		outcomes = append(outcomes, x.Result)
		if x.Result != "成功" {
			continue
		}
		p.History = append([]models.AVSnapshot{x}, p.History...)
		AggregateAV(&p)
	}
	current, e := r.AVProfile(ctx, j.Video)
	if e != nil || current.ID != p.ID || current.Revision != initial {
		return "失败", "资料已变化，请重新聚合"
	}
	if j.Mode == "fc2_missing" && slices.Contains(outcomes, "成功") {
		// 补抓只填空，不替换已发布的有效内容与来源。
		for k, val := range current.Fields {
			if current.Sources[k] != avTitleFallback && cleanAVField(k, val) != "" {
				p.Fields[k] = val
				p.Sources[k] = current.Sources[k]
			}
		}
		finalizeAVFields(&p)
	}
	state, gaps := avJobResult(outcomes, p.Fields)
	if gaps != "" {
		results = append(results, gaps)
	}
	if j.Mode == "preview" || j.Mode == "preview_retry" {
		return state, "仅保存来源，待人工确认 · " + strings.Join(results, " · ")
	}
	if !slices.Contains(outcomes, "成功") {
		return state, strings.Join(results, " · ")
	}
	var created string
	if p.Fields["cover"] == "" && p.Fields["poster_url"] != "" && !p.Locks["poster_url"] {
		site := p.Sources["poster_url"]
		if site != "" && site != "手动" {
			art, err := s.profileCover(ctx, p, site)
			if err == nil {
				if !slices.Contains(p.Artwork, art) {
					created = s.AVImagePath(art.ID)
					p.Artwork = append(p.Artwork, art)
				}
				p.Fields["cover"] = art.ID.String()
			} else {
				state = "部分成功"
				results = append(results, "海报下载失败，可在封面与剧照中重试")
			}
		}
	}
	if j.Mode == "ltx" {
		e = r.SaveLTXAV(ctx, j, p)
	} else {
		e = r.SaveAV(ctx, p)
	}
	if e != nil {
		if created != "" {
			os.Remove(created)
		}
		return "失败", "保存失败，请重新聚合"
	}
	return state, strings.Join(results, " · ")
}

func (s *ScraperService) RunAVJobs(ctx context.Context, r *repository.VideoRepository, logger *slog.Logger) {
	for ctx.Err() == nil {
		job, e := r.ClaimAV(ctx)
		if e != nil {
			if !errors.Is(e, pgx.ErrNoRows) && ctx.Err() == nil {
				logger.Warn("读取 AV 资料任务失败", "error", e)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
				continue
			}
		}
		task, cancel := context.WithTimeout(ctx, 12*time.Minute)
		state, msg := s.processAV(task, r, job)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if e = r.FinishAV(ctx, job, state, msg); e != nil {
			logger.Warn("保存 AV 任务结果失败", "job", job.ID)
		}
	}
}

func (s *ScraperService) AVTranslate(ctx context.Context, r *repository.VideoRepository, field, value string, actors ...string) (string, error) {
	return s.avTranslate(ctx, r, field, value, false, actors...)
}

func (s *ScraperService) avTranslate(ctx context.Context, r *repository.VideoRepository, field, value string, automatic bool, actors ...string) (string, error) {
	if s.textTranslator == nil || value == "" || (field != "title" && field != "overview") {
		return "", errors.New("请配置翻译服务并选择非空标题或简介")
	}
	scope := "zh"
	if client, ok := s.textTranslator.(*OpenAITextTranslator); ok {
		scope += client.model + "|" + client.chatURL
		if strings.HasPrefix(strings.ToLower(client.model), "hy-mt") {
			scope += "|hy2|" + strings.Join(actors, "、")
		}
	}
	if automatic {
		scope += "|ltx2|" + strings.Join(actors, "、")
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(scope+"|"+field+"|"+value)))
	return r.AVCachedTranslation(ctx, key, func() (string, error) {
		title, desc := value, ""
		if field == "overview" {
			title, desc = "", value
		}
		start := time.Now()
		result, e := s.textTranslator.TranslateScrapeContent(ctx, title, desc, actors...)
		out := result.Title
		if field == "overview" {
			out = result.Description
		}
		if automatic && e == nil {
			out = checkedLTXTranslation(value, strings.TrimSpace(out), result.retainedNames)
			if out == "" {
				e = translationProblem("译文未通过中文正文、演员原名或影片编号校验")
			}
		}
		if e != nil || strings.TrimSpace(out) == "" {
			reason := translationFailureMessage(e)
			slog.WarnContext(ctx, "AV 资料翻译失败", "field", field, "chars", utf8.RuneCountInString(value), "elapsed_ms", time.Since(start).Milliseconds(), "reason", reason)
			return "", errors.New(reason + "。已保留原文。")
		}
		return out, nil
	})
}
