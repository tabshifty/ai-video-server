package repository

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"video-server/internal/models"
)

func TestShortFeedMix(t *testing.T) {
	groups := map[string][]uuid.UUID{}
	kinds := map[uuid.UUID]string{}
	for _, kind := range []string{"unseen", "fresh", "interest", "old", "recent"} {
		for i := 0; i < 30; i++ {
			id := uuid.New()
			groups[kind] = append(groups[kind], id)
			kinds[id] = kind
		}
	}
	picks := mixShortFeed(groups, 20)
	counts := map[string]int{}
	for _, id := range picks {
		counts[kinds[id]]++
	}
	if len(picks) != 20 || counts["unseen"] != 10 || counts["fresh"] != 4 || counts["interest"] != 4 || counts["old"] != 2 {
		t.Fatal(counts)
	}
	// 新入库与兴趣标签同时命中，不能重复占位。
	groups["fresh"] = groups["interest"]
	groups["old"] = nil
	for _, limit := range []int{1, 3, 7, 20, 100} {
		seen := map[uuid.UUID]bool{}
		picks = mixShortFeed(groups, limit)
		if len(picks) != min(limit, 90) {
			t.Fatal(limit, len(picks))
		}
		for i, id := range picks {
			if seen[id] || (i < 60 && kinds[id] == "recent") {
				t.Fatalf("重复或过早放宽七天限制：%d %d", limit, i)
			}
			seen[id] = true
		}
	}
}

func TestShortFeedCollections(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	items := make([]models.RecommendedVideo, 6)
	for i, group := range []uuid.UUID{a, a, a, b, b, b} {
		items[i] = models.RecommendedVideo{ID: uuid.New(), Collections: []models.VideoCollection{{ID: group}}}
	}
	prev := models.RecommendedVideo{ID: uuid.New(), Collections: []models.VideoCollection{{ID: uuid.New()}, {ID: a}}}
	spreadShortCollections(items, prev)
	for _, item := range items {
		if item.Collections[0].ID == prev.Collections[len(prev.Collections)-1].ID {
			t.Fatal("相邻同合集", items)
		}
		prev = item
	}
}

func TestShortFeedDatabase(t *testing.T) {
	ctx := context.Background()
	pool := cloudVideoTestPool(t)
	repo := NewVideoRepository(pool)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	me, other := uuid.New(), uuid.New()
	exec("INSERT INTO users(id,username,email,password_hash) VALUES ($1,'a','a','x'),($2,'b','b','x')", me, other)
	add := func(name string) uuid.UUID {
		id := uuid.New()
		exec("INSERT INTO videos(id,title,type,status,created_at) VALUES ($1,$2,'short','ready',now()-interval '40 days')", id, name)
		return id
	}
	get := func(user uuid.UUID, smart bool, size int, exclude ...uuid.UUID) []models.RecommendedVideo {
		t.Helper()
		items, err := repo.ShortFeed(ctx, user, smart, size, exclude)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[uuid.UUID]bool{}
		for _, v := range items {
			if seen[v.ID] || v.Type != "short" {
				t.Fatal(items)
			}
			seen[v.ID] = true
		}
		return items
	}
	disliked := add("点踩")
	exec("INSERT INTO videos(id,title,type,status) VALUES ($1,'电影','movie','ready'),($2,'失败','short','failed')", uuid.New(), uuid.New())
	toggle := func() {
		t.Helper()
		if _, err := repo.ToggleAction(ctx, me, disliked, "dislike"); err != nil {
			t.Fatal(err)
		}
	}
	toggle()
	for _, smart := range []bool{false, true} {
		if len(get(me, smart, 20, disliked)) != 0 || len(get(other, smart, 20)) != 1 {
			t.Fatal("点踩或账号隔离", smart)
		}
	}
	toggle()
	if len(get(me, true, 20)) != 1 {
		t.Fatal("取消点踩未生效")
	}
	toggle()
	recent := add("刚看")
	old := add("旧片")
	exec("INSERT INTO user_video_actions(user_id,video_id,action_type,watch_seconds,updated_at) VALUES ($1,$2,'view',5,now()-interval '9 days'),($1,$3,'view',5,now()-interval '30 days'),($1,$3,'favorite',0,now())", me, old, recent)
	if err := repo.UpsertViewHistory(ctx, me, recent, 20, true); err != nil {
		t.Fatal(err)
	}
	if got := get(me, true, 1); len(got) != 1 || got[0].ID != old {
		t.Fatal("应按最近观看时间回避", got)
	}
	if got := get(me, true, 2, old); len(got) != 1 || got[0].ID != recent {
		t.Fatal("回退应先放宽七天再放宽当前窗口", got)
	}
	if got := get(me, true, 20, old, recent); len(got) != 2 || got[0].ID == recent {
		t.Fatal("耗尽后应从最早看过的开始且避开队尾", got)
	}
	exec("INSERT INTO video_tags(video_id,tag) VALUES ($1,'风光')", recent)
	for i := 0; i < 24; i++ {
		add("普通")
	}
	for i := 0; i < 4; i++ {
		id := add("兴趣")
		exec("INSERT INTO video_tags(video_id,tag) VALUES ($1,'风光')", id)
		exec("UPDATE videos SET created_at=now() WHERE id=$1", add("新增"))
	}
	if got := get(me, true, 20); len(got) == 20 {
		counts := map[string]int{}
		for _, item := range got {
			counts[item.Title]++
		}
		if counts["新增"] < 4 || counts["兴趣"] < 4 || counts["旧片"] != 1 || counts["刚看"] != 0 || counts["点踩"] != 0 {
			t.Fatal(counts)
		}
	} else {
		t.Fatal(got)
	}
	// 预取发生在队尾还剩五条时。小库耗尽后，不能把还没播的五条再次排到最前。
	exec("UPDATE videos SET status='failed' WHERE type='short'")
	var queue []uuid.UUID
	for i := 0; i < 10; i++ {
		id := add("小库")
		queue = append(queue, id)
		if i < 5 {
			if err := repo.UpsertViewHistory(ctx, me, id, 5, false); err != nil {
				t.Fatal(err)
			}
		}
	}
	got := get(me, true, 5, queue...)
	if len(got) != 5 {
		t.Fatal(got)
	}
	for i, v := range got {
		if v.ID != queue[i] {
			t.Fatal("不应紧接着重复预取的视频", i, v.ID)
		}
	}
}
