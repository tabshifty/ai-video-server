package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type DriveFile struct {
	ID                 string    `json:"id"`
	Name               string    `json:"name"`
	Other              bool      `json:"other,omitempty"`
	Folder             bool      `json:"folder"`
	Size               int64     `json:"size"`
	Duration           int       `json:"duration"`
	Token              string    `json:"token,omitempty"`
	Parent             string    `json:"-"`
	SeenAt             time.Time `json:"-"`
	Account, Pick, SHA string    `json:"-"`
}
type Page struct {
	Account string      `json:"account,omitempty"`
	Items   []DriveFile `json:"items"`
	Total   int         `json:"total"`
}
type selection struct {
	file        DriveFile
	owner       uuid.UUID
	until       time.Time
	previewOnly bool
}
type Drive struct {
	client        *Client
	original      originalCache
	slots         chan struct{}
	playbackSlots chan struct{}
	mu            sync.Mutex
	files         map[string]selection
	playlists     map[string]*Playlist
}

func NewDrive(c *Client) *Drive {
	return &Drive{client: c, slots: make(chan struct{}, 4), playbackSlots: make(chan struct{}, 4), files: map[string]selection{}, playlists: map[string]*Playlist{}}
}

// 部分 115 网页会替换全局 Number，不能依赖页面提供的 isSafeInteger。
const safeDriveInteger = `(v => typeof v === "number" && v >= 0 && v <= 9007199254740991 && Math.floor(v) === v)`

var digits = regexp.MustCompile("^[0-9]{1,24}$")
var videoName = regexp.MustCompile("(?i)[.](mp4|mkv|m4v|avi|mov|ts|webm|wmv|flv|mpg|mpeg|m2ts|rmvb)$")

func (f DriveFile) regular() bool {
	return !f.Folder && digits.MatchString(f.ID) && f.ID != "0" && f.Account != "" && f.Pick != "" && strings.TrimSpace(f.Name) != ""
}

func (f DriveFile) VideoName() bool {
	return videoName.MatchString(f.Name)
}

func (f DriveFile) Valid() bool {
	return f.regular() && f.VideoName()
}

// Recyclable 只接受浏览时记录了真实父目录的单文件，不用搜索目录推断父目录。
func (f DriveFile) Recyclable() bool {
	return f.regular() && digits.MatchString(f.Parent) && f.Parent != f.ID
}

func (d *Drive) session(ctx context.Context, account string, run func(*Session, string) error) error {
	slots := d.slots
	if playing(ctx) && d.playbackSlots != nil {
		slots = d.playbackSlots
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	s, state, err := d.client.EnsureSession(ctx)
	if err != nil {
		if ctx.Value(skipPlaylistKey{}) != nil {
			// 会话检查超时或浏览器断连不能据此判定掉线。探针本身被拒绝仍保留账号保护。
			if code := HTTPStatus(err); code == 401 || code == 403 {
				return errors.Join(errDriveLogin, err)
			}
			return err
		}
		if RiskStop(err) {
			return err
		}
		return errDriveLogin
	}
	defer s.Close()
	if state.UserID == "" || account != "" && account != state.UserID {
		return errDriveAccount
	}
	return run(s, state.UserID)
}

func (d *Drive) Browse(ctx context.Context, owner uuid.UUID, dir, query string, page int) (Page, error) {
	return d.browse(ctx, owner, dir, query, page, false, "", false)
}

// BrowseAccount 限定磁力链结果目录与任务完成时使用同一账号。
func (d *Drive) BrowseAccount(ctx context.Context, owner uuid.UUID, dir, query string, page int, account string, includeOthers bool) (Page, error) {
	return d.browse(ctx, owner, dir, query, page, false, account, includeOthers)
}

func (d *Drive) Folders(ctx context.Context, dir, account string, page int) (Page, error) {
	return d.browse(ctx, uuid.Nil, dir, "", page, true, account, false)
}

func (d *Drive) browse(ctx context.Context, owner uuid.UUID, dir, query string, page int, folders bool, expectedAccount string, includeOthers bool) (Page, error) {
	seenAt := time.Now()
	var out Page
	if !digits.MatchString(dir) || page < 1 || page > 100000 || len(query) > 500 {
		return out, errors.New("目录或搜索参数无效")
	}
	params := url.Values{"cid": {dir}, "aid": {"1"}, "offset": {strconv.Itoa((page - 1) * 50)}, "limit": {"50"}, "format": {"json"}}
	path := "https://webapi.115.com/files"
	if query != "" {
		path += "/search"
		params.Del("aid")
		params.Set("search_value", query)
		if !includeOthers {
			params.Set("type", "4")
		}
	} else {
		params.Set("show_dir", "1")
		params.Set("cur", "1")
	}
	if folders {
		params.Set("nf", "1")
	}
	err := d.session(ctx, expectedAccount, func(s *Session, account string) error {
		if folders {
			out.Account = account
		}
		var result struct {
			Total int
			Items []struct {
				ID, Name, Pick, SHA, Parent string
				Folder                      bool
				Size                        json.Number
				Duration                    json.Number
			}
		}
		scanning := owner == uuid.Nil && !folders
		expr := fmt.Sprintf(`(async()=>{
 const r=await fetch(%s,{credentials:'include',cache:'no-store',signal:AbortSignal.timeout(12000)})
 const j=await r.json()
 if(!r.ok||![true,1,'1'].includes(j.state)||!Array.isArray(j.data))throw Error("list")
 if(j.data.some(f=>[f.fid,f.cid].some(id=>typeof id==='number'&&!`+safeDriveInteger+`(id))))throw Error("unsafe id")
 if(%t){
   const count=Number(j.count), offset=%d
   if(!j.path?.length||!`+safeDriveInteger+`(count)||count<offset||j.data.length!==Math.min(50,count-offset))throw Error("incomplete")
 }
 if(%t && j.path?.length && String(j.path.at(-1).cid)!==%s)throw Error("directory")
 return {total:Number(j.count)||j.data.length,items:j.data.map(f=>({
 id:String(f.fid||f.cid||''),parent:String(f.cid??''),folder:!f.fid,name:String(f.n||''),pick:String(f.pc||''),sha:String(f.sha||''),size:Number(f.s)||0,duration:Math.floor(Number(f.play_long)||0)}))}
 })()`, jsString(path+"?"+params.Encode()), scanning, (page-1)*50, scanning || folders || expectedAccount != "" && query == "", jsString(dir))
		if evalErr := s.Evaluate(ctx, expr, &result); evalErr != nil {
			return errors.New("读取网盘失败，请检查登录或稍后再试")
		}
		out.Total = result.Total
		out.Items = []DriveFile{}
		d.mu.Lock()
		defer d.mu.Unlock()
		now := time.Now()
		for k, v := range d.files {
			if now.After(v.until) {
				delete(d.files, k)
			}
		}
		for _, row := range result.Items {
			size, _ := row.Size.Int64()
			duration, _ := row.Duration.Int64()
			f := DriveFile{Account: account, Parent: row.Parent, SeenAt: seenAt, ID: row.ID, Name: row.Name, Size: size, Duration: int(duration), Folder: row.Folder, Pick: row.Pick, SHA: row.SHA}
			if scanning && (!digits.MatchString(f.ID) || f.Name == "" || !f.Folder && f.VideoName() && !f.Valid()) {
				return errors.New("115 目录数据不完整")
			}
			if !digits.MatchString(f.ID) {
				continue
			}
			if !f.Folder {
				f.Other = !f.Valid()
				if folders || !f.regular() || (f.Other && !includeOthers) {
					continue
				}
				if f.Parent == "" && query == "" && !scanning {
					f.Parent = dir
				}
				if scanning {
					// 后台目录扫描不占用管理员的短期选择令牌。
					if f.Parent != dir {
						return errors.New("115 返回的文件不属于目标目录")
					}
					out.Items = append(out.Items, f)
					continue
				}
				if len(d.files) >= 5000 {
					for k := range d.files {
						delete(d.files, k)
						break
					}
				}
				f.Token = uuid.NewString()
				d.files[f.Token] = selection{file: f, owner: owner, until: now.Add(30 * time.Minute)}
			}
			out.Items = append(out.Items, f)
		}
		return nil
	})
	return out, err
}

func (d *Drive) Selected(owner uuid.UUID, key string) (DriveFile, bool) {
	f, ok := d.selection(owner, key)
	return f, ok && !f.Other
}

// RecycleSelection 可以选择附件，播放、入库和补绑仍然只接受视频。
func (d *Drive) RecycleSelection(owner uuid.UUID, key string) (DriveFile, bool) {
	f, ok := d.selection(owner, key)
	return f, ok && f.Recyclable()
}

func (d *Drive) selection(owner uuid.UUID, key string) (DriveFile, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.files[key]
	return v.file, ok && !v.previewOnly && owner == v.owner && time.Now().Before(v.until)
}

type Playlist struct {
	quality      string
	qualityLabel string
	Text         string
	Parts        []string
	expires      time.Time
}

var errMedia = errors.New("115 视频暂不可播放，请确认已转码且账号可用")

func mediaURL(base, line string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", errMedia
	}
	v, err := u.Parse(strings.TrimSpace(line))
	if err != nil || v.Scheme != "https" || v.User != nil || v.Port() != "" {
		return "", errMedia
	}
	h := strings.ToLower(v.Hostname())
	for _, root := range []string{"115.com", "115cdn.net", "115cdn.com"} {
		if h == root || strings.HasSuffix(h, "."+root) {
			return v.String(), nil
		}
	}
	return "", errMedia
}

func parseMedia(base, text string) (*Playlist, error) {
	p := &Playlist{expires: time.Now().Add(4 * time.Minute)}
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if strings.TrimSpace(lines[0]) != "#EXTM3U" {
		return nil, mediaFailure("播放清单格式无效")
	}
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			// 首期仅接收独立 MPEG-TS 分片。拒绝嵌套清单、密钥及其他带资源的标签。
			if strings.Contains(strings.ToUpper(line), "URI") || strings.Contains(line, "://") || strings.HasPrefix(line, "#EXT-X-STREAM-INF") || strings.HasPrefix(line, "#EXT-X-BYTERANGE") {
				return nil, mediaFailure("播放清单含不支持的资源标签")
			}
			continue
		}
		u, err := mediaURL(base, line)
		if err != nil {
			return nil, err
		}
		lines[i] = strconv.Itoa(len(p.Parts)) + ".ts"
		p.Parts = append(p.Parts, u)
	}
	if len(p.Parts) == 0 {
		return nil, mediaFailure("播放清单缺少分片")
	}
	p.Text = strings.Join(lines, "\n") + "\n"
	return p, nil
}

const (
	maxSegmentBytes  = 32 << 20 // 经 Base64 编码后仍在浏览器连接的 64 MiB 消息限制内。
	maxPlaylistBytes = 2 << 20
)

func mediaExpression(raw string, limit int, episodePlaylist bool) string {
	// 已确认超限后不再等待响应体，取消传输失败也不应掩盖超限而触发重新取片。
	return fmt.Sprintf(`(async()=>{
 let r
 try{r=await fetch(%s,{credentials:'include',cache:'no-store',redirect:'error',signal:AbortSignal.timeout(18000)})}
 catch(e){if(e.name==='TimeoutError')return {timeout:true};throw e}
 if(%t && (r.status===401||r.status===403||r.status>=500) && r.body){
   const reader=r.body.getReader()
   try{
     const chunks=[];let n=0
     while(n<8192){const {done,value}=await reader.read();if(done)break
       const part=value.subarray(0,8192-n);chunks.push(String.fromCharCode(...part));n+=part.length}
     return {status:r.status,data:btoa(chunks.join(''))}
   }catch{return {status:r.status}}finally{reader.cancel().catch(()=>{})}
 }
 if(!r.ok||!r.body)return {status:r.status}
 const limit=%d, reader=r.body.getReader(),chunks=[]
 const stop=result=>{reader.cancel().catch(()=>{});return result}
 const size=+(r.headers.get('content-length')||0), encoding=r.headers.get('content-encoding')
 if(size>limit&&`+safeDriveInteger+`(size)&&(!encoding||encoding.toLowerCase()==='identity'))return stop({oversize:size})
 let n=0
 for(;;){const {done,value}=await reader.read();if(done)break
 n+=value.length;if(n>limit)return stop({oversize:n,atLeast:true})
 for(let i=0;i<value.length;i+=16384)chunks.push(String.fromCharCode(...value.subarray(i,i+16384)))}
 return {data:btoa(chunks.join(''))}
 })()`, jsString(raw), episodePlaylist, limit)
}

func fetchMedia(ctx context.Context, s *Session, raw string, part bool) ([]byte, error) {
	if _, err := mediaURL(raw, raw); err != nil {
		return nil, err
	}
	limit := maxPlaylistBytes
	if part {
		limit = maxSegmentBytes
	}
	var r struct {
		Data     []byte
		Status   int
		Timeout  bool
		Oversize int64
		AtLeast  bool
	}
	episodePlaylist := !part && ctx.Value(skipPlaylistKey{}) != nil
	if err := s.evaluate(ctx, mediaExpression(raw, limit, episodePlaylist), &r, episodePlaylist); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if episodePlaylist && RiskStop(err) {
			return nil, err
		}
		return nil, mediaFailure("浏览器请求媒体失败或超时")
	}
	if r.Timeout {
		return nil, context.DeadlineExceeded
	}
	if episodePlaylist && skipResourceStatus(r.Status) {
		return nil, skipResourceFailure(r.Status, r.Data)
	}
	if r.Status != 0 {
		return nil, mediaStatus(r.Status)
	}
	if len(r.Data) > limit {
		r.Oversize = int64(len(r.Data))
	}
	if r.Oversize > int64(limit) {
		if !part {
			return nil, mediaFailure("上游清单响应过大")
		}
		prefix := ""
		if r.AtLeast {
			prefix = "至少 "
		}
		return nil, &playbackFailure{fmt.Sprintf("上游分片过大，%s%d 字节，上限 %d MiB", prefix, r.Oversize, limit>>20), ErrSegmentTooLarge}
	}
	if len(r.Data) == 0 {
		return nil, mediaFailure("上游媒体响应为空")
	}
	if !part && !strings.HasPrefix(strings.TrimSpace(string(r.Data)), "#EXTM3U") && skipResponseError(r.Data) != nil {
		return nil, errSkipWarning
	}
	return r.Data, nil
}

// Read 使用服务端持有的文件身份和分片序号。每次取片前校验账号，失效只重取一次。
func (d *Drive) Read(ctx context.Context, f DriveFile, index int) (*Playlist, []byte, error) {
	return d.read(context.WithValue(ctx, localCopyKey{}, true), f, index, false, "", "")
}

// ReadPlayback 在取片并发限制内按需修正音频。转本地仍使用原始输入。
func (d *Drive) ReadPlayback(ctx context.Context, f DriveFile, index int, quality string) (*Playlist, []byte, error) {
	return d.ReadPlaybackTrack(ctx, f, index, quality, "")
}

func (d *Drive) ReadPlaybackTrack(ctx context.Context, f DriveFile, index int, quality, track string) (*Playlist, []byte, error) {
	if !validPlaybackStream(quality, track) {
		return nil, nil, errMedia
	}
	// 管理端预览与播放器都从此处取片，不能依赖各入口自行标记。
	if !playing(ctx) {
		ctx = d.Playback(ctx)
	}
	p, data, err := d.read(ctx, f, index, true, quality, track)
	if err != nil && index >= 0 {
		err = segmentFailure(err, index, quality, track, p)
	}
	return p, data, err
}

func (d *Drive) read(ctx context.Context, f DriveFile, index int, playback bool, quality, track string) (*Playlist, []byte, error) {
	if !f.Valid() || index < -1 {
		return nil, nil, errMedia
	}
	key := driveKey(f) + ":local"
	if playback {
		key = driveKey(f) + ":play:" + quality + ":" + track
	}
	var p *Playlist
	var data []byte
	err := d.session(ctx, f.Account, func(s *Session, _ string) error {
		d.mu.Lock()
		p = d.playlists[key]
		d.mu.Unlock()
		for attempt := 0; attempt < 2; attempt++ {
			if p == nil || time.Now().After(p.expires) || attempt > 0 {
				next, err := loadPlaylist(ctx, s, f, quality, track, playback)
				if err != nil {
					return err
				}
				if p != nil && index >= 0 && next.Text != p.Text {
					return mediaFailure("重取后播放清单已变化")
				}
				p = next
				d.mu.Lock()
				for k, v := range d.playlists {
					if time.Now().After(v.expires) {
						delete(d.playlists, k)
					}
				}
				if len(d.playlists) >= 32 {
					for k := range d.playlists {
						delete(d.playlists, k)
						break
					}
				}
				d.playlists[key] = p
				if playback && quality == "" && p.quality != "" {
					d.playlists[driveKey(f)+":play:"+p.quality+":"] = p
				}
				d.mu.Unlock()
			}
			if index == -1 {
				return nil
			}
			if index >= len(p.Parts) {
				return mediaFailure("分片序号超出清单范围")
			}
			var err error
			data, err = fetchMedia(ctx, s, p.Parts[index], true)
			if err == nil && len(data) >= 188 && data[0] == 0x47 {
				if playback {
					data = correctAudioClock(ctx, data)
				}
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if !playback && d.Guard() != nil {
				if err != nil {
					return err
				}
				return errMedia
			}
			if err != nil && (attempt == 1 || errors.Is(err, ErrSegmentTooLarge) || (!playback && RiskStop(err))) {
				return err
			}
		}
		return mediaFailure(fmt.Sprintf("分片内容不是有效的 MPEG-TS，%d 字节", len(data)))
	})
	return p, data, err
}

// Check 核对账号及文件身份。尚未转码的视频也允许先建立记录。
func (d *Drive) Check(ctx context.Context, f DriveFile) error {
	return d.InspectVideo(ctx, &f)
}

// InspectVideo 补齐单文件任务缺少的内容标识，供批量入库判重。
func (d *Drive) InspectVideo(ctx context.Context, f *DriveFile) error {
	return d.session(ctx, f.Account, func(s *Session, _ string) error { return s.CheckDriveFile(ctx, f) })
}

// CheckDriveFile 在已核对账号的会话里复核文件，供播放、回收和本地下载共用。
func (s *Session) CheckDriveFile(ctx context.Context, f *DriveFile) error {
	var attrs struct {
		OK                    bool
		ID, Pick, SHA, Parent string
		Hidden                bool
	}
	expr := fmt.Sprintf(`(async()=>{
 const r=await fetch(%s,{credentials:'include',cache:'no-store',signal:AbortSignal.timeout(8000)})
 const j=await r.json(), v=j.data||j
 return {ok:r.ok&&[1,'1',true].includes(j.state),id:String(v.file_id||v.fid||''),parent:((id)=>typeof id==='number'&&!`+safeDriveInteger+`(id)?'':String(id))(v.parent_id??v.pid??v.cid??""),pick:String(v.pick_code||v.pc||''),sha:String(v.sha1||v.sha||''),hidden:[v.hidden,v.is_hidden,v.is_private].some(n=>Number(n)===1)}
 })()`, jsString("https://webapi.115.com/category/get?aid=1&cid="+url.QueryEscape(f.ID)))
	err := s.Evaluate(ctx, expr, &attrs)
	if err != nil || !attrs.OK || attrs.Hidden || attrs.ID == "" && attrs.Pick == "" || attrs.ID != "" && attrs.ID != f.ID || attrs.Pick != "" && attrs.Pick != f.Pick {
		return errors.New("115 文件校验失败，请重新选取或检查登录状态")
	}
	if f.Parent == "" && digits.MatchString(attrs.Parent) && attrs.Parent != f.ID {
		f.Parent = attrs.Parent
	}
	return f.verifySHA(attrs.SHA)
}

func (f *DriveFile) verifySHA(latest string) error {
	if len(latest) != 40 {
		return nil
	}
	if len(f.SHA) == 40 && !strings.EqualFold(f.SHA, latest) {
		return errors.New("115 文件内容已变化，请重新选择并核对")
	}
	f.SHA = latest
	return nil
}

// Recycle 在同一登录会话内复核文件身份，再移入 115 回收站。空结果表示未发出删除请求。
func (d *Drive) Recycle(ctx context.Context, f DriveFile) (*DeleteFileResult, error) {
	var result *DeleteFileResult
	if !f.Recyclable() {
		return result, errors.New("无法确认文件或父目录")
	}
	err := d.session(ctx, f.Account, func(s *Session, _ string) error {
		if err := s.CheckDriveFile(ctx, &f); err != nil {
			return err
		}
		res, err := DeleteFile(ctx, s, f.Parent, f.ID)
		result = &res
		return err
	})
	return result, err
}

func ValidFolderID(id string) bool { return digits.MatchString(id) }

func (d *Drive) CreateFolder(ctx context.Context, account, parent, name string) (DriveFile, error) {
	name = strings.TrimSpace(name)
	var folder DriveFile
	if !digits.MatchString(account) || account == "0" || !digits.MatchString(parent) || name == "" || name == "." || name == ".." || len([]rune(name)) > 255 || strings.ContainsAny(name, `\/:*?"<>|`) || strings.ContainsAny(name, "\x00\n\r\t") {
		return folder, errors.New("请检查目录和文件夹名称，名称最多 255 字且不能包含特殊字符")
	}
	err := d.session(ctx, account, func(s *Session, _ string) error {
		body := url.Values{"pid": {parent}, "cname": {name}}.Encode()
		expr := fmt.Sprintf(`(async()=>{
 const r=await fetch("https://webapi.115.com/files/add",{method:"POST",credentials:"include",signal:AbortSignal.timeout(12000),body:new URLSearchParams(%s)})
 const j=await r.json()
 if(!r.ok||![true,1,'1'].includes(j.state)||typeof j.cid==='number'&&!`+safeDriveInteger+`(j.cid))throw Error("create")
 return {id:String(j.cid||''),name:String(j.cname||%s),folder:true}
 })()`, jsString(body), jsString(name))
		if err := s.Evaluate(ctx, expr, &folder); err != nil || !digits.MatchString(folder.ID) || folder.ID == "0" {
			return errors.New("未能确认新建结果，请刷新目录检查是否已存在同名文件夹")
		}
		return nil
	})
	return folder, err
}
