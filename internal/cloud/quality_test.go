package cloud

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCloudQualities(t *testing.T) {
	const base = "https://115.com/a/main.m3u8"
	const raw = `#EXTM3U
#EXT-X-STREAM-INF:NAME="HD",BANDWIDTH=9000000
low.m3u8?private=1
#EXT-X-STREAM-INF:NAME="UD",RESOLUTION=1920x1080,BANDWIDTH=3000000
hi.m3u8
#EXT-X-STREAM-INF:RESOLUTION=1920x1080,BANDWIDTH=4000000
best.m3u8
#EXT-X-STREAM-INF:NAME="BD"
https://evil.org/a`
	list := parseVariants(base, raw)
	if len(list) != 3 || list[0].addr != "https://115.com/a/best.m3u8" || list[2].Label != "720P" || list[0].ID == list[1].ID {
		t.Fatal(list)
	}
	b, _ := json.Marshal(list)
	if strings.Contains(string(b), "private") || strings.Contains(string(b), "https") {
		t.Fatal("上游信息泄漏")
	}
	next := parseVariants(base, strings.ReplaceAll(raw, "private=1", "private=2"))
	if list[2].ID != next[2].ID {
		t.Fatal("临时地址变更不应改变档位")
	}
}
