package services

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"video-server/internal/models"
)

func TestAVBaselineMetrics(t *testing.T) {
	var stat avBaselineStats
	ok := models.AVSnapshot{Site: "javdb", Result: "成功", Fields: map[string]string{
		"external_id": "item", "release_date": "2020-01-01", "overview": "官方App: app.javdb.example", "poster_url": "https://example.org/now_printing.jpg",
	}}
	want := map[string]string{"release_date": "2020-01-01", "overview": ok.Fields["overview"], "poster_url": ok.Fields["poster_url"]}
	for _, id := range []string{"item", "another", ""} {
		stat.add(avBaselineOutcome(ok, id), ok.Fields, want)
	}
	stat.add(avBaselineOutcome(models.AVSnapshot{Result: "需要登录"}, "item"), nil, want)
	stat.add(avBaselineOutcome(models.AVSnapshot{Result: "没有匹配"}, "item"), nil, want)
	if stat.correct != 1 || stat.wrong != 1 || stat.unknown != 1 || stat.failure != 1 || stat.missed != 1 ||
		stat.valid["release_date"] != 1 || stat.valid["overview"] != 0 || stat.valid["poster_url"] != 0 ||
		stat.required["release_date"] != 5 || avBaselineRate(0, 0) != "不适用" {
		t.Fatalf("分母、校验与未知项统计错误: %+v", stat)
	}
}

// 私有样本只保存公开目录的发行标识和可独立核对的字段。站点不存在于
// Expected 时不访问，空标识只探测可用性，不猜测应命中与否。
type avBaselineSample struct {
	Code     string
	Expected map[string]string
	Fields   map[string]map[string]string
}

type avBaselineStats struct {
	correct, wrong, unknown, failure, missed int
	required, valid, present                 map[string]int
}

func avBaselineRate(n, d int) string {
	if d == 0 {
		return "不适用"
	}
	return fmt.Sprintf("%d/%d (%.1f%%)", n, d, 100*float64(n)/float64(d))
}

func avBaselineOutcome(x models.AVSnapshot, expected string) string {
	switch x.Result {
	case "成功":
		if expected == "" || x.Fields["external_id"] == "" {
			return "待核实"
		}
		if expected != x.Fields["external_id"] {
			return "误配"
		}
		return "正确"
	case "未识别", "没有匹配", "发行信息冲突", "待人工确认":
		return "未命中"
	default:
		return "失败"
	}
}

func (s *avBaselineStats) add(outcome string, f, want map[string]string) {
	if s.required == nil {
		s.required = map[string]int{}
		s.valid = map[string]int{}
		s.present = map[string]int{}
	}
	switch outcome {
	case "正确":
		s.correct++
	case "误配":
		s.wrong++
	case "待核实":
		s.unknown++
	case "失败":
		s.failure++
	case "未命中":
		s.missed++
	}
	for _, k := range AVFields {
		value := strings.TrimSpace(f[k])
		if value != "" {
			s.present[k]++
		}
		if want[k] == "" {
			continue
		}
		s.required[k]++
		if outcome != "正确" || value != want[k] {
			continue
		}
		// 评估器独立于被测过滤器，旧版本也能识别已知污染。
		v := strings.ToLower(value)
		if k == "overview" && (strings.Contains(v, "官方app") || strings.Contains(v, "app.javdb")) {
			continue
		}
		if k == "poster_url" && (strings.Contains(v, "now_printing") || strings.Contains(v, "placeholder")) {
			continue
		}
		s.valid[k]++
	}
}

func avBaselineCases(t *testing.T) []avBaselineSample {
	t.Helper()
	file := os.Getenv("AV_BASELINE_FILE")
	if file == "" {
		t.Skip("未指定本地 AV 质量基线样本，默认不联网")
	}
	b, e := os.ReadFile(file)
	if e != nil {
		t.Fatal("无法读取私有样本")
	}
	var cases []avBaselineSample
	if json.Unmarshal(b, &cases) != nil || len(cases) == 0 {
		t.Fatal("私有样本格式错误")
	}
	return cases
}

// 只读取第一条公开样本，不导入环境里的站点凭据，不写入资料库。
func TestAVLiveSessionChecks(t *testing.T) {
	sample := avBaselineCases(t)[0]
	svc := NewScraperService(nil, "", "", "", "", 10*time.Second)
	net := models.AVNetwork{Enabled: true, Proxy: "http://127.0.0.1:15732", Sites: map[string]models.AVSitePolicy{
		"javdb": {Rate: 0.5, Concurrent: 1}, "javbus": {Rate: 0.5, Concurrent: 1},
	}}
	svc.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{Network: net}}
	for _, site := range []string{"javdb", "javbus"} {
		ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
		out, err := svc.VerifyAVSession(ctx, site, sample.Code)
		cancel()
		if err != nil || out.Mode != "代理" {
			t.Fatalf("%s 未完成代理检测 %v", site, err)
		}
		t.Logf("P01 %s %s %s %d 毫秒", site, out.Mode, out.Message, out.Elapsed)
		if out.Message != "详情可读取" && !avBlockedResult(out.Message) && out.Message != "没有匹配" {
			t.Errorf("%s 检测未返回明确结果", site)
		}
	}
}

func TestAVLiveBaseline(t *testing.T) {
	cases := avBaselineCases(t)
	sites := []string{"javdb", "jav321", "javbus"}
	n := models.AVNetwork{Enabled: true, Proxy: "http://127.0.0.1:15732", Sites: map[string]models.AVSitePolicy{}}
	stats := map[string]*avBaselineStats{"合并": {}}
	for _, site := range sites {
		n.Sites[site] = models.AVSitePolicy{Rate: 1, Concurrent: 1, Timeout: 10}
		stats[site] = &avBaselineStats{}
	}
	svc := NewScraperService(nil, "", "", "", "", 10*time.Second)
	svc.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{Network: n}}
	seen := map[string]bool{}
	required := map[string]int{}
	for i, c := range cases {
		key := strings.ToUpper(strings.TrimSpace(c.Code))
		if key == "" || seen[key] || len(c.Expected) == 0 {
			t.Fatalf("样本 P%02d 为空或重复", i+1)
		}
		seen[key] = true
		known := false
		for site, id := range c.Expected {
			if retiredAVSite(site) {
				continue
			}
			if n.Sites[site].Rate != 1 {
				t.Fatalf("样本 P%02d 站点未配置", i+1)
			}
			if id != "" {
				required[site]++
				known = true
			}
		}
		if known {
			required["合并"]++
		}
	}
	t.Logf("采集于 %s，%d 条样本，逐站每秒最多一次请求", time.Now().Format(time.RFC3339), len(cases))
	blocked := map[string]string{}
	skipped := map[string]int{}
	for i, c := range cases {
		input := c.Code + ".mp4"
		p := models.AVProfile{Code: RecognizeAVCode(input)}
		p.OriginalCode = OriginalAVCode(input)
		merged := "未命中"
		for _, site := range sites {
			id, ok := c.Expected[site]
			if !ok {
				continue
			}
			x := models.AVSnapshot{Site: site, Result: "未识别"}
			if reason := blocked[site]; reason != "" {
				skipped[site]++
				x.Result = "暂停请求（" + reason + "）"
			} else if p.Code != "" {
				ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
				x = svc.scanSite(ctx, p, site)
				cancel()
				if avBlockedResult(x.Result) {
					blocked[site] = x.Result
				}
			}
			outcome := avBaselineOutcome(x, id)
			want := c.Fields[site]
			// 旧基线用 release_date 存放了 Jav321 配信日，新版把它独立成上架日期。
			if site == "jav321" && slices.Contains(AVFields, "distribution_date") && want["distribution_date"] == "" && want["release_date"] != "" {
				want = maps.Clone(want)
				want["distribution_date"] = want["release_date"]
				delete(want, "release_date")
			}
			stats[site].add(outcome, x.Fields, want)
			t.Logf("P%02d %s %s (%s)", i+1, site, outcome, x.Result)
			if x.Result == "成功" {
				p.History = append([]models.AVSnapshot{x}, p.History...)
				AggregateAV(&p)
				// 任一错源均可能污染成品，不能由另一个命中抵消。
				if merged != "误配" && (merged != "待核实" || outcome == "误配") {
					merged = outcome
				}
			} else if merged == "未命中" && outcome == "失败" {
				merged = outcome
			}
		}
		stats["合并"].add(merged, p.Fields, c.Fields["合并"])
		t.Logf("P%02d 合并 %s", i+1, merged)
	}
	for _, site := range append(sites, "合并") {
		s := stats[site]
		if skipped[site] > 0 {
			t.Logf("%s 因受限暂停 %d 项，计入不可用，不重复发送请求", site, skipped[site])
		}
		n := s.correct + s.wrong + s.unknown + s.failure + s.missed
		t.Logf("%s 总数=%d 正确=%d 误配=%d 未命中=%d 失败=%d 待核实=%d 应命中未知=%d 命中率=%s 误配率=%s", site, n, s.correct, s.wrong, s.missed, s.failure, s.unknown, n-required[site], avBaselineRate(s.correct, required[site]), avBaselineRate(s.wrong, s.correct+s.wrong+s.unknown))
		for _, k := range AVFields {
			t.Logf("%s %s 非空=%d 有效=%s 应有值未知=%d", site, k, s.present[k], avBaselineRate(s.valid[k], s.required[k]), n-s.required[k])
		}
	}
}
