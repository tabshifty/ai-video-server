package services

import (
	"bytes"
	"context"
	"encoding/binary"
	"github.com/google/uuid"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"video-server/internal/cloud"
	"video-server/internal/repository"
)

func TestSidecarNames(t *testing.T) {
	for _, tt := range []struct {
		video, sub string
		ok         bool
	}{
		{"甲.S02E01.mkv", "甲.S02E01.chs.eng.sup", true},
		{"甲.S02E01.mkv", "甲.S02E02.srt", false},
		{"甲.S02E01.mkv", "乙.S02E01.srt", false},
		{"甲.S02E01.mkv", "甲.S02E010.srt", false},
		{"甲.S02E01.mkv", "甲.S02E01.srt.exe", false},
		{"01.mp4", "01.zh-Hans.ass", true},
		{"电影.2025.mkv", "电影.2025.简体中文.SRT", true},
		{"电影.mkv", "电影.续集.sup", false},
	} {
		if SidecarMatch(tt.video, tt.sub) != tt.ok {
			t.Errorf("%+v", tt)
		}
	}
}
func TestSUPValidation(t *testing.T) {
	plan, err := subtitleUploadPlanForFilename("字幕.SUP")
	if err != nil || plan.StoredFormat != "sup" || plan.StoredMIMEType != "application/pgs" {
		t.Fatal(plan, err)
	}
	if validateSUP(bytes.NewReader([]byte("PG invalid"))) == nil {
		t.Fatal("伪造字幕")
	}
}

func generatedPGS() []byte {
	var buf bytes.Buffer
	segment := func(ms uint32, kind byte, payload ...byte) {
		buf.WriteString("PG")
		binary.Write(&buf, binary.BigEndian, ms*90)
		binary.Write(&buf, binary.BigEndian, uint32(0))
		buf.WriteByte(kind)
		binary.Write(&buf, binary.BigEndian, uint16(len(payload)))
		buf.Write(payload)
	}
	segment(1000, 0x16, 7, 128, 4, 56, 16, 0, 0, 128, 0, 0, 1, 0, 0, 0, 0, 3, 192, 3, 42)
	segment(1000, 0x17, 1, 0, 3, 192, 3, 42, 0, 4, 0, 1)
	segment(1000, 0x14, 0, 0, 1, 255, 128, 128, 255)
	segment(1000, 0x15, 0, 0, 0, 192, 0, 0, 11, 0, 4, 0, 1, 0, 131, 1, 0, 1, 0, 0)
	segment(1000, 0x80)
	segment(3000, 0x16, 7, 128, 4, 56, 16, 0, 1, 0, 0, 0, 0)
	segment(3000, 0x80)
	return buf.Bytes()
}

func TestGeneratedPGS(t *testing.T) {
	sample := generatedPGS()
	if err := validateSUP(bytes.NewReader(sample)); err != nil {
		t.Fatal(err)
	}
	if validateSUP(bytes.NewReader(sample[:len(sample)-1])) == nil {
		t.Fatal("截断后仍通过")
	}
}

func TestCloudEmbeddedMatroska(t *testing.T) {
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skip(name)
		}
	}
	dir := t.TempDir()
	sup, srt, mkv := filepath.Join(dir, "test.sup"), filepath.Join(dir, "test.srt"), filepath.Join(dir, "test.mkv")
	if err := os.WriteFile(sup, generatedPGS(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srt, []byte("1\n00:00:01,000 --> 00:00:02,000\n测试字幕\n\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=s=160x90:d=4", "-i", sup, "-i", srt, "-map", "0:v", "-map", "1:s", "-map", "2:s", "-c:v", "mpeg4", "-c:s", "copy", "-metadata:s:s:0", "language=chi", mkv)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	body, err := os.ReadFile(mkv)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	n := int64(len(body))
	tracks, err := probeTracks(ctx, bytes.NewReader(body), n)
	if err != nil || len(tracks) != 2 || tracks[0].Output != "sup" || tracks[1].Output != "vtt" || tracks[0].Tags.Language != "chi" {
		t.Fatal(err, tracks)
	}
	for _, track := range tracks {
		payload, err := extractTrack(ctx, bytes.NewReader(body), n, track)
		if err != nil {
			t.Fatal(err, track)
		}
		if track.Output == "sup" {
			if err = validateSUP(bytes.NewReader(payload)); err != nil {
				t.Fatal(err)
			}
		} else if !bytes.Contains(payload, []byte("测试字幕")) {
			t.Fatal("文本字幕丢失")
		}
	}
	tracks, err = probeTracks(ctx, bytes.NewReader(body), maxExtractSource+1)
	if err != nil || tracks[0].Output != "" || tracks[1].Output != "" {
		t.Fatal("大文件不可整片提取")
	}
}

type subtitleTree map[string][]cloud.DriveFile

func (tree subtitleTree) BrowseAccount(_ context.Context, _ uuid.UUID, dir, _ string, _ int, account string, _ bool) (cloud.Page, error) {
	p := cloud.Page{Total: len(tree[dir])}
	for _, f := range tree[dir] {
		f.Account = account
		f.Parent = dir
		f.Pick = "private"
		f.Size = 1024
		p.Items = append(p.Items, f)
	}
	return p, nil
}

func TestSubtitleFolderScope(t *testing.T) {
	tree := subtitleTree{
		"1": {{ID: "10", Name: "01.mkv"}, {ID: "11", Name: "01.zh.srt"}, {ID: "2", Name: "Subs", Folder: true}, {ID: "3", Name: "其他", Folder: true}},
		"2": {{ID: "21", Name: "01.cht.sup"}, {ID: "22", Name: "02.srt"}},
		"3": {{ID: "31", Name: "01.其他.srt"}, {ID: "32", Name: "01.ass"}},
	}
	ctx := context.Background()
	_, files, err := ReadTVDirectory(ctx, tree, repository.TVScan{Directory: "1", Account: "115"}, func(int) error { return nil })
	if err != nil || len(files) != 1 || len(files[0].SubtitleNames) != 2 {
		t.Fatal(err, files)
	}
	dir := SubtitleDirectory{}
	f := files[0].File
	matches, err := dir.read(ctx, tree, f)
	if err != nil || len(matches) != 2 {
		t.Fatal(err, matches)
	}
	f.ID = "99"
	if _, err = dir.read(ctx, tree, f); err == nil {
		t.Fatal("未校验原片身份")
	}
}
