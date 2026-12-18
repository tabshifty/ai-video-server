package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"video-server/internal/models"
)

func (s *ScraperService) AVImagePath(id uuid.UUID) string {
	return filepath.Join(s.storageRoot, "av-artwork", id.String()+".jpg")
}

func (s *ScraperService) AVImage(ctx context.Context, p models.AVProfile, site, field string, index int, crop bool) (models.AVArtwork, error) {
	var art models.AVArtwork
	if field != "poster_url" && field != "thumb_url" && field != "extrafanart" {
		return art, errors.New("无效图片类型")
	}
	links := strings.Split(latestAV(p, true)[site].Fields[field], "、")
	if index < 0 || index >= len(links) || links[index] == "" {
		return art, errors.New("来源图片不存在")
	}
	src, err := s.fetchAVImage(ctx, site, links[index])
	if err != nil {
		return art, err
	}
	cfg := src.Bounds().Size()
	art = models.AVArtwork{ID: uuid.New(), Kind: "poster", Site: site, Width: cfg.X, Height: cfg.Y}
	if field == "extrafanart" {
		art.Kind = "still"
	} else if crop {
		sub, ok := src.(interface {
			SubImage(image.Rectangle) image.Image
		})
		if !ok {
			return art, errors.New("图片不支持裁剪")
		}
		art.Width = min(cfg.X, cfg.Y*2/3)
		art.Height = min(cfg.Y, cfg.X*3/2)
		x, y := (cfg.X-art.Width)/2, (cfg.Y-art.Height)/2
		src = sub.SubImage(image.Rect(x, y, x+art.Width, y+art.Height))
	}
	if art.Width <= 0 || art.Height <= 0 {
		return art, errors.New("图片过小")
	}
	var encoded bytes.Buffer
	if err = jpeg.Encode(&encoded, src, &jpeg.Options{Quality: 90}); err != nil {
		return art, err
	}
	art.Hash = fmt.Sprintf("%x", sha256.Sum256(encoded.Bytes()))
	for _, existing := range p.Artwork {
		if existing.Hash == art.Hash && existing.Kind == art.Kind {
			if _, err = os.Stat(s.AVImagePath(existing.ID)); err == nil {
				return existing, nil
			}
		}
	}
	file := s.AVImagePath(art.ID)
	if err = os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return art, err
	}
	if err = os.WriteFile(file, encoded.Bytes(), 0644); err != nil {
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
	if u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || isLocalHost(u.Hostname()) {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return ip == nil || ip.IsGlobalUnicast() && !ip.IsPrivate()
}

func (s *ScraperService) fetchAVImage(ctx context.Context, site, link string) (image.Image, error) {
	req, err := http.NewRequestWithContext(avSiteContext(ctx, site), "GET", link, nil)
	if err != nil || !allowedAVImage(req.URL) {
		return nil, errors.New("图片地址无效")
	}
	client := *s.avHTTPClient
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || !allowedAVImage(r.URL) {
			return errors.New("图片跳转地址无效")
		}
		return nil
	}
	req.Header.Set("User-Agent", s.avUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("图片请求失败，请检查代理或来源")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("图片站点响应异常")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (16<<20)+1))
	if err != nil || len(data) > 16<<20 {
		return nil, errors.New("图片读取失败或过大")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Height <= 0 || cfg.Width <= 0 || cfg.Width > 16000 || cfg.Height > 16000 || cfg.Width*cfg.Height > 32000000 {
		return nil, errors.New("图片内容或尺寸无效")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("图片损坏")
	}
	return src, nil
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
