package services

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"video-server/internal/models"
)

type movieNetworkStore interface {
	avScraperConfigStore
	TMDBPolicy(context.Context) (models.AVSitePolicy, error)
}

// ValidateTMDBPolicy 复用站点代理的地址和资源限制校验。
func ValidateTMDBPolicy(p models.AVSitePolicy) error {
	return ValidateAVNetwork(models.AVNetwork{Sites: map[string]models.AVSitePolicy{"tmdb": p}})
}

func (s *ScraperService) tmdbPolicy(ctx context.Context) (models.AVSitePolicy, bool, error) {
	store, ok := s.repo.(movieNetworkStore)
	if !ok {
		return models.AVSitePolicy{}, true, nil
	}
	p, err := store.TMDBPolicy(ctx)
	if err != nil {
		return p, false, err
	}
	if p.Mode == "" || p.Mode == "inherit" {
		av, e := store.GetAVScraperConfig(ctx)
		if e != nil {
			return p, false, e
		}
		if !av.Network.Enabled {
			return p, true, nil
		}
		p.Mode, p.Proxy = "proxy", av.Network.Proxy
	}
	if p.Mode == "direct" {
		p.Proxy = ""
	}
	return p, false, ValidateTMDBPolicy(p)
}

var tmdbImagePath = regexp.MustCompile("^/[a-zA-Z0-9_-]+[.](jpg|jpeg|png|webp)$")

// MoviePreviewImage 只允许 TMDB 图片相对路径，不转发用户指定的主机。
func (s *ScraperService) MoviePreviewImage(ctx context.Context, path string) (string, []byte, error) {
	if !tmdbImagePath.MatchString(path) {
		return "", nil, errors.New("图片路径无效")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://image.tmdb.org/t/p/w500"+path, nil)
	if err != nil {
		return "", nil, err
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, errors.New("海报下载失败")
	}
	_, data, err := readAVImage(resp.Body)
	return http.DetectContentType(data), data, err
}

// CheckTMDB 检测已保存配置，避免把含密钥的请求地址回显给管理端。
func (s *ScraperService) CheckTMDB(ctx context.Context) (string, error) {
	p, env, err := s.tmdbPolicy(ctx)
	if err != nil {
		return "", err
	}
	mode := "直连"
	if env {
		mode = "进程网络"
	} else if p.Mode == "proxy" {
		mode = "代理"
	}
	if strings.TrimSpace(s.apiKey) == "" {
		return "", errors.New("未配置 TMDB_API_KEY")
	}
	if _, err = s.getTMDBJSON(ctx, "/configuration", nil, tmdbLangChinese); err != nil {
		return "", err
	}
	return mode + "访问 TMDB 成功", nil
}
