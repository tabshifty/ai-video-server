package repository

import (
	"os"
	"strings"
	"testing"
)

// 短剧删除视频时必须走 deleteVideoDependencies，否则 transcoding_jobs 与
// user_video_actions 的外键会让删除失败或留下孤儿行。
func TestDramaRepositoryDeletesVideoDependencies(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile("drama_repository.go")
	if err != nil {
		t.Fatalf("read drama repository: %v", err)
	}
	source := string(raw)

	if uses := strings.Count(source, "deleteVideoDependencies(ctx, tx,"); uses < 3 {
		t.Fatalf("deleteVideoDependencies calls = %d, want >= 3 (replace/delete episode/delete drama)", uses)
	}
	if strings.Contains(source, "DELETE FROM videos") {
		t.Fatal("短剧仓储不能直接 DELETE FROM videos，必须复用依赖清理")
	}
	if !strings.Contains(source, "FROM videos WHERE id=$3 AND type='drama'") {
		t.Fatal("短剧集绑定必须校验视频行 type='drama'")
	}
}

// 短剧集不能出现在面向客户端的发现类查询里：搜索、继续观看、我的上传、
// 收藏/喜欢、推荐候选与演员作品都必须显式排除 type='drama'。
func TestContentQueriesExcludeDrama(t *testing.T) {
	t.Parallel()

	for file, wantAtLeast := range map[string]int{
		"app_repository.go":   6,
		"video_repository.go": 2,
		"actor_repository.go": 2,
	} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		if got := strings.Count(string(raw), "type <> 'drama'"); got < wantAtLeast {
			t.Fatalf("%s drama exclusions = %d, want >= %d", file, got, wantAtLeast)
		}
	}
}
