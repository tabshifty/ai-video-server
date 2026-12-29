package services

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"video-server/internal/models"
)

func namedFiles(paths ...string) (ArchiveWorkspaceDraft, []models.ArchiveImportFileListItem) {
	var files []models.ArchiveImportFileListItem
	for _, path := range paths {
		kind := "video"
		if strings.HasSuffix(path, ".jpg") {
			kind = "image"
		}
		files = append(files, models.ArchiveImportFileListItem{ID: uuid.New(), EntryType: "file", Status: "pending", RelativePath: path, MediaKind: kind})
	}
	return newArchiveWorkspace(models.ArchiveImportBatch{Title: "旅行视频合集"}, files, nil, true), files
}

func TestArchiveAssistantNamedInputs(t *testing.T) {
	d, files := namedFiles("www.example.com@春游/V/旅行网.cn@甲散步 01.mp4", "www.example.com@春游/V/乙海边 [] (05).mp4", "www.example.com@春游/P/001.jpg")
	node := d.Files[files[0].ID.String()]
	node.Name = "www.example.net@甲散步 01.mp4"
	title := "私人手工标题"
	node.Config.Title = &title
	d.Files[files[0].ID.String()] = node
	units, skipped := assistantUnits(d, files, nil)
	raw, err := json.Marshal(units)
	if err != nil || len(units) != 3 || skipped != 0 || !strings.Contains(string(raw), "甲散步") || !strings.Contains(string(raw), "乙海边") || !strings.Contains(string(raw), "春游") {
		t.Fatalf("需要清洗过的细分清单 %s %v", raw, err)
	}
	for _, s := range []string{"example.", "私人手工标题", "旅行网", "[]", "@", ".mp4", files[0].ID.String(), d.Groups[0].ID} {
		if strings.Contains(string(raw), s) {
			t.Fatalf("不应发送 %s", s)
		}
	}
}

func TestArchiveAssistantCleaningAndNumbers(t *testing.T) {
	for input, want := range map[string]string{
		"★【www.example.com】◇夏天 05":          "夏天 05",
		"www.example.com@Travel.Sunrise 01": "Travel.Sunrise 01",
		"www.example.com-海边 05":             "海边 05",
		"【www.example.la】@海边 [] () 05":      "海边 05",
		"https://example.com/path@夏天":       "夏天",
		"海边 甲名 user@example.org #北海":        "海边 甲名 北海",
		"  /private/test/北海":                "北海",
		"电报群福利 微信:abc789 夏天":                "夏天",
		"普通话 #Sunrise EP0098":               "普通话 Sunrise EP0098",
		"旅行网.cn@海边 ０５":                      "海边 05",
	} {
		if got := cleanAssistantName(input); got != want {
			t.Errorf("%q -> %q, want %q", input, got, want)
		}
	}
	for input, want := range map[string]string{"散步 05": "05", "散步（07）": "07", "2026-06-09": "", "VID_20251202_102356": "", "EP0012": "0012"} {
		if got := assistantNumber(cleanAssistantName(input)); got != want {
			t.Errorf("%q -> %q, want %q", input, got, want)
		}
	}
}

// 用虚构名称重建同规模清单。两个目录内的少数文件实际属于第二个主体。
func TestArchiveAssistantMixedSubjects(t *testing.T) {
	var paths []string
	add := func(n int, pattern string) {
		for i := 1; i <= n; i++ {
			paths = append(paths, fmt.Sprintf(pattern, i))
		}
	}
	add(19, "西湖/TP/%03d.jpg")
	for _, place := range []string{"码头", "山路", "小溪", "湖畔", "清晨"} {
		paths = append(paths, "西湖/Vlog/"+place+".mp4")
	}
	add(3, "西湖/Vlog/东湖散步 %02d.mp4")
	add(12, "西湖/SP/风景 %02d.mp4")
	for _, i := range []int{1, 5, 7, 10, 11, 12, 13, 14, 15, 16} {
		paths = append(paths, fmt.Sprintf("西湖/长/日落 %02d.mp4", i))
	}
	paths = append(paths, "西湖/长/东湖骑行.mp4")
	for _, place := range []string{"风", "雨", "雪", "水", "雾", "花", "光", "天", "山", "松", "鸟"} {
		paths = append(paths, "南湖/"+place+".mp4")
	}
	for _, day := range []string{"5月3日", "5月4日", "5月5日"} {
		add(2, "南湖/"+day+"/看景 %d.mp4")
	}
	add(53, "北湖/V/VID_20260101_123000_%03d.mp4")
	paths = append(paths, "北湖/长/1.mp4", "北湖/长/[] (1).mp4", "北湖/长/[] (3).mp4")
	for _, place := range []string{"初春", "盛夏", "深秋", "严冬", "雨季"} {
		paths = append(paths, "北湖/长/"+place+".mp4")
	}
	d, files := namedFiles(paths...)
	units, skipped := assistantUnits(d, files, nil)
	if len(files) != 128 || skipped != 0 || len(d.Groups) != 10 || len(units) != 32 {
		t.Fatalf("文件 %d 跳过 %d 分组 %d 单元 %d", len(files), skipped, len(d.Groups), len(units))
	}
	groups := []assistantPartition{{Name: "西湖"}, {Name: "东湖"}, {Name: "南湖"}, {Name: "北湖"}}
	titles := map[string]string{}
	for _, u := range units {
		i := 0
		switch {
		case strings.Contains(u.Names[0], "东湖"):
			i = 1
		case u.Dirs[0] == "南湖":
			i = 2
		case u.Dirs[0] == "北湖":
			i = 3
		}
		groups[i].IDs = append(groups[i].IDs, u.ID)
		suffix := "短片 {序}"
		switch {
		case u.Kind == "image":
			suffix = "图片 {序}"
		case u.Date != "":
			suffix = "{日期} {号}"
		case u.Dirs[len(u.Dirs)-1] == "长":
			suffix = "长片续 · 续集 单段 {序}"
		}
		titles[u.ID] = "{总} · {主体} · " + suffix
	}
	raw, err := json.Marshal(map[string]any{"root": "旅行视频合集", "groups": groups, "titles": titles})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := assistantGroups(units, string(raw))
	if err != nil || len(rows) != 4 {
		t.Fatal(err, len(rows))
	}
	catalog := []ArchiveCollectionOption{{ID: uuid.New(), Name: "旅行", Kind: "video", Active: true}, {ID: uuid.New(), Name: "旅行", Kind: "image", Active: true}}
	d.Template.VideoCollectionIDs = workspaceSlicePointer([]uuid.UUID{catalog[0].ID})
	if err = bindAssistantTargets(rows, d, catalog); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	targets := map[uuid.UUID]bool{}
	topics := map[string]bool{}
	for i, want := range []int{46, 4, 17, 61} {
		r := rows[i]
		if r.Count != want || len(r.Suggestions) != want || i == 0 && (r.Images != 19 || r.Videos != 27 || len(r.Targets) != 4) || i == 1 && len(r.Sources) != 2 {
			t.Fatalf("第%d组数量错误 %d, %d", i, r.Count, len(r.Suggestions))
		}
		for _, dest := range r.Targets {
			if dest.Name == r.Name && !dest.Reuse {
				topics[dest.Kind+"/"+dest.Name] = true
				continue
			}
			if !dest.Reuse || dest.Name != "旅行" {
				t.Fatal(dest)
			}
			targets[dest.existing] = true
		}
		for id, title := range r.Suggestions {
			if title == "" || seen[title] || strings.Contains(title, "续") || strings.Contains(title, "单段") || strings.Contains(title, "VID_") || strings.Contains(title, "· ·") || !strings.Contains(title, r.Name) {
				t.Fatal("重复或无依据的标题", title)
			}
			if strings.HasSuffix(d.Files[id].Name, ".jpg") && strings.Contains(title, "视频") {
				t.Fatal(title)
			}
			seen[title] = true
		}
	}
	if len(topics) != 5 || !topics["image/西湖"] {
		t.Fatalf("需 4 个主题视频合集和 1 个图集，实际 %v", topics)
	}
	if len(seen) != 128 || len(targets) != 2 || !seen["旅行视频合集 · 西湖 · 长片 05"] || !seen["旅行视频合集 · 西湖 · 长片 10"] || !seen["旅行视频合集 · 南湖 · 5月4日 02"] {
		t.Fatal("遗失原始编号、日期或合集", len(seen), len(targets))
	}
}

func TestArchiveAssistantTopicEvidence(t *testing.T) {
	d, files := namedFiles("春游/V/课程 01.mp4")
	units, _ := assistantUnits(d, files, nil)
	for _, tc := range []struct {
		group, collection, reason, want string
		review                          bool
	}{
		{"课程", "课程", "独立题材", "课程", false},
		{"课程", "", "", "课程", false},
		{"课程", "不存在的主题", "目录不同", "课程", true},
		{"课程", "V", "介质不同", "课程", true},
		{"V", "", "", "", true},
		{"V", "V", "V 是本批次独立作品名称", "V", true},
		{"虚构组", "虚构主题", "缺少证据", "", true},
	} {
		body := fmt.Sprintf(`{"groups":[{"name":%q,"ids":["G1"],"collection":%q,"reason":%q}]}`, tc.group, tc.collection, tc.reason)
		rows, err := assistantGroups(units, body)
		if err != nil || bindAssistantTargets(rows, d, nil) != nil {
			t.Fatal(tc, err)
		}
		r := rows[0]
		if !r.Targets[0].Shared || r.Targets[0].Name != "旅行视频合集" || r.Review != tc.review || (tc.want == "" && len(r.Targets) != 1) || (tc.want != "" && (len(r.Targets) != 2 || r.Targets[1].Shared || r.Targets[1].Name != tc.want)) {
			t.Fatalf("%+v %+v", tc, r)
		}
	}
}

func TestArchiveAssistantMultipleSeries(t *testing.T) {
	d, files := namedFiles("海边/1.mp4", "海边/2.mp4", "海边/3.mp4", "海边/(1).mp4", "海边/(3).mp4", "海边/(4).mp4", "海边/VID_20250101_235727.mp4", "海边/航拍 第03集.mp4", "海边/航拍 第07集.mp4")
	units, _ := assistantUnits(d, files, nil)
	if len(units) != 4 {
		t.Fatalf("不同编号系列应保留独立线索，得到 %d 个单元", len(units))
	}
	rows, err := assistantGroups(units, `{"root":"旅行","groups":[{"name":"海边","ids":["G3","G4","G2","G1"]}],"titles":{"G1":"{总} · {主体} · 长片 {号}","G2":"{总} · {主体} · 长片续 {序}","G3":"{总} · {主体} · 长片 单段","G4":"{总} · {主体} · 航拍 {号}"}}`)
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range files {
		want := fmt.Sprintf("旅行 · 海边 · 长片 %02d", i+1)
		if i >= 7 {
			want = "旅行 · 海边 · 航拍 · " + []string{"第03集", "第07集"}[i-7]
		}
		if got := rows[0].Suggestions[f.ID.String()]; got != want {
			t.Errorf("第%d项 %q want %q", i+1, got, want)
		}
	}
}
