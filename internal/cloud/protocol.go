package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrAmbiguousTask means more than one 115 task matched the same info hash.
var ErrAmbiguousTask = errors.New("cloud: multiple 115 tasks match info hash")

// ErrCodeTaskExists is 115's "task already exists" response. It is a success
// for our purposes: the same link is already queued or finished.
const ErrCodeTaskExists = 10008

// PanPageURL is the page that carries the native bridge and USER_ID.
const PanPageURL = "https://115.com/?cid=0&offset=0&mode=wangpan"

// State is the observable browser session state.
type State struct {
	Up           bool
	LoggedIn     bool
	UserID       string
	PageURL      string
	Quota        *Quota
	SessionError string
}

// Quota is the cloud-download monthly quota when 115 reports it.
type Quota struct {
	Total   int64 `json:"total"`
	Used    int64 `json:"used"`
	Surplus int64 `json:"surplus"`
	// Known reports that 115 returned at least one quota field.
	Known bool `json:"known"`
	// SurplusKnown distinguishes a real zero surplus from a missing field;
	// only a known exhausted quota may block submission.
	SurplusKnown bool `json:"surplus_known"`
}

// Task is one cloud-download task as reported by 115.
type Task struct {
	InfoHash   string  `json:"info_hash"`
	Name       string  `json:"name"`
	Size       int64   `json:"size"`
	Status     string  `json:"status"`
	StatusText string  `json:"status_text"`
	Percent    float64 `json:"percent"`
	PickCode   string  `json:"pick_code"`
	FileID     string  `json:"file_id"`
	// DeleteFileID is the actual cloud file, while FileID can be the parent
	// cloud-download directory. WPPathID is that parent directory.
	DeleteFileID string `json:"delete_file_id"`
	WPPathID     string `json:"wp_path_id"`
	FileCategory int    `json:"file_category"`
	AddTime      int64  `json:"add_time"`
}

// Finished reports whether 115 says the task completed.
func (t Task) Finished() bool {
	return t.Status == "finished" || t.Percent >= 100
}

// SubmitResult is the add_task_urls response.
type SubmitResult struct {
	State    bool   `json:"state"`
	ErrCode  int    `json:"errcode"`
	ErrorMsg string `json:"error_msg"`
}

// LoginState is the server-side session verdict. It deliberately ignores page
// globals: after a scanned QR login 115 keeps the landing page with an
// "进入网盘" button, where USER_ID and the native bridge are not defined yet.
type LoginState string

const (
	// LoginStateLoggedIn means the cookie session is valid.
	LoginStateLoggedIn LoginState = "logged_in"
	// LoginStateLoggedOut means 115 explicitly asked for a login.
	LoginStateLoggedOut LoginState = "logged_out"
	// LoginStateUnknown means the check could not decide either way.
	LoginStateUnknown LoginState = "unknown"
)

// LoginCheck is the cookie-session verdict plus the landing-page hint.
type LoginCheck struct {
	State LoginState
	// EnterPan reports that the page itself shows the post-scan "进入网盘"
	// affordance. Only that page is auto-navigated; a home page the admin is
	// browsing must stay where it is.
	EnterPan bool
}

const loginCheckExpression = `(async () => {
	try {
		const r = await fetch('https://my.115.com/?ct=ajax&ac=nav', {
			credentials: 'include', cache: 'no-store', signal: AbortSignal.timeout(5000)
		});
		if (!r.ok) return { state: 'unknown', error: '会话验证服务返回 HTTP ' + r.status, enter_pan: false };
		const j = await r.json();
		const text = (document.body && document.body.innerText) || '';
		const enterPan = /进入网盘|进入云盘|登录成功/.test(text);
		if (j.state === true || j.state === 1 || j.state === '1') return { state: 'logged_in', enter_pan: enterPan };
		const message = String(j.error || j.message || '');
		if (/登录|login/i.test(message)) return { state: 'logged_out', enter_pan: false };
		return { state: 'unknown', error: message, enter_pan: false };
	} catch (e) {
		return { state: 'unknown', error: String((e && e.name) || e), enter_pan: false };
	}
})()`

// CheckLogin checks the cookie session without requiring page globals. It is
// what lets the client notice a completed scan on the 115 landing page and
// whether that page is waiting for the "进入网盘" click.
func CheckLogin(ctx context.Context, s *Session) (LoginCheck, error) {
	var raw struct {
		State    string `json:"state"`
		EnterPan bool   `json:"enter_pan"`
		Error    string `json:"error"`
	}
	if err := s.Evaluate(ctx, loginCheckExpression, &raw); err != nil {
		return LoginCheck{State: LoginStateUnknown}, err
	}
	check := LoginCheck{State: LoginState(raw.State), EnterPan: raw.EnterPan}
	switch check.State {
	case LoginStateLoggedIn, LoginStateLoggedOut:
		return check, nil
	}
	check.State = LoginStateUnknown
	if raw.Error != "" {
		return check, errors.New(raw.Error)
	}
	return check, nil
}

// USER_ID survives session expiry in an already-open page. Verify the cookie
// with a read-only authenticated endpoint rather than trusting that variable.
const sessionProbeExpression = `(async () => {
	const page = {
		url: location.href,
		lixianKey: typeof (window.browserInterface && browserInterface.ChromeGetLixianKey) === 'function',
		download: typeof (window.browserInterface && browserInterface.CreateDownloadTask) === 'function',
		userId: (typeof USER_ID !== 'undefined' && USER_ID) ? String(USER_ID) : null,
		loggedIn: false, error: ''
	};
	try {
		const r = await fetch('https://my.115.com/?ct=ajax&ac=nav', {
			credentials: 'include', cache: 'no-store', signal: AbortSignal.timeout(5000)
		});
		if (!r.ok) throw new Error('会话验证服务返回 HTTP ' + r.status);
		const j = await r.json();
		if (j.state === true || j.state === 1 || j.state === '1') {
			page.loggedIn = !!page.userId;
		} else if (!/登录|login/i.test(String(j.error || j.message || ''))) {
			throw new Error('会话验证响应异常');
		}
	} catch (e) {
		page.error = '115 登录状态验证失败，请稍后刷新';
	}
	return page;
})()`

// Probe reads the native bridge and verifies the current server-side session.
func Probe(ctx context.Context, s *Session) (State, error) {
	var raw struct {
		URL       string `json:"url"`
		LixianKey bool   `json:"lixianKey"`
		Download  bool   `json:"download"`
		UserID    string `json:"userId"`
		LoggedIn  bool   `json:"loggedIn"`
		Error     string `json:"error"`
	}
	if err := s.Evaluate(ctx, sessionProbeExpression, &raw); err != nil {
		return State{}, err
	}
	state := State{
		Up:       true,
		LoggedIn: raw.LoggedIn,
		UserID:   raw.UserID,
		PageURL:  raw.URL,
	}
	if raw.Error != "" {
		return state, errors.New(raw.Error)
	}
	if state.LoggedIn && (!raw.LixianKey || !raw.Download) {
		return state, fmt.Errorf("cloud: page %s is missing the 115 native bridge", raw.URL)
	}
	return state, nil
}

// QuotaInfo reads the monthly cloud-download quota. Unknown shapes are not an
// error: the caller only uses a known-exhausted quota to block submission.
func QuotaInfo(ctx context.Context, s *Session) (Quota, error) {
	const expr = `(async () => {
		const pick = (...vals) => { for (const v of vals) if (typeof v === 'number') return v; return null; };
		try {
			const r = await fetch('/web/lixian/?ct=lixian&ac=get_quota_package_info', { credentials: 'include' });
			const j = await r.json();
			const d = j.data || {};
			return {
				total: pick(j.total, j.count, j.total_count, d.total, d.count),
				used: pick(j.used, j.used_count, d.used, d.used_count),
				surplus: pick(j.surplus, j.remain, j.remaining, d.surplus, d.remain, d.remaining)
			};
		} catch (e) {
			return { total: null, used: null, surplus: null };
		}
	})()`
	var raw struct {
		Total   *int64 `json:"total"`
		Used    *int64 `json:"used"`
		Surplus *int64 `json:"surplus"`
	}
	if err := s.Evaluate(ctx, expr, &raw); err != nil {
		return Quota{}, err
	}
	quota := Quota{}
	if raw.Total != nil {
		quota.Total = *raw.Total
		quota.Known = true
	}
	if raw.Used != nil {
		quota.Used = *raw.Used
		quota.Known = true
	}
	if raw.Surplus != nil {
		quota.Surplus = *raw.Surplus
		quota.SurplusKnown = true
		quota.Known = true
	}
	return quota, nil
}

// TargetDirID resolves the cloud-download target directory id.
func TargetDirID(ctx context.Context, s *Session) (string, error) {
	const expr = `(async () => {
		const r = await fetch('/?ct=lixian&ac=get_id', { credentials: 'include' });
		const j = await r.json();
		return { state: !!j.state, cid: j.cid ? String(j.cid) : '' };
	})()`
	var raw struct {
		State bool   `json:"state"`
		CID   string `json:"cid"`
	}
	if err := s.Evaluate(ctx, expr, &raw); err != nil {
		return "", err
	}
	if raw.CID == "" {
		return "", fmt.Errorf("cloud: cannot resolve cloud download directory (state=%v)", raw.State)
	}
	return raw.CID, nil
}

// SubmitURLs submits links to 115 cloud download in one batch.
func SubmitURLs(ctx context.Context, s *Session, links []string, wpPathID string) (SubmitResult, error) {
	linksJSON, err := json.Marshal(links)
	if err != nil {
		return SubmitResult{}, err
	}
	expr := fmt.Sprintf(`(async () => {
		const body = new URLSearchParams();
		body.set('savepath', '');
		body.set('wp_path_id', %s);
		const links = %s;
		links.forEach((l, i) => body.append('url[' + i + ']', l));
		const r = await fetch('/web/lixian/?ct=lixian&ac=add_task_urls', {
			method: 'POST', credentials: 'include',
			headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
			body: body.toString()
		});
		const text = await r.text();
		let j;
		try { j = JSON.parse(text); } catch (e) {
			return { state: false, errcode: -1, error_msg: 'non-json: ' + text.slice(0, 180) };
		}
		return { state: !!j.state, errcode: j.errcode || 0, error_msg: j.error_msg || j.msg || '' };
	})()`, jsString(wpPathID), string(linksJSON))

	var out SubmitResult
	if err := s.Evaluate(ctx, expr, &out); err != nil {
		return SubmitResult{}, err
	}
	return out, nil
}

// DeleteTaskByHash removes one 115 cloud-download task by info hash. 115's
// task_del accepts the hash directly and reports state=true even for a task
// that already disappeared.
func DeleteTaskByHash(ctx context.Context, s *Session, infoHash string) error {
	expr := buildDeleteTaskExpression(infoHash)

	var out struct {
		State    bool   `json:"state"`
		ErrCode  int    `json:"errcode"`
		ErrorMsg string `json:"error_msg"`
	}
	if err := s.Evaluate(ctx, expr, &out); err != nil {
		return err
	}
	if !out.State {
		return fmt.Errorf("115 删除任务失败（errcode %d）: %s", out.ErrCode, out.ErrorMsg)
	}
	return nil
}

func buildDeleteTaskExpression(infoHash string) string {
	return fmt.Sprintf(`(async () => {
		const body = new URLSearchParams();
		body.append('hash[0]', %s);
		try {
			const t = String(Math.floor(Date.now() / 1000));
			const sign = browserInterface.ChromeGetLixianKey(t, String(USER_ID));
			body.set('uid', String(USER_ID));
			body.set('sign', sign);
			body.set('time', t);
		} catch (e) {}
		const r = await fetch('/web/lixian/?ct=lixian&ac=task_del', {
			method: 'POST', credentials: 'include',
			headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
			body: body.toString()
		});
		const j = await r.json();
		return { state: !!j.state, errcode: j.errcode || 0, error_msg: j.error_msg || j.msg || '' };
	})()`, jsString(normalizeHash(infoHash)))
}

// ListTasks returns one page of 115 cloud-download tasks for a stat filter.
func ListTasks(ctx context.Context, s *Session, stat int, page int) ([]Task, error) {
	return listTasks(ctx, s, buildTaskListExpression(stat, page, ""))
}

// listTasksByInfoHash asks 115 to filter by info hash. Large accounts can have
// thousands of finished tasks, so paging cannot reliably find a fresh task.
func listTasksByInfoHash(ctx context.Context, s *Session, infoHash string) ([]Task, error) {
	return listTasks(ctx, s, buildTaskListExpression(0, 1, infoHash))
}

func listTasks(ctx context.Context, s *Session, expr string) ([]Task, error) {
	var tasks []Task
	if err := s.Evaluate(ctx, expr, &tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}

// buildTaskListExpression builds the task_lists request. A non-empty info hash
// switches the request to 115's hash filter instead of stat paging.
func buildTaskListExpression(stat int, page int, infoHash string) string {
	filter := fmt.Sprintf("body.set('stat', %s);", jsString(fmt.Sprint(stat)))
	if infoHash != "" {
		filter = fmt.Sprintf("body.set('info_hash', %s);", jsString(strings.ToLower(strings.TrimSpace(infoHash))))
	}
	return fmt.Sprintf(`(async () => {
		const body = new URLSearchParams();
		body.set('page', %s);
		%s
		try {
			const t = String(Math.floor(Date.now() / 1000));
			const sign = browserInterface.ChromeGetLixianKey(t, String(USER_ID));
			body.set('uid', String(USER_ID));
			body.set('sign', sign);
			body.set('time', t);
		} catch (e) {}
		const r = await fetch('/web/lixian/?ct=lixian&ac=task_lists', {
			method: 'POST', credentials: 'include',
			headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
			body: body.toString()
		});
		if (!r.ok) throw new Error('查询 115 云下载任务失败，HTTP ' + r.status);
		const j = await r.json();
		if (!j || [false, 0, '0', 'false'].includes(j.state) || !Array.isArray(j.tasks)) {
			throw new Error('115 云下载任务列表异常');
		}
		// 不将被浏览器舍入的数字标识用作自动扫描目录或文件。
		const safeId = id => typeof id !== 'number' || `+safeDriveInteger+`(id)
		return j.tasks.map(x => ({
			info_hash: String(x.info_hash || '').toLowerCase(),
			name: String(x.name || ''),
			size: Number(x.size) || 0,
			status: String(x.display_status || ''),
			status_text: String(x.status_text || ''),
			percent: Number(x.display_percent) || 0,
			pick_code: String(x.pick_code || ''),
			file_id: x.file_id && safeId(x.file_id) && safeId(x.delete_file_id) && safeId(x.wp_path_id) ? String(x.file_id) : '',
			delete_file_id: x.delete_file_id && safeId(x.delete_file_id) && safeId(x.wp_path_id) ? String(x.delete_file_id) : '',
			wp_path_id: x.wp_path_id != null && safeId(x.wp_path_id) ? String(x.wp_path_id) : '',
			file_category: Number(x.file_category) || 0,
			add_time: Number(x.add_time) || 0
		}));
	})()`, jsString(fmt.Sprint(page)), filter)
}

// FindTask locates a task by info hash across the downloading and finished
// lists. Page 1 is enough for the download state machine: 115 orders tasks
// newest first and a just-submitted task is at the top.
func FindTask(ctx context.Context, s *Session, infoHash string) (*Task, error) {
	tasks, err := listTasksByInfoHash(ctx, s, infoHash)
	if err != nil {
		return nil, err
	}
	want := normalizeHash(infoHash)
	for i := range tasks {
		if normalizeHash(tasks[i].InfoHash) == want {
			copy := tasks[i]
			return &copy, nil
		}
	}
	return nil, nil
}

// FindTaskDeep is the bounded historical lookup used by the cleanup path. It
// scans a small number of pages because an old completed task is not
// guaranteed to be on page 1. It never scans unboundedly.
func FindTaskDeep(ctx context.Context, s *Session, infoHash string, maxPages int) (*Task, error) {
	tasks, err := listTasksByInfoHash(ctx, s, infoHash)
	if err != nil {
		return nil, err
	}
	want := normalizeHash(infoHash)
	for i := range tasks {
		if normalizeHash(tasks[i].InfoHash) == want {
			copy := tasks[i]
			return &copy, nil
		}
	}
	return nil, nil
}

// FindUniqueTaskDeep is the cleanup lookup. A repeated info hash can belong to
// more than one 115 task/account, so ambiguity must not silently pick the first
// row and delete an unrelated file.
func FindUniqueTaskDeep(ctx context.Context, s *Session, infoHash string, maxPages int) (*Task, error) {
	tasks, err := listTasksByInfoHash(ctx, s, infoHash)
	if err != nil {
		return nil, err
	}
	want := normalizeHash(infoHash)
	var first *Task
	count := 0
	for i := range tasks {
		if normalizeHash(tasks[i].InfoHash) != want {
			continue
		}
		count++
		if first == nil {
			copy := tasks[i]
			first = &copy
		}
	}
	if count > 1 {
		return nil, ErrAmbiguousTask
	}
	return first, nil
}

func findTasksDeep(ctx context.Context, s *Session, infoHash string, maxPages int) (*Task, int, error) {
	if maxPages < 1 {
		maxPages = 5
	}
	want := normalizeHash(infoHash)
	var first *Task
	count := 0
	for _, stat := range []int{12, 13} {
		for page := 1; page <= maxPages; page++ {
			tasks, err := ListTasks(ctx, s, stat, page)
			if err != nil {
				return nil, count, err
			}
			for i := range tasks {
				if normalizeHash(tasks[i].InfoHash) == want {
					count++
					if first == nil {
						copy := tasks[i]
						first = &copy
					}
				}
			}
			if len(tasks) == 0 {
				break
			}
		}
	}
	return first, count, nil
}

// CreateDownloadTask asks the native downloader to pull a finished cloud file.
func CreateDownloadTask(ctx context.Context, s *Session, name, pickCode string) error {
	expr := fmt.Sprintf(`(() => {
		if (typeof browserInterface.CreateDownloadTask !== 'function') {
			throw new Error('CreateDownloadTask is unavailable');
		}
		const payload = { list: [{ is_dir: false, n: %s, pc: %s }], count: 1, ref_url: location.href };
		browserInterface.CreateDownloadTask(encodeURIComponent(JSON.stringify(payload)));
		return true;
	})()`, jsString(name), jsString(pickCode))
	var ok bool
	if err := s.Evaluate(ctx, expr, &ok); err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("cloud: CreateDownloadTask did not run")
	}
	return nil
}

// DeleteFileResult is the 115 web rb/delete response. 115 returns HTTP 200
// with a JSON body even for application errors.
type DeleteFileResult struct {
	State      bool   `json:"state"`
	Error      string `json:"error"`
	Errno      string `json:"errno"`
	ErrType    string `json:"errtype"`
	HTTPStatus int    `json:"http_status"`
	JSONParsed bool   `json:"json_parsed"`
}

// DeleteFile moves one actual 115 cloud file to the recycle bin. parentID is
// 115's wp_path_id and fileID is delete_file_id; the task's file_id must not be
// used as fileID because it can identify the parent directory instead.
func DeleteFile(ctx context.Context, s *Session, parentID, fileID string) (DeleteFileResult, error) {
	parentID = strings.TrimSpace(parentID)
	fileID = strings.TrimSpace(fileID)
	if parentID == "" || fileID == "" {
		return DeleteFileResult{}, fmt.Errorf("cloud: delete file requires parent id and file id")
	}
	var result DeleteFileResult
	if err := s.Evaluate(ctx, deleteFileExpression(parentID, fileID), &result); err != nil {
		return DeleteFileResult{}, err
	}
	return result, nil
}

func deleteFileExpression(parentID, fileID string) string {
	return fmt.Sprintf(`(async () => {
		const body = new URLSearchParams();
		body.set('pid', %s);
		body.set('fid[0]', %s);
		body.set('ignore_warn', '1');
		let r;
		try {
			r = await fetch('https://webapi.115.com/rb/delete', {
				method: 'POST',
				credentials: 'include',
				headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
				body: body.toString()
			});
		} catch (e) {
			return { state: false, error: 'fetch failed: ' + String(e), errno: '', errtype: '', http_status: 0, json_parsed: false };
		}
		const text = await r.text();
		try {
			const j = JSON.parse(text);
			const state = j.state === true || j.state === 1 || j.state === '1';
			return {
				state,
				error: String(j.error || ''),
				errno: j.errno === undefined || j.errno === null ? '' : String(j.errno),
				errtype: j.errtype === undefined || j.errtype === null ? '' : String(j.errtype),
				http_status: Number(r.status) || 0,
				json_parsed: true
			};
		} catch (e) {
			return {
				state: false,
				error: 'invalid 115 response: ' + text.slice(0, 200),
				errno: '',
				errtype: '',
				http_status: Number(r.status) || 0,
				json_parsed: false
			};
		}
	})()`, jsString(parentID), jsString(fileID))
}

// WaitForTask polls 115 until the task reaches a terminal or usable state.
// It returns the last observed task so callers can report progress.
func WaitForTask(ctx context.Context, s *Session, infoHash string, interval time.Duration, onProgress func(Task)) (*Task, error) {
	if interval <= 0 {
		interval = 15 * time.Second
	}
	var last *Task
	for {
		if s.client != nil && !s.client.Guard.Wait(ctx) {
			return last, ctx.Err()
		}
		task, err := FindTask(ctx, s, infoHash)
		if err != nil {
			return last, err
		}
		if task != nil {
			last = task
			if onProgress != nil {
				onProgress(*task)
			}
			if task.Finished() {
				return task, nil
			}
			if task.Status == "failed" || task.Status == "deleted" {
				return task, fmt.Errorf("cloud: 115 task %s (%s)", task.Status, task.StatusText)
			}
		}
		select {
		case <-ctx.Done():
			if last != nil {
				return last, ctx.Err()
			}
			return nil, ctx.Err()
		case <-time.After(interval):
		}
	}
}

func normalizeHash(value string) string {
	out := make([]rune, 0, len(value))
	for _, r := range value {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		out = append(out, r)
	}
	return string(out)
}

// jsString quotes a value as a JavaScript string literal.
func jsString(value string) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return `""`
	}
	return string(encoded)
}
