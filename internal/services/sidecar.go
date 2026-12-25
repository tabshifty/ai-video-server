package services

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"video-server/internal/cloud"
)

var languageSuffix = regexp.MustCompile(`(?i)^(?:[-. _\[\]()（）【】]+(?:zh[-_]?(?:cn|tw|hans|hant)|cn|chs|cht|chi|zho|zh|eng?|ja|jpn|kor|ko|fr|fra|ger|de|es|简体中文|繁体中文|简体|繁体|简中|繁中|中文|英文|中英|双语|日语|日文|国语|简英|繁英|forced|sdh|default|字幕|简|繁|英|双))+[\]）)】]*$`)

func stem(s string) string { return strings.TrimSpace(strings.TrimSuffix(s, filepath.Ext(s))) }
func SidecarMatch(video, subtitle string) bool {
	if _, err := subtitleUploadPlanForFilename(subtitle); err != nil {
		return false
	}
	v, s := strings.ToLower(stem(video)), strings.ToLower(stem(subtitle))
	if v == "" || !strings.HasPrefix(s, v) {
		return false
	}
	return v == s || languageSuffix.MatchString(s[len(v):])
}

func subtitleLanguage(name string) string {
	name = strings.ToLower(name)
	for _, item := range []struct {
		code   string
		tokens []string
	}{
		{"zh-Hant", []string{"cht", "繁", "zh-tw", "zh-hant"}},
		{"zh-Hans", []string{"chs", "简", "zh-cn", "zh-hans"}},
		{"zh", []string{"中文", "中英", ".zh", ".chi", "zho"}},
		{"en", []string{"英文", ".en", "eng"}},
		{"ja", []string{"日语", "日文", ".ja", "jpn"}},
	} {
		for _, word := range item.tokens {
			if strings.Contains(name, word) {
				return item.code
			}
		}
	}
	return ""
}

// SUP 由带 90 kHz 时间戳的 PG 段构成。只接收完整显示集，避免损坏的位图耗尽电视内存。
func validateSUPFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if stat, err := f.Stat(); err != nil || stat.Size() > 128<<20 {
		return errors.New("SUP 文件不可读或超过 128 MB")
	}
	return validateSUP(f)
}
func validateSUP(r io.Reader) error {
	invalid := errors.New("SUP 文件不完整或不是蓝光 PGS 字幕")
	var header [13]byte
	buf := make([]byte, 65535)
	opened, hasBitmap, complete := false, false, false
	for {
		_, err := io.ReadFull(r, header[:])
		if err == io.EOF && complete && hasBitmap && !opened {
			return nil
		}
		if err != nil || string(header[:2]) != "PG" {
			return invalid
		}
		n := int(binary.BigEndian.Uint16(header[11:]))
		if _, err := io.ReadFull(r, buf[:n]); err != nil {
			return invalid
		}
		switch header[10] {
		case 0x16:
			if opened || n < 11 || binary.BigEndian.Uint16(buf[:]) == 0 || binary.BigEndian.Uint16(buf[2:]) == 0 || buf[10] > 8 || n < 11+8*int(buf[10]) {
				return invalid
			}
			opened = true
		case 0x15:
			if !opened || n < 4 {
				return invalid
			}
			if buf[3]&0x80 != 0 {
				if n < 11 {
					return invalid
				}
				w, h := binary.BigEndian.Uint16(buf[7:]), binary.BigEndian.Uint16(buf[9:])
				if w == 0 || h == 0 || w > 4096 || h > 2160 {
					return invalid
				}
				hasBitmap = true
			}
		case 0x14, 0x17:
			if !opened {
				return invalid
			}
		case 0x80:
			if !opened || n != 0 {
				return invalid
			}
			opened = false
			complete = true
		default:
			return invalid
		}
	}
}

func sidecarKey(video, sub cloud.DriveFile) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join([]string{video.Account, video.ID, sub.ID, sub.SHA}, "/"))))
}

func (s *SubtitleService) AttachSidecar(ctx context.Context, d *cloud.Drive, id uuid.UUID, video, sub cloud.DriveFile, manual bool) error {
	if sub.Account != video.Account || !sub.IsSubtitle() {
		return errors.New("账号或字幕选择无效")
	}
	key := sidecarKey(video, sub)
	exists, err := s.repo.SkipSidecar(ctx, id, key, manual)
	if err != nil || exists {
		return err
	}
	src, err := d.OpenSubtitle(ctx, sub)
	if err != nil {
		return err
	}
	defer src.Close()
	suffix := stem(sub.Name)
	if SidecarMatch(video.Name, sub.Name) {
		suffix = strings.TrimPrefix(strings.ToLower(suffix), strings.ToLower(stem(video.Name)))
	}
	_, err = s.saveReader(ctx, id, sub.Name, sub.Size, src, subtitleLanguage(suffix), stem(sub.Name), false, &sidecarBinding{video: video, key: key, manual: manual})
	return err
}

type sidecarBinding struct {
	video         cloud.DriveFile
	key           string
	manual        bool
	embeddedIndex *int
}

func subtitleFolder(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "subs", "sub", "subtitles", "字幕":
		return true
	}
	return false
}

// 同一轮连续配集共用目录快照，手工扫描始终重新读取。
type SubtitleDirectory struct {
	account, parent string
	files           []cloud.DriveFile
}

func (dir *SubtitleDirectory) read(ctx context.Context, d TVDirectoryReader, video cloud.DriveFile) ([]cloud.DriveFile, error) {
	if video.Parent == "" {
		return nil, errors.New("无法确定原片目录")
	}
	if dir.account != video.Account || dir.parent != video.Parent {
		dirs := []string{video.Parent}
		var files []cloud.DriveFile
		for i := 0; i < len(dirs); i++ {
			if len(dirs) > 8 {
				return nil, errTVScan
			}
			for page := 1; ; page++ {
				p, err := d.BrowseAccount(ctx, uuid.Nil, dirs[i], "", page, video.Account, true)
				if err != nil {
					return nil, err
				}
				if p.Total > 5000 || len(p.Items) != min(50, p.Total-(page-1)*50) {
					return nil, errTVScan
				}
				for _, f := range p.Items {
					if f.Account != video.Account || !f.Folder && f.Parent != dirs[i] {
						return nil, errTVScan
					}
					if i == 0 && f.Folder && subtitleFolder(f.Name) {
						dirs = append(dirs, f.ID)
					}
					if f.IsSubtitle() || i == 0 && f.Valid() {
						files = append(files, f)
					}
				}
				if page*50 >= p.Total {
					break
				}
			}
		}
		*dir = SubtitleDirectory{video.Account, video.Parent, files}
	}
	found := false
	var matches []cloud.DriveFile
	for _, f := range dir.files {
		if f.ID == video.ID && f.Pick == video.Pick && f.Name == video.Name {
			found = true
		}
		if f.IsSubtitle() && SidecarMatch(video.Name, f.Name) {
			matches = append(matches, f)
		}
	}
	if !found {
		return nil, errTVScan
	}
	return matches, nil
}

func (s *SubtitleService) ScanSidecars(ctx context.Context, d *cloud.Drive, id uuid.UUID, video cloud.DriveFile, dir *SubtitleDirectory) (int, error) {
	if video.Parent == "" {
		if err := d.InspectVideo(ctx, &video); err != nil {
			return 0, err
		}
	}
	items, err := dir.read(ctx, d, video)
	if err != nil {
		return 0, err
	}
	if len(items) > 24 {
		return 0, errors.New("匹配过多，请手动选择")
	}
	var failed int
	for _, sub := range items {
		if err := s.AttachSidecar(ctx, d, id, video, sub, false); err != nil {
			failed++
		}
	}
	if failed > 0 {
		return len(items), fmt.Errorf("%d 条字幕关联失败", failed)
	}
	return len(items), nil
}
