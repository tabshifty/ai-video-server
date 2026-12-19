package services

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"video-server/internal/models"
)

func TestFC2CheckIsolatedAndReadOnly(t *testing.T) {
	svc := NewScraperService(nil, "", "", "", "", time.Second)
	svc.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{EnabledSites: []string{"fc2", "javdb", "jav321"}, CategorySiteOrder: map[string][]string{"fc2": {"javdb", "fc2hub", "fc2"}}}}
	hit := &fakeAVCrawlerForExecution{name: "fc2", searchResult: []avScrapeCandidate{{ExternalID: "123456", Code: "FC2-123456", Title: "私有标题", PosterURL: "https://example.com/private.jpg", Raw: map[string]any{"studio": "站点数据"}}}}
	block := &fakeAVCrawlerForExecution{name: "javdb", searchErr: errAVChallenge}
	disabled := &fakeAVCrawlerForExecution{name: "fc2hub"}
	svc.avProvider = &fakeAVCrawlerProviderForExecution{crawlers: []avCrawler{hit, block, disabled}}
	for _, bad := range []string{"", "1234", "123456 FC2-123457", "FC2-PPV-000000", "ABC-123", "../FC2-123456.mp4"} {
		if _, err := svc.CheckFC2Sources(context.Background(), bad); err == nil {
			t.Error("未拒绝", bad)
		}
	}
	for _, code := range []string{"123456", "FC2-PPV-123456", "fc2_123456"} {
		result, err := svc.CheckFC2Sources(context.Background(), code)
		if err != nil || len(result) != 2 || result[0].Site != "javdb" || result[0].Status != "需要人机验证" || result[1].Site != "fc2" || result[1].Status != "成功" || !slices.Contains(result[1].Fields, "标题") {
			t.Fatalf("%+v %v", result, err)
		}
		data, _ := json.Marshal(result)
		if strings.Contains(string(data), "私有标题") || strings.Contains(string(data), "private") || strings.Contains(string(data), "站点数据") || !strings.Contains(string(data), "elapsed_ms") {
			t.Fatal("返回原始站点数据或缺少耗时")
		}
	}
	if disabled.searchCalls != 0 || block.searchCalls != 3 || hit.searchCalls != 3 || len(svc.previewCache) != 0 {
		t.Fatal("重复检测应直接查询启用站点且不写缓存")
	}
	svc.avConfigStore = fakeAVConfigStore{config: AVScraperSiteConfig{EnabledSites: []string{"jav321"}, CategorySiteOrder: map[string][]string{"fc2": {"javdb", "fc2hub", "fc2"}}}}
	if _, err := svc.CheckFC2Sources(context.Background(), "123456"); err == nil {
		t.Fatal("FC2 全部禁用时不能转发到其他站点")
	}
}

func TestFC2ScanRequiresCurrentRelease(t *testing.T) {
	scan := avSiteScan{snapshot: models.AVSnapshot{Site: "fc2", Fields: map[string]string{}}, hits: []avScrapeCandidate{{Code: "FC2-123456", Title: "发行测试", ReleaseDate: "2025-01-01", Raw: map[string]any{}}}}
	p := models.AVProfile{}
	if x := scan.match(p, "FC2-123456"); x.Result != "成功" {
		t.Error(x.Result)
	}
	p.Fields = map[string]string{"release_date": "2025-02-01"}
	if x := scan.match(p, "FC2-123456"); x.Result != "发行信息冲突" || x.Fields["title"] != "" {
		t.Fatal("并行读取没有在消费时复核最新发行信息", x)
	}
}
