package services

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
	"unicode"

	"video-server/internal/models"
)

// 只读对照。按目录中的独立标题核验，不能拿请求路径里的番号证明命中。
func TestFC2LiveBaseline(t *testing.T) {
	file := os.Getenv("FC2_BASELINE_FILE")
	if file == "" {
		t.Skip("未提供 FC2 对照样本，默认不联网")
	}
	data, err := os.ReadFile(file)
	var samples []struct{ Code, Title string }
	if err != nil || json.Unmarshal(data, &samples) != nil || len(samples) < 50 {
		t.Fatal("需要至少 50 条独立样本")
	}
	n := models.AVNetwork{Enabled: true, Proxy: os.Getenv("FC2_BASELINE_PROXY"), Sites: map[string]models.AVSitePolicy{}}
	sites := defaultAVScraperSiteConfig().CategorySiteOrder["fc2"]
	for _, site := range sites {
		n.Sites[site] = models.AVSitePolicy{Rate: 1, Concurrent: 1, Timeout: 10}
	}
	if ValidateAVNetwork(n) != nil {
		t.Fatal("需指定有效的 AV 专用代理")
	}
	svc := NewScraperService(nil, "", "", "", "", 10*time.Second)
	svc.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{Network: n}}
	norm := func(v string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, v)
	}
	seen, blocked := map[string]bool{}, map[string]bool{}
	var verified, covers int
	for i, s := range samples {
		input := s.Code + ".mp4"
		if i%3 == 1 {
			input = strings.ToLower(strings.ReplaceAll(s.Code, "-", "_")) + ".mkv"
		} else if i%3 == 2 {
			input = strings.Replace(s.Code, "-PPV", "", 1) + ".mov"
		}
		p := models.AVProfile{Code: RecognizeAVCode(input)}
		p.OriginalCode = OriginalAVCode(input)
		if p.Code == "" || seen[p.Code] || norm(s.Title) == "" {
			t.Fatalf("F%02d 样本无效或重复", i+1)
		}
		seen[p.Code] = true
		for _, site := range sites {
			if blocked[site] {
				t.Logf("F%02d %s 暂停", i+1, site)
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
			x := svc.scanSite(ctx, p, site)
			cancel()
			if avBlockedResult(x.Result) {
				blocked[site] = true
			}
			if x.Result == "成功" {
				p.History = append([]models.AVSnapshot{x}, p.History...)
				AggregateAV(&p)
			}
			t.Logf("F%02d %s %s 标题核实=%t", i+1, site, x.Result, norm(x.Fields["title"]) == norm(s.Title))
		}
		ok := norm(p.Fields["title"]) == norm(s.Title)
		if ok {
			verified++
		}
		cover := false
		if site := p.Sources["poster_url"]; site != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			_, err := svc.fetchAVImage(ctx, site, p.Fields["poster_url"])
			cancel()
			cover = err == nil
			if cover && ok {
				covers++
			}
		}
		t.Logf("F%02d 合并 标题非空=%t 标题核实=%t 封面解码=%t 演员=%t 简介=%t 日期=%t", i+1, p.Fields["title"] != "", ok, cover, p.Fields["actors"] != "", p.Fields["overview"] != "", p.Fields["release_date"] != "")
	}
	t.Logf("总计 %d 核实 %d 核实且封面可解码 %d", len(samples), verified, covers)
}
