package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"video-server/internal/repository"
)

func TestArchiveAssistantPostgres(t *testing.T) {
	ctx := context.Background()
	db := workspaceIntegrationDB(t)
	svc := &ArchiveImportService{db: db, repo: repository.NewVideoRepository(db)}
	cipher, err := NewPasswordVaultCipher("for-tests-only")
	if err != nil {
		t.Fatal(err)
	}
	a := NewArchiveAssistant(svc, cipher)
	calls := 0
	a.client.Transport = adviceTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "channel.example" || r.Header.Get("Authorization") != "Bearer channel-secret" {
			t.Fatal("凭据或渠道错误")
		}
		if r.URL.Path == "/v1/models" {
			return adviceReply("application/json", `{"data":[{"id":"other"},{"id":"chosen"},{"id":"other"}]}`), nil
		}
		calls++
		raw, e := io.ReadAll(r.Body)
		if e != nil {
			t.Fatal(e)
		}
		if r.URL.Path != "/v1/responses" || !strings.Contains(string(raw), "隐私") || !strings.Contains(string(raw), "内部标题") || !strings.Contains(string(raw), "EP01") || strings.Contains(string(raw), "channel-secret") {
			t.Fatal("请求协议或名称发送范围错误")
		}
		var body struct {
			Input string `json:"input"`
		}
		if e = json.Unmarshal(raw, &body); e != nil {
			t.Fatal(e)
		}
		var manifest assistantManifest
		if e = json.Unmarshal([]byte(body.Input), &manifest); e != nil {
			t.Fatal(e)
		}
		if manifest.Title != "内部标题" || !slices.Equal(manifest.Videos, []string{"总合集"}) {
			t.Fatal(manifest)
		}
		groups := []assistantPartition{{Name: "隐私甲", Collection: "隐私甲", Reason: "独立题材"}, {Name: "隐私甲图片", Collection: "隐私甲", Reason: "独立题材"}, {Name: "隐私乙", Collection: "隐私乙", Reason: "独立题材"}}
		titles := map[string]string{}
		for _, u := range manifest.Units {
			target := 0
			if u.Kind == "image" {
				target = 1
			} else if u.Dirs[0] == "隐私乙" {
				target = 2
			}
			groups[target].IDs = append(groups[target].IDs, u.ID)
			titles[u.ID] = "{总} · {主体} · {号}"
		}
		content, e := json.Marshal(map[string]any{"groups": groups, "titles": titles})
		if e != nil {
			t.Fatal(e)
		}
		reply, e := json.Marshal(map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": string(content)}}}}})
		if e != nil {
			t.Fatal(e)
		}
		return adviceReply("application/json", string(reply)), nil
	})
	blank, err := a.Settings(ctx)
	if err != nil || blank.Enabled || blank.HasKey || blank.Protocol != "chat" {
		t.Fatalf("default: %+v %v", blank, err)
	}
	if _, e := a.Preview(ctx, uuid.New(), ArchiveAIRequest{}); e == nil || calls > 0 {
		t.Fatal("disabled")
	}
	form := ArchiveAIInput{ArchiveAISettings: ArchiveAISettings{Protocol: "responses", BaseURL: "https://channel.example", Model: "chosen", Enabled: true}, Key: "channel-secret"}
	ids, err := a.Models(ctx, form)
	if err != nil || !slices.Equal(ids, []string{"chosen", "other"}) {
		t.Fatal("models", ids, err)
	}
	form.Model = "unknown"
	if _, e := a.SaveSettings(ctx, form); e == nil {
		t.Fatal("accepted unknown model")
	}
	form.Model = "chosen"
	cfg, err := a.SaveSettings(ctx, form)
	if err != nil || cfg.Revision != 1 || !cfg.HasKey {
		t.Fatal("save", cfg, err)
	}
	if _, e := a.SaveSettings(ctx, form); e == nil {
		t.Fatal("stale revision")
	}
	var stored string
	if err = db.QueryRow(ctx, "SELECT value::text FROM admin_settings WHERE key=$1", assistantSettingKey).Scan(&stored); err != nil || strings.Contains(stored, "channel-secret") {
		t.Fatal("credential persisted in plaintext", err)
	}
	form = ArchiveAIInput{ArchiveAISettings: cfg}
	form.BaseURL = "https://other.example"
	if _, e := a.Models(ctx, form); e == nil {
		t.Fatal("old credential used with new URL")
	}
	form.BaseURL = cfg.BaseURL
	if _, err = a.Models(ctx, form); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := db.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	batch, all, reuse := uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO collections(id,name,normalized_name) VALUES($1,'总合集','总合集'),($2,'隐私甲','隐私甲')`, all, reuse)
	exec(`INSERT INTO archive_import_batches(id,title,original_filename,archive_format,original_path,extracted_dir,status,workspace_generation,default_video_collection_ids)
 VALUES($1,'内部标题','素材.zip','zip','/test.zip','/test','ready',true,$2)`, batch, []uuid.UUID{all})
	for _, path := range []string{"隐私甲/短/EP01.mp4", "隐私甲/长/b.mp4", "隐私甲/短/p.jpg", "隐私乙/c.mp4"} {
		kind := "video"
		if strings.HasSuffix(path, "jpg") {
			kind = "image"
		}
		exec(`INSERT INTO archive_import_files(id,batch_id,relative_path,file_path,entry_type,media_kind,file_size,title)
 VALUES($1,$2,$3,$3,'file',$4,10,'标题')`, uuid.New(), batch, path, kind)
	}
	current, err := svc.GetArchiveWorkspace(ctx, batch)
	if err != nil {
		t.Fatal(err)
	}
	request := ArchiveAIRequest{Version: current.Version, Cursor: current.ArchiveCursor, SettingsRevision: cfg.Revision}
	// 关闭配置要立即取消未完成的请求，不能让后台回复重新填入缓存。
	original := a.client.Transport
	started := make(chan struct{})
	a.client.Transport = adviceTransport(func(r *http.Request) (*http.Response, error) {
		close(started)
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	work, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		_, e := a.Preview(work, batch, request)
		finished <- e
	}()
	select {
	case <-started:
	case <-work.Done():
		t.Fatal("模型请求未启动")
	}
	if _, e := a.Preview(ctx, batch, request); e == nil {
		t.Fatal("同批次不能重复发送")
	}
	form.Enabled = false
	disabled, err := a.SaveSettings(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	if e := <-finished; e == nil || work.Err() != nil {
		t.Fatal("禁用没有取消请求", e)
	}
	a.client.Transport = original
	form.Enabled, form.Revision = true, disabled.Revision
	cfg, err = a.SaveSettings(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	form.Revision = cfg.Revision
	if _, e := a.Preview(ctx, batch, request); !errors.Is(e, errAssistantConfig) || calls != 0 {
		t.Fatal("旧设置不应继续发送", e)
	}
	request.SettingsRevision = cfg.Revision
	p, err := a.Preview(ctx, batch, request)
	if err != nil || len(p.Groups) != 3 || calls != 1 {
		t.Fatalf("preview: %+v %v", p, err)
	}
	cached, err := a.Preview(ctx, batch, request)
	if err != nil || !cached.Cached || cached.ID != p.ID || calls != 1 {
		t.Fatal("cache miss", err)
	}
	count := func(q string) int {
		var n int
		if e := db.QueryRow(ctx, q).Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	if count("SELECT count(*) FROM collections_images") != 0 || count("SELECT count(*) FROM collections") != 2 {
		t.Fatal("preview wrote to library")
	}
	if _, e := a.Apply(ctx, uuid.New(), p.ID, nil); e == nil {
		t.Fatal("wrong batch accepted")
	}
	exec("UPDATE archive_import_batches SET progress_revision=progress_revision+1 WHERE id=$1", batch)
	if _, e := a.Apply(ctx, batch, p.ID, nil); !errors.Is(e, ErrArchiveWorkspaceConflict) {
		t.Fatal("stale cursor", e)
	}
	request.Cursor.Revision++
	p, err = a.Preview(ctx, batch, request)
	if err != nil {
		t.Fatal(err)
	}
	// 在预览后制造同名冲突，验证整笔事务回滚。
	exec("INSERT INTO collections(id,name,normalized_name) VALUES($1,'隐私乙','隐私乙')", uuid.New())
	if _, e := a.Apply(ctx, batch, p.ID, nil); e == nil {
		t.Fatal("expected creation conflict")
	}
	if count("SELECT count(*) FROM collections_images") != 0 || count("SELECT version FROM archive_import_workspaces") != 1 {
		t.Fatal("partial write")
	}
	updated, err := a.Preview(ctx, batch, request)
	if err != nil || updated.ID == p.ID || !updated.Cached || calls != 2 {
		t.Fatal("同名冲突后应重新匹配本地合集，不重复请求渠道", err)
	}
	if _, e := a.Apply(ctx, batch, p.ID, nil); e == nil {
		t.Fatal("旧的创建计划已失效")
	}
	p = updated
	// 预览策略和文件选择按新组及媒体类型关联，跨组选择须回滚。
	titles := make([]*ArchiveAITitleSelection, len(p.Groups))
	var photoID string
	for i, group := range p.Groups {
		if group.Title == "" || len(group.Suggestions) == 0 || len(group.Targets) != 2 || !group.Targets[0].Shared || group.Targets[1].Shared {
			t.Fatal("缓存或目标重匹配丢失标题建议", group)
		}
		choices := map[string]string{}
		for _, f := range current.Files {
			if group.Targets[1].Kind != f.MediaKind || !strings.Contains(f.RelativePath, group.Targets[1].Name) {
				continue
			}
			switch {
			case f.MediaKind == "image":
				photoID = f.ID.String()
				choices[photoID] = "uniform"
			case strings.Contains(f.RelativePath, "EP01"):
				choices[f.ID.String()] = "suggested"
			case strings.Contains(f.RelativePath, "隐私乙"):
				choices[f.ID.String()] = "filename"
			}
		}
		titles[i] = &ArchiveAITitleSelection{Uniform: group.Title, Choices: choices}
	}
	for i, group := range p.Groups {
		if group.Videos == 0 {
			continue
		}
		invalid := slices.Clone(titles)
		invalid[i] = &ArchiveAITitleSelection{Uniform: "标题", Choices: map[string]string{photoID: "uniform"}}
		if _, e := a.Apply(ctx, batch, p.ID, invalid); !errors.Is(e, ErrArchiveWorkspaceConflict) {
			t.Fatal("允许跨组改标题", e)
		}
		break
	}
	if count("SELECT count(*) FROM collections_images") != 0 || count("SELECT version FROM archive_import_workspaces") != 1 {
		t.Fatal("标题校验失败未回滚合集")
	}
	saved, err := a.Apply(ctx, batch, p.ID, titles)
	if err != nil || saved.Version != 2 || len(saved.Draft.Groups) != 3 {
		t.Fatalf("apply: %v v%d", err, saved.Version)
	}
	if count("SELECT count(*) FROM collections_images") != 2 || count("SELECT count(*) FROM collections") != 3 || count("SELECT count(*) FROM archive_import_workspace_jobs") != 0 {
		t.Fatal("unexpected writes")
	}
	expected := map[string]string{"EP01.mp4": "内部标题 · 隐私甲 · EP01", "p.jpg": "内部标题 · 隐私甲图片", "b.mp4": "内部标题", "c.mp4": "c"}
	for _, file := range saved.Files {
		v := saved.Effective[file.ID.String()]
		node := saved.Draft.Files[file.ID.String()]
		if v.Title != expected[node.Name] || (node.Name == "b.mp4" && node.Config.TitleMode != nil) {
			t.Fatalf("保存与预览不符 %s: %+v", node.Name, v)
		}
		if file.MediaKind == "video" {
			if !slices.Contains(v.VideoCollectionIDs, all) || len(v.VideoCollectionIDs) != 2 || len(v.ImageCollectionIDs) > 0 {
				t.Fatal("video assignment", v)
			}
			if strings.Contains(file.RelativePath, "隐私甲") && !slices.Contains(v.VideoCollectionIDs, reuse) {
				t.Fatal("missing existing collection")
			}
		} else if len(v.VideoCollectionIDs) != 0 || len(v.ImageCollectionIDs) != 2 {
			t.Fatal("unexpected photo pairing", v)
		}
	}
	if _, e := a.Apply(ctx, batch, p.ID, nil); e == nil {
		t.Fatal("replayed")
	}
	undo, err := svc.SaveArchiveWorkspace(ctx, batch, ArchiveWorkspaceSave{Version: saved.Version, Cursor: &saved.ArchiveCursor, Draft: current.Draft})
	if err != nil || !reflect.DeepEqual(undo.Draft, current.Draft) || calls != 2 || count("SELECT count(*) FROM collections_images") != 2 {
		t.Fatal("撤销应恢复分组和标题，保留已建合集且不请求模型", err)
	}
	form.Enabled = false
	off, err := a.SaveSettings(ctx, form)
	if err != nil || off.Enabled || !off.HasKey {
		t.Fatal(err)
	}
	clear, err := a.SaveSettings(ctx, ArchiveAIInput{ArchiveAISettings: off, Clear: true})
	if err != nil || clear.HasKey || clear.Enabled {
		t.Fatal("clear", err)
	}
}

func TestArchiveAssistantMixedPostgres(t *testing.T) {
	ctx := context.Background()
	db := workspaceIntegrationDB(t)
	svc := &ArchiveImportService{db: db, repo: repository.NewVideoRepository(db)}
	cipher, err := NewPasswordVaultCipher("fixture-only")
	if err != nil {
		t.Fatal(err)
	}
	a := NewArchiveAssistant(svc, cipher)
	batch, video := uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := db.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(`INSERT INTO collections(id,name,normalized_name) VALUES($1,'旅行','旅行'),($2,'无关相册','无关相册')`, video, uuid.New())
	exec(`INSERT INTO archive_import_batches(id,title,original_filename,archive_format,original_path,extracted_dir,status,workspace_generation,default_video_collection_ids)
 VALUES($1,'www.example.org@旅行视频合集','原始包.zip','zip','/private/test.zip','/private/test','ready',true,$2)`, batch, []uuid.UUID{video})
	ids := map[string]string{}
	for _, p := range []string{"www.example.com@海边/V/日落 05.mp4", "www.example.com@海边/V/雨林 07.mp4", "TP/海边 02.jpg", "TP/雨林 03.jpg", "TP/雨林 09.jpg"} {
		kind := "video"
		if strings.HasSuffix(p, ".jpg") {
			kind = "image"
		}
		id := uuid.New()
		ids[p] = id.String()
		exec(`INSERT INTO archive_import_files(id,batch_id,relative_path,file_path,entry_type,media_kind,file_size,title)
 VALUES($1,$2,$3,'/private/'||$3,'file',$4,10,'默认标题')`, id, batch, p, kind)
	}
	ws, err := svc.GetArchiveWorkspace(ctx, batch)
	if err != nil {
		t.Fatal(err)
	}
	manualID := ids["TP/雨林 09.jpg"]
	manualTitle := "专用手工标题"
	node := ws.Draft.Files[manualID]
	node.Config.Title = &manualTitle
	ws.Draft.Files[manualID] = node
	ws, err = svc.SaveArchiveWorkspace(ctx, batch, ArchiveWorkspaceSave{Version: ws.Version, Cursor: &ws.ArchiveCursor, Draft: ws.Draft})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	a.client.Transport = adviceTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/models" {
			return adviceReply("application/json", `{"data":[{"id":"fixture"}]}`), nil
		}
		calls++
		var body struct{ Messages []struct{ Content string } }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Messages) != 2 {
			t.Fatal(err)
		}
		input := body.Messages[1].Content
		for _, forbidden := range []string{"example.", "private", "原始包", "无关相册", "专用手工标题", "fixture-only", video.String(), batch.String(), manualID, ".jpg"} {
			if strings.Contains(input, forbidden) {
				t.Fatal("不应发送", forbidden)
			}
		}
		var m assistantManifest
		if err := json.Unmarshal([]byte(input), &m); err != nil || m.Title != "旅行视频合集" || len(m.Units) != 4 || !slices.Equal(m.Videos, []string{"旅行"}) {
			t.Fatal(m, err)
		}
		groups := []assistantPartition{{Name: "海边"}, {Name: "雨林"}}
		titles := map[string]string{}
		for _, u := range m.Units {
			idx := 0
			if strings.Contains(u.Names[0], "雨林") {
				idx = 1
			}
			groups[idx].IDs = append(groups[idx].IDs, u.ID)
			titles[u.ID] = "{总} · {主体} {号}"
		}
		out, e := json.Marshal(map[string]any{"root": "旅行", "groups": groups, "titles": titles})
		if e != nil {
			t.Fatal(e)
		}
		quoted, e := json.Marshal(string(out))
		if e != nil {
			t.Fatal(e)
		}
		return adviceReply("application/json", `{"choices":[{"message":{"content":`+string(quoted)+`},"finish_reason":"stop"}]}`), nil
	})
	cfg, err := a.SaveSettings(ctx, ArchiveAIInput{ArchiveAISettings: ArchiveAISettings{Protocol: "chat", BaseURL: "https://channel.example", Model: "fixture", Enabled: true}, Key: "fixture-only"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := a.Preview(ctx, batch, ArchiveAIRequest{Version: ws.Version, Cursor: ws.ArchiveCursor, SettingsRevision: cfg.Revision})
	if err != nil || calls != 1 || p.Original != 2 || len(p.Groups) != 2 {
		t.Fatal(p, err)
	}
	titles := make([]*ArchiveAITitleSelection, len(p.Groups))
	for i, g := range p.Groups {
		if len(g.Targets) != 4 || g.Targets[0].existing != video || g.Targets[1].Name != g.Name || g.Targets[2].Reuse || g.Targets[2].Name != "旅行" || g.Targets[3].Name != g.Name {
			t.Fatal(g.Targets)
		}
		titles[i] = &ArchiveAITitleSelection{Choices: map[string]string{}}
		for id := range g.Suggestions {
			if id != manualID {
				titles[i].Choices[id] = "suggested"
			}
		}
	}
	wrong := ids["TP/雨林 03.jpg"]
	titles[0].Choices[wrong] = "suggested"
	if _, err := a.Apply(ctx, batch, p.ID, titles); !errors.Is(err, ErrArchiveWorkspaceConflict) {
		t.Fatal("同一目录也禁止跨组选择", err)
	}
	delete(titles[0].Choices, wrong)
	saved, err := a.Apply(ctx, batch, p.ID, titles)
	if err != nil || calls != 1 {
		t.Fatal(err, calls)
	}
	var image uuid.UUID
	if err = db.QueryRow(ctx, "SELECT id FROM collections_images WHERE name='旅行'").Scan(&image); err != nil {
		t.Fatal(err)
	}
	for path, id := range ids {
		values := saved.Effective[id]
		g := p.Groups[0]
		if strings.Contains(path, "雨林") {
			g = p.Groups[1]
		}
		want := g.Suggestions[id]
		if id == manualID {
			want = manualTitle
		}
		if values.Title != want || values.Title == "" || saved.Draft.Files[id].Name != ws.Draft.Files[id].Name || len(values.VideoCollectionIDs) != 2 || len(values.ImageCollectionIDs) != 2 || values.VideoCollectionIDs[0] != video || values.ImageCollectionIDs[0] != image || !slices.Equal(values.SharedVideos, []uuid.UUID{video}) || !slices.Equal(values.SharedImages, []uuid.UUID{image}) {
			t.Fatal(path, values, want)
		}
	}
	var count int
	if err = db.QueryRow(ctx, "SELECT (SELECT count(*) FROM collections_images)+(SELECT count(*) FROM archive_import_workspace_jobs)").Scan(&count); err != nil || count != 3 {
		t.Fatal(count, err)
	}
}
