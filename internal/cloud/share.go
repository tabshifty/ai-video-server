package cloud

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// Share 仅在处理请求时持有分享凭据，不写入客户端响应和任务记录。
type Share struct{ code, password string }

var sharePath = regexp.MustCompile(`^/s/([a-zA-Z0-9]{5,64})/?$`)
var sharePin = regexp.MustCompile(`^[a-zA-Z0-9]{4}$`)

// ParseShare 仅提取标识和提取码，后续请求始终使用固定的 115 域名。
func ParseShare(raw, password string) (Share, error) {
	invalid := errors.New("请输入有效的 115 分享链接和四位提取码")
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Host != "115cdn.com" && u.Host != "115.com" && u.Host != "115.cn") {
		return Share{}, invalid
	}
	m := sharePath.FindStringSubmatch(u.Path)
	pin := u.Query().Get("password")
	password = strings.TrimSpace(password)
	if password == "" {
		password = pin
	}
	if len(m) != 2 || !sharePin.MatchString(password) || pin != "" && pin != password {
		return Share{}, invalid
	}
	return Share{m[1], password}, nil
}

// ShareEntry 是转存前的候选，客户端不能指定网盘文件身份。
type ShareEntry struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Folder bool   `json:"folder"`
	Size   int64  `json:"size"`
	SHA    string `json:"-"`
}

func (s Share) values() url.Values {
	return url.Values{"share_code": {s.code}, "receive_code": {s.password}}
}

// ItemKey 只用于判定本批次是否已提交过同一分享条目，不保留分享凭据。
func (s Share) ItemKey(id string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(s.code+"/"+id)))
}

// ShareItems 只读浏览指定分享中的一页，排除精度丢失的编号。
func (d *Drive) ShareItems(ctx context.Context, account string, link Share, dir string, page int) ([]ShareEntry, int, error) {
	if !digits.MatchString(account) || account == "0" || link.code == "" || !digits.MatchString(dir) || page < 1 || page > 100000 {
		return nil, 0, errors.New("请核对分享和目标账号")
	}
	q := link.values()
	q.Set("cid", dir)
	q.Set("offset", strconv.Itoa((page-1)*50))
	q.Set("limit", "50")
	var result struct {
		Total int
		Items []struct {
			ID, Name, SHA string
			Folder        bool
			Size          int64
		}
	}
	err := d.session(ctx, account, func(s *Session, _ string) error {
		expr := fmt.Sprintf(`(async()=>{
 const r=await fetch(%s,{credentials:"include",cache:"no-store",redirect:"error",signal:AbortSignal.timeout(12000)})
 const j=await r.json(),a=j.data?.list
 if(!r.ok||![true,1,"1"].includes(j.state)||!Array.isArray(a))throw Error("share")
 if(a.some(f=>typeof (f.fid||f.cid)==="number"&&!`+safeDriveInteger+`(f.fid||f.cid)))throw Error("id")
 return {total:Number(j.data.count),items:a.map(f=>({id:String(f.fid||f.cid||''),name:String(f.n||''),size:Number(f.s)||0,folder:!f.fid,sha:String(f.sha||'')}))}
 })()`, jsString("https://webapi.115.com/share/snap?"+q.Encode()))
		if err := s.Evaluate(ctx, expr, &result); err != nil {
			return errors.New("读取分享失败，请核对提取码、有效期和访问权限")
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	if result.Total < 0 || len(result.Items) != min(50, max(0, result.Total-(page-1)*50)) {
		return nil, 0, errors.New("分享清单不完整，请重新读取")
	}
	items := make([]ShareEntry, 0, len(result.Items))
	for _, f := range result.Items {
		if !digits.MatchString(f.ID) || f.ID == "0" || f.Name == "" || f.Size < 0 {
			return nil, 0, errors.New("分享文件标识不完整")
		}
		items = append(items, ShareEntry{ID: f.ID, Name: f.Name, Folder: f.Folder, Size: f.Size, SHA: f.SHA})
	}
	return items, result.Total, nil
}

func (e ShareEntry) matches(f DriveFile) bool {
	if e.Folder != f.Folder || e.Name != f.Name {
		return false
	}
	return e.Folder || e.Size == f.Size && len(e.SHA) == 40 && strings.EqualFold(e.SHA, f.SHA)
}

// CheckTransfer 仅核对本次专用目录的内容，不扫描保存目录中的其他文件。
func (d *Drive) CheckTransfer(ctx context.Context, account, dest string, e ShareEntry) (DriveFile, error) {
	if !digits.MatchString(account) || !digits.MatchString(dest) || dest == "0" {
		return DriveFile{}, errors.New("无效的转存目录")
	}
	p, err := d.BrowseAccount(ctx, uuid.Nil, dest, "", 1, account, true)
	if err != nil {
		return DriveFile{}, err
	}
	return uniqueShareResult(p, account, dest, e)
}

func uniqueShareResult(p Page, account, dest string, e ShareEntry) (DriveFile, error) {
	if p.Total != 1 || len(p.Items) != 1 || !e.matches(p.Items[0]) ||
		p.Items[0].Account != account || p.Items[0].ID == dest || p.Items[0].ID == "0" ||
		!p.Items[0].Folder && (p.Items[0].Parent != dest || !p.Items[0].Valid()) {
		return DriveFile{}, errors.New("尚未确认唯一转存结果，请核对目录，勿重复提交")
	}
	return p.Items[0], nil
}

// shareFingerprint 用相对路径、大小和内容摘要核对视频集合。目录和文件编号在转存后会改变。
func shareFingerprint(root ShareEntry, read func(string, int) ([]ShareEntry, int, error)) (string, error) {
	type folder struct{ id, path string }
	var dirs []folder
	var videos []string
	seen := map[string]bool{"0": true}
	add := func(path string, entry ShareEntry) error {
		if seen[entry.ID] || !digits.MatchString(entry.ID) || entry.Name == "" || strings.ContainsAny(entry.Name, "/\x00") {
			return errors.New("分享目录已变化，请重新核对")
		}
		seen[entry.ID] = true
		path += entry.Name
		if entry.Folder {
			dirs = append(dirs, folder{entry.ID, path + "/"})
		} else if videoName.MatchString(entry.Name) {
			if len(entry.SHA) != 40 || entry.Size <= 0 {
				return errors.New("无法核验视频指纹，请手动转存后从网盘补选")
			}
			videos = append(videos, fmt.Sprintf("%q:%d:%s", path, entry.Size, strings.ToLower(entry.SHA)))
		}
		return nil
	}
	if err := add("", root); err != nil {
		return "", err
	}
	pages := 0
	for i := 0; i < len(dirs); i++ {
		total := -1
		for page := 1; ; page++ {
			pages++
			if pages > 200 {
				return "", errors.New("分享超过 200 页，请拆分目录转存")
			}
			items, count, err := read(dirs[i].id, page)
			if err != nil {
				return "", err
			}
			if count < 0 || total != -1 && total != count {
				return "", errors.New("分享目录已变化，请重新核对")
			}
			total = count
			for _, item := range items {
				if err := add(dirs[i].path, item); err != nil {
					return "", err
				}
			}
			if page*50 >= total {
				break
			}
		}
	}
	if len(videos) == 0 {
		return "", errors.New("所选分享没有可识别的视频")
	}
	sort.Strings(videos)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(videos, "\n")))), nil
}

// ShareFingerprint 提交前核对分享中的视频，只保留清单摘要。
func (d *Drive) ShareFingerprint(ctx context.Context, account string, link Share, entry ShareEntry) (string, error) {
	return shareFingerprint(entry, func(dir string, page int) ([]ShareEntry, int, error) {
		return d.ShareItems(ctx, account, link, dir, page)
	})
}

// VerifyTransfer 只读本人网盘的独立转存目录，结果尚未到齐时不交给配集。
func (d *Drive) VerifyTransfer(ctx context.Context, account, dest string, entry ShareEntry, expected string) (DriveFile, error) {
	actual, err := d.CheckTransfer(ctx, account, dest, entry)
	if err != nil {
		return DriveFile{}, err
	}
	asEntry := func(f DriveFile) ShareEntry {
		return ShareEntry{ID: f.ID, Name: f.Name, Size: f.Size, SHA: f.SHA, Folder: f.Folder}
	}
	got, err := shareFingerprint(asEntry(actual), func(dir string, page int) ([]ShareEntry, int, error) {
		result, err := d.BrowseAccount(ctx, uuid.Nil, dir, "", page, account, false)
		if err != nil {
			return nil, 0, err
		}
		items := make([]ShareEntry, 0, len(result.Items))
		for _, file := range result.Items {
			items = append(items, asEntry(file))
		}
		return items, result.Total, nil
	})
	if err != nil {
		return DriveFile{}, err
	}
	if got != expected {
		return DriveFile{}, errors.New("视频数量或内容尚未核对一致，请稍后重试")
	}
	return actual, nil
}

// ReceiveShare 向新建的独立空目录提交一次转存，写入超时只能重新核对。
func (d *Drive) ReceiveShare(ctx context.Context, account, dest string, link Share, e ShareEntry) error {
	if !digits.MatchString(account) || account == "0" || !digits.MatchString(dest) || dest == "0" || link.code == "" || !digits.MatchString(e.ID) || e.ID == "0" || e.Name == "" || !e.Folder && !videoName.MatchString(e.Name) {
		return errors.New("请先选择分享中的文件或目录")
	}
	before, err := d.BrowseAccount(ctx, uuid.Nil, dest, "", 1, account, true)
	if err != nil {
		return err
	}
	if before.Total != 0 || len(before.Items) != 0 {
		return errors.New("该目录已含文件，请核对转存结果")
	}
	return d.session(ctx, account, func(s *Session, _ string) error {
		form := link.values()
		form.Set("file_id", e.ID)
		form.Set("cid", dest)
		expr := fmt.Sprintf(`(async()=>{
 const r=await fetch("https://webapi.115.com/share/receive",{method:"POST",body:new URLSearchParams(%s),credentials:"include",redirect:"error",signal:AbortSignal.timeout(18000)})
 const j=await r.json()
 return {ok:r.ok&&[true,1,"1"].includes(j.state),code:Number(j.errno)||0}
 })()`, jsString(form.Encode()))
		var result struct {
			OK   bool
			Code int
		}
		if err := s.Evaluate(ctx, expr, &result); err != nil {
			return errors.New("转存结果未知，请核对目标目录，勿重复提交")
		}
		if !result.OK {
			return fmt.Errorf("115 未确认转存（%d），请检查分享状态和网盘空间", result.Code)
		}
		return nil
	})
}
