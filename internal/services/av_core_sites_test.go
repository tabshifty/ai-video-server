package services

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"video-server/internal/models"
)

func TestAVCoreJavDB(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			fmt.Fprint(w, `<a class="box" href="/v/wrong"><div class="video-title"><strong>ABC-0010</strong> ABC-001</div></a>
 <a class="box" href="/v/right"><div class="video-title"><strong>ABC-001</strong></div></a>`)
		case "/v/right":
			fmt.Fprint(w, `<a class="copy-to-clipboard" data-clipboard-text="ABC-001"></a><h2 class="title is-4"><strong class="current-title">影片甲</strong></h2>
 <div><strong>片商:</strong><span><a>甲公司</a></span></div>
 <div><strong>發行:</strong><span><a>发行方</a></span></div>
 <div><strong>導演:</strong><span><a>导演甲</a></span></div>
 <div><strong>時長:</strong><span>123 分鐘</span></div>
 <div><strong>系列:</strong><span><a>系列甲</a></span></div>
 <div><strong>類別:</strong><span><a>甲</a>,<a>乙</a></span></div>
 <span class="score-stars"></span>4.1分，10人評價
 <div class="tile-images preview-images"><a class="tile-item" href="/s.jpg"></a></div>
 <video id="preview-video"><source src="/av.mp4"></video>`)
		default:
			t.Errorf("不应请求候选 %s", r.URL.Path)
		}
	}))
	defer server.Close()
	svc := NewScraperService(nil, "", "", "", "", time.Second)
	svc.ConfigureAVScraper(server.URL, "test", time.Second)
	snap := svc.scanSite(context.Background(), models.AVProfile{Code: "ABC-1", AVContent: models.AVContent{OriginalCode: "ABC-001"}}, "javdb")
	for k, v := range map[string]string{"queries": "ABC-001", "title": "影片甲", "studio": "甲公司", "publisher": "发行方", "directors": "导演甲", "runtime": "123", "tags": "甲、乙", "series": "系列甲", "rating": "4.1/5", "extrafanart": server.URL + "/s.jpg", "trailer_url": server.URL + "/av.mp4"} {
		if snap.Fields[k] != v {
			t.Fatalf("字段 %s 缺失或不一致 %+v", k, snap)
		}
	}
}

func TestAVCoreJav321(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			fmt.Fprint(w, `<a href="/video/wrong"></a><ul class="dropdown-menu"><li><a href="//en.jav321.com/video/h_123right">详情</a></li></ul><b>品番</b>: ABC-001<br>`)
		case "/video/h_123right":
			fmt.Fprint(w, `<div class="panel-heading"><h3>影片乙</h3></div>
 <div class="panel-body"><img src="/vertical.jpg"><b>品番</b>: ABC-001<br><b>メーカー</b>: <a>甲公司</a><br><b>ジャンル</b>: <a>甲</a> <a>乙</a><br><b>配信開始日</b>: 2024/03/01<br><b>収録時間</b>: 110分<br><div class="row"><div class="col-md-12">真实剧情内容</div></div></div>
 <a href="/snapshot/1"><img src="/wide.jpg"></a><a href="/snapshot/2"><img src="/still.jpg"></a>`)
		default:
			t.Errorf("错误详情 %s", r.URL.Path)
		}
	}))
	defer server.Close()
	svc := NewScraperService(nil, "", "", "", "", time.Second)
	svc.ConfigureAVScraperConfig(AVScraperConfig{BaseURL: server.URL, SiteURLs: map[string]string{"jav321": server.URL}, Timeout: time.Second})
	snap := svc.scanSite(context.Background(), models.AVProfile{Code: "ABC-1", AVContent: models.AVContent{OriginalCode: "ABC-001"}}, "jav321")
	for k, v := range map[string]string{"queries": "ABC-001", "title": "影片乙", "studio": "甲公司", "overview": "真实剧情内容", "runtime": "110", "tags": "甲、乙", "distribution_date": "2024-03-01", "extrafanart": server.URL + "/still.jpg", "poster_url": server.URL + "/vertical.jpg", "thumb_url": server.URL + "/wide.jpg"} {
		if snap.Fields[k] != v {
			t.Fatalf("字段 %s 缺失或不一致 %+v", k, snap)
		}
	}
}

func TestAVCoreRejectQueryEcho(t *testing.T) {
	c, _ := parseJav321SearchCandidate("<h3>ABC-001 无真实品番</h3>", "ABC-001", "https://example.invalid")
	if c.Code != "" {
		t.Fatal("查询词或标题被当成品番")
	}
	c, _ = (&javDBDetailParser{}).Parse(`<h2 class="title is-4">ABC-001 不能用标题推断</h2>`, "/v/ABC-001", "")
	if c.Code != "" {
		t.Fatal("标题或路径被当成番号")
	}
}
