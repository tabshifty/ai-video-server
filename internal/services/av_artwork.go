package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"video-server/internal/models"
)

func (s *ScraperService) AVImagePath(id uuid.UUID) string {
	return filepath.Join(s.storageRoot, "av-artwork", id.String()+".jpg")
}

func (s *ScraperService) AVImage(ctx context.Context, p models.AVProfile, site, field string, index int, crop bool) (models.AVArtwork, error) {
	return s.AVCacheMedia(ctx, p, site, field, index, crop, "")
}

// AVCacheMedia 缓存单个资源。资料页生成竖版时使用 AVProfileMedia 同时保留横图。
func (s *ScraperService) AVCacheMedia(ctx context.Context, p models.AVProfile, site, field string, index int, crop bool, key string) (models.AVArtwork, error) {
	return s.cacheAVMedia(ctx, p, site, field, index, crop, key, nil)
}

// AVProfileMedia 返回需要追加到资料中的新资源，保存冲突时调用方只清理这些文件。
func (s *ScraperService) AVProfileMedia(ctx context.Context, p models.AVProfile, site, field string, index int, crop bool, key string) ([]models.AVArtwork, error) {
	var original models.AVArtwork
	art, err := s.cacheAVMedia(ctx, p, site, field, index, crop, key, &original)
	if err != nil {
		return nil, err
	}
	var added []models.AVArtwork
	if original.ID != uuid.Nil && !slices.Contains(p.Artwork, original) {
		added = append(added, original)
	}
	if !slices.Contains(p.Artwork, art) {
		added = append(added, art)
	}
	return added, nil
}

func (s *ScraperService) cacheAVMedia(ctx context.Context, p models.AVProfile, site, field string, index int, crop bool, key string, original *models.AVArtwork) (models.AVArtwork, error) {
	var art models.AVArtwork
	if field != "poster_url" && field != "thumb_url" && field != "extrafanart" && field != "trailer_url" {
		return art, errors.New("无效图片类型")
	}
	links := strings.Split(latestAV(p, true)[site].Fields[field], "、")
	if index < 0 || index >= len(links) || links[index] == "" {
		return art, errors.New("来源图片不存在")
	}
	if key != "" && key != avMediaKey(links[index]) {
		return art, errors.New("来源资源已变化，请刷新")
	}
	if field == "trailer_url" {
		return s.downloadAVTrailer(ctx, p, site, links[index])
	}
	src, err := s.fetchAVImage(ctx, site, links[index])
	if err != nil {
		return art, err
	}
	kind := "poster"
	wide := src.Bounds().Dx() > src.Bounds().Dy()
	if field == "extrafanart" {
		kind = "still"
	} else if crop && wide && original != nil {
		*original, art, err = s.storeAVCoverPair(p, site, src)
		return art, err
	} else if crop {
		portrait, err := avPortraitImage(src)
		if err != nil {
			return art, err
		}
		src = portrait
	} else if wide {
		kind = "cover"
	}
	return s.storeAVImage(p, site, kind, "", src)
}

// 从同一次解码的横图保存完整封套和正面。裁剪失败时不能删除已在用的横图。
func (s *ScraperService) storeAVCoverPair(p models.AVProfile, site string, src image.Image) (models.AVArtwork, models.AVArtwork, error) {
	cover, err := s.storeAVImage(p, site, "cover", "", src)
	if err != nil {
		return models.AVArtwork{}, models.AVArtwork{}, err
	}
	poster, err := s.storeAVFront(p, cover, src)
	if err != nil && !slices.Contains(p.Artwork, cover) {
		os.Remove(s.AVImagePath(cover.ID))
	}
	return cover, poster, err
}

func (s *ScraperService) storeAVFront(p models.AVProfile, cover models.AVArtwork, src image.Image) (models.AVArtwork, error) {
	portrait, err := avPortraitImage(src)
	if err != nil {
		return models.AVArtwork{}, err
	}
	return s.storeAVImage(p, cover.Site, "poster", cover.ID.String(), portrait)
}

func avPortraitImage(src image.Image) (image.Image, error) {
	sub, ok := src.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return nil, errors.New("图片不支持裁剪")
	}
	return sub.SubImage(avPortraitRect(src)), nil
}

func (s *ScraperService) storeAVImage(p models.AVProfile, site, kind, originalID string, src image.Image) (models.AVArtwork, error) {
	art := models.AVArtwork{ID: uuid.New(), Kind: kind, OriginalID: originalID, Site: site, Width: src.Bounds().Dx(), Height: src.Bounds().Dy()}
	if art.Width <= 0 || art.Height <= 0 {
		return art, errors.New("图片过小")
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, src, &jpeg.Options{Quality: 90}); err != nil {
		return art, err
	}
	art.Hash = fmt.Sprintf("%x", sha256.Sum256(encoded.Bytes()))
	for _, existing := range p.Artwork {
		// 不同封套可能使用相同正面，复用竖图时不能错绑横版。
		if originalID != "" && existing.OriginalID != originalID {
			continue
		}
		if existing.Hash == art.Hash && existing.Kind != "trailer" && (existing.Kind == art.Kind || art.Kind == "still") {
			if _, err := os.Stat(s.AVImagePath(existing.ID)); err == nil {
				return existing, nil
			}
		}
	}
	file := s.AVImagePath(art.ID)
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return art, err
	}
	if err := os.WriteFile(file, encoded.Bytes(), 0644); err != nil {
		os.Remove(file)
		return art, err
	}
	return art, nil
}

func (s *ScraperService) CompleteAVActor(ctx context.Context, actor models.AdminActor) error {
	if actor.AvatarURL != "" {
		return nil
	}
	items, err := s.PreviewActorByName(ctx, actor.Name, "javdb", actorPreviewLimitDefault)
	if err != nil {
		return err
	}
	var selected *ActorScrapeCandidate
	for i, item := range items {
		if normalizeActorAvatarName(item.Name) != normalizeActorAvatarName(actor.Name) || item.ExternalID == "" {
			continue
		}
		if actor.ExternalID != "" && actor.ExternalID != item.ExternalID {
			continue
		}
		if selected != nil {
			return errors.New("存在多位同名演员，请手动核对")
		}
		selected = &items[i]
	}
	if selected == nil {
		return nil
	}
	if existing, ok, err := s.repo.FindActorBySourceExternalID(ctx, "scrape_av", selected.ExternalID); err != nil || ok && existing.ID != actor.ID {
		return errors.New("来源身份已绑定其他演员")
	}
	avatar, err := s.downloadActorAvatar(avSiteContext(ctx, "javdb"), actor.ID, selected.AvatarURL)
	if err != nil {
		return err
	}
	_, err = s.repo.UpsertScrapedActorProfile(ctx, models.AdminActorInput{Name: actor.Name, Aliases: selected.Aliases, Gender: selected.Gender, Country: selected.Country, BirthDate: selected.BirthDate, Source: "scrape_av", ExternalID: selected.ExternalID, AvatarURL: avatar, Active: true})
	return err
}

func allowedAVImage(u *url.URL) bool {
	if avPlaceholderImage(u.String()) || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || isLocalHost(u.Hostname()) {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return ip == nil || ip.IsGlobalUnicast() && !ip.IsPrivate()
}

func (s *ScraperService) requestAVMedia(ctx context.Context, site, link string, trailer bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(avSiteContext(ctx, site), "GET", link, nil)
	if err != nil || !allowedAVImage(req.URL) || trailer && !strings.EqualFold(filepath.Ext(req.URL.Path), ".mp4") {
		return nil, errors.New("图片地址无效")
	}
	client := *s.avHTTPClient
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		r.Header.Del("Referer")
		if len(via) > 5 || !allowedAVImage(r.URL) || trailer && !strings.EqualFold(filepath.Ext(r.URL.Path), ".mp4") {
			return errors.New("图片跳转地址无效")
		}
		return nil
	}
	req.Header.Set("User-Agent", s.avUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("图片请求失败，请检查代理或来源")
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, errors.New("资源站点响应异常")
	}
	return resp, nil
}

func (s *ScraperService) fetchAVImage(ctx context.Context, site, link string) (image.Image, error) {
	resp, err := s.requestAVMedia(ctx, site, link, false)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	src, _, err := readAVImage(resp.Body)
	return src, err
}

func readAVImage(body io.Reader) (image.Image, []byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, (16<<20)+1))
	if err != nil || len(data) > 16<<20 {
		return nil, nil, errors.New("图片读取失败或过大")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Height <= 1 || cfg.Width <= 1 || cfg.Width > 16000 || cfg.Height > 16000 || cfg.Width*cfg.Height > 32000000 {
		return nil, nil, errors.New("图片内容或尺寸无效")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, nil, errors.New("图片损坏")
	}
	return src, data, nil
}

func (s *ScraperService) AVPreviewPoster(ctx context.Context, key string) ([]byte, error) {
	items, ok := s.getPreviewCache("av-poster:" + key)
	if !ok || len(items) != 1 {
		return nil, errors.New("候选已过期")
	}
	img, err := s.fetchAVImage(ctx, asString(items[0]["site"]), asString(items[0]["url"]))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = jpeg.Encode(&out, img, nil)
	return out.Bytes(), err
}

func (s *ScraperService) AVMediaPath(id uuid.UUID, kind string) string {
	if kind == "trailer" {
		return filepath.Join(s.storageRoot, "av-artwork", id.String()+".mp4")
	}
	return s.AVImagePath(id)
}

// 只接受来源快照中的 MP4 直链。先落到受限临时文件，禁用网络协议校验本地视频流，最后发布。
func (s *ScraperService) downloadAVTrailer(ctx context.Context, p models.AVProfile, site, link string) (models.AVArtwork, error) {
	const limit = 64 << 20
	var none models.AVArtwork
	ctx, cancel := context.WithTimeout(ctx, 80*time.Second)
	defer cancel()
	resp, err := s.requestAVMedia(ctx, site, link, true)
	if err != nil {
		return none, err
	}
	defer resp.Body.Close()
	if resp.ContentLength > limit {
		return none, errors.New("预告片超过 64 MiB")
	}
	art := models.AVArtwork{ID: uuid.New(), Kind: "trailer", Site: site}
	file := s.AVMediaPath(art.ID, art.Kind)
	dir := filepath.Dir(file)
	if err = os.MkdirAll(dir, 0755); err != nil {
		return none, err
	}
	tmp, err := os.CreateTemp(dir, ".clip-*")
	if err != nil {
		return none, err
	}
	defer os.Remove(tmp.Name())
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(resp.Body, limit+1))
	closeErr := tmp.Close()
	if err != nil || closeErr != nil || size > limit || size < 32 {
		return none, errors.New("预告片读取失败或过大")
	}
	art.Hash = fmt.Sprintf("%x", hash.Sum(nil))
	for _, existing := range p.Artwork {
		if existing.Kind == "trailer" && existing.Hash == art.Hash {
			if _, err = os.Stat(s.AVMediaPath(existing.ID, existing.Kind)); err == nil {
				return existing, nil
			}
		}
	}
	probeCtx, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	out, err := exec.CommandContext(probeCtx, "ffprobe", "-v", "error", "-protocol_whitelist", "file", "-f", "mov", "-enable_drefs", "0", "-select_streams", "V:0", "-show_entries", "stream=width,height", "-of", "csv=p=0:s=x", tmp.Name()).Output()
	if err != nil {
		return none, errors.New("无法识别预告片")
	}
	if _, err = fmt.Sscanf(string(out), "%dx%d", &art.Width, &art.Height); err != nil || art.Width <= 0 || art.Height <= 0 {
		return none, errors.New("预告片缺少视频流")
	}
	if err = os.Rename(tmp.Name(), file); err != nil {
		return none, err
	}
	return art, nil
}

const avMediaPrefix = "来源资源·"

func avMediaKey(link string) string {
	if link == "" {
		return ""
	}
	return fmt.Sprintf("%s%.12x", avMediaPrefix, sha256.Sum256([]byte(link)))
}

// 带签名的媒体地址只在服务器内保留，用短标识供管理端比对同源资源。
func AVMediaView(p models.AVProfile) models.AVProfile {
	mask := func(fields map[string]string) map[string]string {
		values := maps.Clone(fields)
		delete(values, "choice_media")
		for _, key := range []string{"poster_url", "thumb_url", "extrafanart", "samples", "stills", "screenshots", "sample_images", "fanart", "trailer_url"} {
			if fields[key] == "" {
				continue
			}
			links := strings.Split(fields[key], "、")
			for i, link := range links {
				if key == "trailer_url" {
					u, err := url.Parse(link)
					if err != nil || !allowedAVImage(u) || !strings.EqualFold(filepath.Ext(u.Path), ".mp4") {
						links[i] = ""
						continue
					}
				}
				links[i] = avMediaKey(link)
			}
			values[key] = strings.Join(links, "、")
		}
		return values
	}
	p.Fields = mask(p.Fields)
	p.History = append([]models.AVSnapshot(nil), p.History...)
	for i := range p.History {
		x := p.History[i]
		p.History[i].Fields = mask(x.Fields)
		if x.Fields["choice_media"] != "" {
			choices := avSnapshotChoices(x)
			for j := range choices {
				choices[j] = mask(choices[j])
			}
			if data, err := json.Marshal(choices); err == nil {
				p.History[i].Fields["choices"] = string(data)
			}
		}
	}
	return p
}

// AVChoiceMedia 限定在当前发行和指定候选内，仍由缓存流程校验图片标识与下标。
func (s *ScraperService) AVChoiceMedia(ctx context.Context, p models.AVProfile, job int64, site string, choice int, field string, index int, crop bool, key string) ([]models.AVArtwork, error) {
	if key != "" && field != "trailer_url" {
		for _, x := range p.History {
			if x.JobID != job || x.Site != site || x.Fields["choice_media"] == "" {
				continue
			}
			choices := avSnapshotChoices(x)
			if choice >= 0 && choice < len(choices) {
				p.History = []models.AVSnapshot{{Site: site, Result: "成功", Fields: choices[choice]}}
				return s.AVProfileMedia(ctx, p, site, field, index, crop, key)
			}
		}
	}
	return nil, errors.New("候选图片已变化，请刷新")
}

func AVPosterValue(p models.AVProfile, value string) (string, bool) {
	if !strings.HasPrefix(value, avMediaPrefix) {
		return value, true
	}
	if link := p.Fields["poster_url"]; avMediaKey(link) == value {
		return link, true
	}
	for _, h := range p.History {
		if link := h.Fields["poster_url"]; h.Result == "成功" && avMediaKey(link) == value {
			return link, true
		}
	}
	return "", false
}
