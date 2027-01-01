package cloud

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

var ltxSourceSuffix = regexp.MustCompile(`(?i)[ ._-]LTX(?:[ ._-](BD|[0-9]{2,3}FPS))?(?:[ ._-](VFI))?[ ._-]98T$`)

var ltxJAVersion = regexp.MustCompile(`(?i)【JA[0-9]+[.][0-9]+[.][0-9]+-LTX/D】`)

// MaskLTXVersion 只在识别时屏蔽完整的技术标记，避免其中的斜杠切断文件名。
// 保留分隔，防止标记两侧的番号被拼接。
func MaskLTXVersion(name string) string {
	if !strings.Contains(name, "/") {
		return name
	}
	return ltxJAVersion.ReplaceAllString(name, "【LTX】")
}

// SplitLTXFilename 识别完整的 JA 版本标记和末尾 LTX 来源标记，保留扩展名以检查分段。
// 第二个返回值用于区分版本。下载和发布仍使用原始文件名。
func SplitLTXFilename(name string) (string, string) {
	var version string
	if strings.Contains(name, "/") {
		version = strings.ToUpper(strings.Join(ltxJAVersion.FindAllString(name, -1), ""))
		name = MaskLTXVersion(name)
	}
	if !strings.Contains(name, "98") {
		return name, version
	}
	stem := name
	if videoName.MatchString(name) {
		stem = name[:strings.LastIndexByte(name, '.')]
	}
	m := ltxSourceSuffix.FindStringSubmatch(stem)
	if m == nil {
		return name, version
	}
	return strings.TrimSuffix(stem, m[0]) + name[len(stem):], version + strings.ToUpper(m[1]+m[2])
}

// PreviewToken 为扫描候选签发只读预览令牌，不能用于通用入库、换绑或回收。
func (d *Drive) PreviewToken(owner uuid.UUID, f DriveFile) string {
	if owner == uuid.Nil || !f.Valid() {
		return ""
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	for key, v := range d.files {
		if now.After(v.until) {
			delete(d.files, key)
		}
	}
	if len(d.files) >= 5000 {
		return ""
	}
	key := uuid.NewString()
	d.files[key] = selection{owner: owner, file: f, until: now.Add(30 * time.Minute), previewOnly: true}
	return key
}

// PreviewFile 同时接受网盘选择令牌和管理员专用预览令牌。
func (d *Drive) PreviewFile(owner uuid.UUID, key string) (DriveFile, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.files[key]
	return v.file, ok && v.owner == owner && !v.file.Other && time.Now().Before(v.until)
}

// InspectItem 从当前账号读取真实的文件或目录身份。文件的 cid 是父目录，目录的 pid 才是父目录。
func (d *Drive) InspectItem(ctx context.Context, account, id string) (DriveFile, error) {
	var f DriveFile
	if !digits.MatchString(account) || account == "0" || !digits.MatchString(id) || id == "0" {
		return f, errors.New("网盘对象或账号无效")
	}
	err := d.session(ctx, account, func(s *Session, _ string) error {
		expr := fmt.Sprintf(`(async()=>{
 const r=await fetch(%s,{credentials:'include',cache:'no-store',signal:AbortSignal.timeout(10000)})
 const j=await r.json(),v=j.data?.[0]
 if(!r.ok||![true,1,'1'].includes(j.state)||!Array.isArray(j.data)||j.data.length!==1||
   [v.fid,v.pid,v.cid].some(n=>typeof n==='number'&&!`+safeDriveInteger+`(n))||
   [v.hidden,v.is_hidden,v.is_private].some(n=>Number(n)===1))throw Error("item")
 return {id:String(v.fid||v.cid||''),parent:String((v.fid?v.cid:v.pid)??''),name:String(v.n||''),folder:!v.fid,
  size:Number(v.s)||0,duration:Math.floor(Number(v.play_long)||0),pick:String(v.pc||''),sha:String(v.sha||'')}
 })()`, jsString("https://webapi.115.com/files/get_info?file_id="+id))
		var attrs struct {
			ID, Parent, Name, Pick, SHA string
			Folder                      bool
			Size                        int64
			Duration                    int
		}
		if err := s.Evaluate(ctx, expr, &attrs); err != nil || attrs.ID != id || attrs.Name == "" || !digits.MatchString(attrs.Parent) || attrs.Parent == id {
			return errors.New("无法核实 115 文件或目录")
		}
		f = DriveFile{ID: id, Account: account, Parent: attrs.Parent, Name: attrs.Name, Folder: attrs.Folder, Pick: attrs.Pick, SHA: attrs.SHA, Size: attrs.Size, Duration: attrs.Duration, SeenAt: time.Now()}
		return nil
	})
	return f, err
}

// RemainingBytes 只提取字节数。未知、损坏或无法精确表示的数值均不得绕过空间保护。
func (d *Drive) RemainingBytes(ctx context.Context, account string) (int64, error) {
	var remain int64
	err := d.session(ctx, account, func(s *Session, _ string) error {
		const expr = `(async()=>{
 const r=await fetch("https://webapi.115.com/files/index_info",{credentials:'include',cache:'no-store',signal:AbortSignal.timeout(10000)})
 const j=await r.json(),n=j.data?.space_info?.all_remain?.size
 if(!r.ok||![true,1,'1'].includes(j.state)||typeof n==='number'&&!` + safeDriveInteger + `(n))throw Error("space")
 return {remain:String(n??'')}
 })()`
		var attrs struct{ Remain string }
		if err := s.Evaluate(ctx, expr, &attrs); err != nil {
			return errors.New("无法读取 115 剩余空间")
		}
		n, err := strconv.ParseInt(attrs.Remain, 10, 64)
		if err != nil || n < 0 {
			return errors.New("无法核实 115 剩余空间")
		}
		remain = n
		return nil
	})
	return remain, err
}
