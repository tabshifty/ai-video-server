package services

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
)

type ltxScanDrive interface {
	ltxInspector
	magnetBrowser
}

const (
	ltxExtra    = "疑似样片、预告或广告"
	ltxSmall    = "文件小于 300 MiB"
	ltxShort    = "已知时长不足 10 分钟"
	ltxNoCode   = "未识别出可靠番号"
	ltxConflict = "存在其他番号或多个番号"
	ltxParts    = "疑似分段或合集"
)

var ltxSegment = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:cd|disc|disk|part|pt|vol)[_ .-]*[0-9a-z][0-9]*(?:[^a-z0-9]|$)|(?:[0-9][_ .-]+(?:0?[1-9]|[ab])|[0-9]{2,6}[ab])(?:\.[a-z0-9]+$|/)|合集|合辑|分段|[上下前后][篇集部卷]|第[一二三四五六七八九十0-9]+[段集部]`)
var ltxAd = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:advertisement|bonus|extras?|teaser)(?:[^a-z0-9]|$)|廣告|預告|樣片`)

// 带来源后缀的目录和文件都可能在后缀前标注分段，如 ABC-001_2_LTX_98T。
func hasLTXSegment(relative string) bool {
	if strings.Contains(relative, "98") {
		parts := strings.Split(relative, "/")
		for i, part := range parts {
			parts[i], _ = cloud.SplitLTXFilename(part)
		}
		relative = strings.Join(parts, "/")
	}
	return ltxSegment.MatchString(relative)
}

// ltxCandidate 保留视频和过滤理由。番号必须来自文件名，目录里的其他番号只作为冲突证据。
func ltxCandidate(f cloud.DriveFile, relative, code string) models.LTXDriveFile {
	// 网盘原名本身可含斜杠。仅将原名之前的部分作为目录，原名中的分隔符不能隐藏其他番号。
	dirs := cloud.MaskLTXVersion(strings.TrimSuffix(relative, f.Name))
	name := cloud.MaskLTXVersion(f.Name)
	name = strings.ReplaceAll(strings.ReplaceAll(name, "/", "／"), `\`, "＼")
	c := models.LTXDriveFile{ID: uuid.New(), Path: relative, Size: f.Size, Duration: f.Duration, Code: OriginalAVCode(name), File: f}
	relative = dirs + name
	expected := RecognizeAVCode(code)
	switch {
	case magnetExtra.MatchString(relative) || ltxAd.MatchString(relative):
		c.Reason = ltxExtra
	case hasLTXSegment(relative):
		c.Reason = ltxParts
	case expected == "" || AmbiguousAVCode(name) || c.Code != "" && RecognizeAVCode(c.Code) != expected:
		c.Reason = ltxConflict
	case f.Size < 300<<20:
		c.Reason = ltxSmall
	case f.Duration > 0 && f.Duration < 600:
		c.Reason = ltxShort
	case c.Code == "":
		c.Reason = ltxNoCode
	}
	if c.Reason != ltxExtra {
		for _, folder := range strings.Split(strings.TrimSuffix(dirs, "/"), "/") {
			if n := RecognizeAVCode(folder); AmbiguousAVCode(folder) || n != "" && n != expected {
				c.Reason = ltxConflict
				break
			}
		}
	}
	c.Suspect = c.Reason != ""
	return c
}

// pickLTXFile 其他有番号的正片、分段和冲突均需人工核对。无番号的较小视频也参与三倍比较。
func pickLTXFile(files []models.LTXDriveFile) uuid.UUID {
	var winner *models.LTXDriveFile
	var runner int64
	for i := range files {
		f := &files[i]
		switch f.Reason {
		case ltxExtra, ltxSmall, ltxShort:
			continue
		case ltxNoCode:
			runner = max(f.Size, runner)
		case "":
			if winner != nil {
				return uuid.Nil
			}
			winner = f
		default:
			return uuid.Nil
		}
	}
	if winner == nil || winner.Size <= 0 || runner > (winner.Size-1)/3 {
		return uuid.Nil
	}
	return winner.ID
}

// scanLTX 先核实任务根，禁止将保存目录作为扫描起点。目录遍历沿用磁力批次的完整分页与上限。
func scanLTX(ctx context.Context, d ltxScanDrive, t models.CloudDownloadTask, code string) ([]models.LTXDriveFile, error) {
	if t.CloudUserID != t.Target.Account || t.CloudParentID != t.Target.ID || t.CloudFileID == t.Target.ID || t.CloudFileID == "" || t.CloudFileID == "0" {
		return nil, errors.New("无法确认本次下载的独立结果，请核对账号及目录")
	}
	root, err := d.InspectItem(ctx, t.CloudUserID, t.CloudFileID)
	if err != nil || root.ID != t.CloudFileID || root.Account != t.CloudUserID || root.Parent != t.Target.ID {
		return nil, errors.New("无法在专用目录核实下载结果，请检查 115 后重扫")
	}
	if !root.Folder {
		if !root.Valid() || root.Size <= 0 || t.PickCode != "" && t.PickCode != root.Pick {
			return nil, errors.New("实际文件不是可核验的单个视频")
		}
		if t.DeclaredSize != nil && *t.DeclaredSize > 0 && *t.DeclaredSize != root.Size {
			return nil, errors.New("实际视频大小与云下载回执不同，请核对原文件")
		}
		if t.Protocol == "ed2k" {
			link, err := cloud.ParseLink(t.SourceURL)
			if err != nil || link.SizeBytes != nil && *link.SizeBytes > 0 && *link.SizeBytes != root.Size {
				return nil, errors.New("实际视频大小与 ED2K 来源不符")
			}
		}
		return []models.LTXDriveFile{ltxCandidate(root, root.Name, code)}, nil
	}
	if t.Protocol != "magnet" || t.CloudFileCategory == 1 {
		return nil, errors.New("单文件任务返回了目录，请核对 115 结果")
	}
	files, err := scanMagnet(ctx, d, t)
	if err != nil {
		return nil, err
	}
	out := make([]models.LTXDriveFile, 0, len(files))
	for _, entry := range files {
		if entry.File.Parent == "" || entry.File.Parent == t.Target.ID {
			return nil, errors.New("目录内文件的归属不明")
		}
		// 任务根名称也可能标明合集、分段或另一番号。界面仍从根内显示相对路径。
		item := ltxCandidate(entry.File, root.Name+"/"+entry.Path, code)
		item.Path = entry.Path
		out = append(out, item)
	}
	return out, nil
}

// VerifyLTXFile 预览和发布都从当前候选恢复身份，再核对网盘中的原件及完整父目录链。
func VerifyLTXFile(ctx context.Context, repo *repository.VideoRepository, drive *cloud.Drive, taskID int64, candidateID uuid.UUID) (cloud.DriveFile, error) {
	if drive == nil {
		return cloud.DriveFile{}, errors.New("请启用 115 网盘")
	}
	t, prior, err := repo.LTXFileSnapshot(ctx, taskID, candidateID)
	if err != nil {
		return cloud.DriveFile{}, errors.New("候选已失效，请重新选择")
	}
	return verifyLTXFile(ctx, drive, t, prior)
}

func verifyLTXFile(ctx context.Context, d ltxInspector, t models.CloudDownloadTask, prior cloud.DriveFile) (cloud.DriveFile, error) {
	var zero cloud.DriveFile
	if err := checkLTXTarget(ctx, d, t.Target); err != nil {
		return zero, err
	}
	if !prior.Valid() || prior.Account != t.Target.Account || prior.Account != t.CloudUserID || t.CloudParentID != t.Target.ID || t.CloudFileID == t.Target.ID || t.CloudFileID == "0" {
		return zero, errors.New("任务账号或结果目录已变化")
	}
	current, err := d.InspectItem(ctx, prior.Account, prior.ID)
	if err != nil || !current.Valid() || current.ID != prior.ID || current.Account != prior.Account || current.Parent != prior.Parent ||
		current.Pick != prior.Pick || current.Name != prior.Name || current.Size <= 0 || current.Size != prior.Size || prior.SHA != "" && !strings.EqualFold(current.SHA, prior.SHA) {
		return zero, errors.New("115 文件位置或内容发生变化，请重新扫描")
	}
	if current.Duration <= 0 {
		current.Duration = prior.Duration
	}
	seen := map[string]bool{"0": true, t.Target.ID: true, current.ID: true}
	// 实际单文件必须直接位于专用目录，嵌套文件的祖先必须恰为原任务根。
	for f := current; len(seen) <= 203; {
		if f.ID == t.CloudFileID && f.Parent == t.Target.ID {
			return current, nil
		}
		if seen[f.Parent] || !cloud.ValidFolderID(f.Parent) {
			break
		}
		seen[f.Parent] = true
		parent, e := d.InspectItem(ctx, current.Account, f.Parent)
		if e != nil || !parent.Folder || parent.ID != f.Parent || parent.Account != current.Account {
			break
		}
		f = parent
	}
	return zero, errors.New("文件已离开本次下载结果，不能关联")
}
