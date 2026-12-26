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

func TestSeparateAudioRenditionsStayWithTheirVariant(t *testing.T) {
	const base = "https://115.com/a/master.m3u8"
	const raw = `#EXTM3U
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="mix",NAME="5.1",LANGUAGE="chi",DEFAULT=YES,URI="main.m3u8?secret=1,2"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="mix",NAME="5.1",LANGUAGE="chi",DEFAULT=NO,URI="other.m3u8?secret=2"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="mix",NAME="stereo",LANGUAGE="chi",DEFAULT=NO,URI="stereo.m3u8"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="unrelated",NAME="other",URI="exclude.m3u8"
#EXT-X-MEDIA:TYPE=SUBTITLES,GROUP-ID="mix",NAME="sub",URI="sub.m3u8"
#EXT-X-STREAM-INF:BANDWIDTH=7500000,RESOLUTION=3840x1600,AUDIO="mix",NAME="BD"
v.m3u8?secret=1
#EXT-X-STREAM-INF:BANDWIDTH=3000000,RESOLUTION=1920x800,NAME="UD"
legacy.m3u8`
	qs := parseVariants(base, raw)
	if len(qs) != 2 || len(qs[0].audio) != 3 || len(qs[1].audio) != 0 {
		t.Fatal("未保留当前画质的三条独立音轨")
	}
	q := qs[0]
	p := q.masterPlaylist()
	if strings.Count(p.Text, "#EXT-X-MEDIA:") != 3 || strings.Count(p.Text, "DEFAULT=YES") != 1 ||
		!strings.Contains(p.Text, `NAME="音轨 1 · 5.1"`) || !strings.Contains(p.Text, `NAME="音轨 2 · 5.1"`) ||
		!strings.Contains(p.Text, `LANGUAGE="zh"`) || !strings.Contains(p.Text, `AUDIO="audio"`) {
		t.Fatal(p.Text)
	}
	menu, _ := json.Marshal(qs)
	if strings.Contains(p.Text+string(menu), "secret") || strings.Contains(p.Text+string(menu), "https:") {
		t.Fatal("不应输出上游清单地址")
	}
	for track, want := range map[string]string{"video": "v.m3u8?secret=1", "a1": "main.m3u8?secret=1,2", "a2": "other.m3u8?secret=2", "a3": "stereo.m3u8"} {
		if !strings.Contains(p.Text, "index.m3u8?quality="+q.ID+"&track="+track) || q.trackURL(track) != "https://115.com/a/"+want {
			t.Fatal("子清单选轨错误", track)
		}
		leaf, _ := parseMedia(base, "#EXTM3U\n#EXTINF:10,\ns.ts\n#EXT-X-ENDLIST")
		leaf.bindPlayback(q.ID, track)
		if !strings.Contains(leaf.Text, "0.ts?quality="+q.ID+"&track="+track) {
			t.Fatal(leaf.Text)
		}
	}
	for _, track := range []string{"a0", "a01", "a4", "a1&track=a2", "https://evil.org"} {
		if q.trackURL(track) != "" {
			t.Fatal("接受了非法音轨", track)
		}
	}
	if qs[1].trackURL("a1") != "" || qs[1].trackURL("video") != "" {
		t.Fatal("不能跨画质借用轨道")
	}
}

func TestRejectUnsafeSeparateAudio(t *testing.T) {
	const raw = `#EXTM3U
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="g",NAME="5.1",URI="https://115.com.evil.test/bad"
#EXT-X-STREAM-INF:BANDWIDTH=1,AUDIO="g"
video.m3u8`
	if len(parseVariants("https://115.com/a/master.m3u8", raw)) != 0 {
		t.Fatal("不能静默返回无声视频或取用非白名单音轨")
	}
}

func TestPlaybackStreamRequiresFixedQualityForEachTrack(t *testing.T) {
	const id = "0123456789abcdef"
	for _, tc := range []struct {
		quality, track string
		valid          bool
	}{
		{"", "", true}, {id, "", true}, {id, "video", true}, {id, "a1", true},
		{"", "video", false}, {"", "a1", false}, {"original", "a1", false},
		{id, "a0", false}, {id, "a01", false}, {id, "a100", false}, {id, "video&track=a1", false},
	} {
		if validPlaybackStream(tc.quality, tc.track) != tc.valid {
			t.Errorf("画质 %q 轨道 %q 校验不符", tc.quality, tc.track)
		}
	}
}

func TestMuxedAudioKeepsOriginalPlaylistPaths(t *testing.T) {
	const base = "https://115.com/master.m3u8"
	const raw = `#EXTM3U
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="g",NAME="默认",DEFAULT=YES
#EXT-X-STREAM-INF:BANDWIDTH=4000000,AUDIO="g"
mix.m3u8`
	list := parseVariants(base, raw)
	if len(list) != 1 || len(list[0].audio) != 0 || list[0].trackURL("") != "https://115.com/mix.m3u8" {
		t.Fatal("内嵌音轨不能拆成独立清单")
	}
	p, err := parseMedia(base, "#EXTM3U\n#EXTINF:10,\nmix.ts\n#EXT-X-ENDLIST")
	if err != nil {
		t.Fatal(err)
	}
	p.bindPlayback(list[0].ID, "")
	if !strings.Contains(p.Text, "0.ts?quality="+list[0].ID+"\n") || strings.Contains(p.Text, "track=") {
		t.Fatal(p.Text)
	}
}
