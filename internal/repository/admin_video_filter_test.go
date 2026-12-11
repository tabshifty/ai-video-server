package repository

import (
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"video-server/internal/models"
)

func TestAdminVideoWhereClauseCollectionFilter(t *testing.T) {
	id := uuid.New()
	for _, tc := range []struct {
		name     string
		filter   models.AdminVideoFilter
		wantArgs []any
		wantSQL  []string
	}{
		{name: "旧请求不限制合集", wantSQL: []string{"v.type <> 'drama'"}},
		{name: "合集使用关联表精确匹配", filter: models.AdminVideoFilter{CollectionID: &id}, wantArgs: []any{id}, wantSQL: []string{"EXISTS (SELECT 1 FROM video_collections vc WHERE vc.video_id=v.id AND vc.collection_id=$1)"}},
		{name: "组合筛选保持参数位置与关键词值", filter: models.AdminVideoFilter{Type: "short", Status: "failed", Keyword: "测试'", CollectionID: &id}, wantArgs: []any{"short", "failed", "%测试'%", id}, wantSQL: []string{"v.type = $1", "v.status = $2", "LOWER(v.title) LIKE $3", "vc.collection_id=$4"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where, args := adminVideoWhereClause(tc.filter)
			if len(args) != len(tc.wantArgs) || (len(args) > 0 && !reflect.DeepEqual(args, tc.wantArgs)) {
				t.Fatalf("args=%#v want=%#v", args, tc.wantArgs)
			}
			for _, want := range tc.wantSQL {
				if !strings.Contains(where, want) {
					t.Fatalf("where=%s missing=%s", where, want)
				}
			}
			if tc.filter.CollectionID == nil && strings.Contains(where, "video_collections") {
				t.Fatalf("旧请求不能附加合集限制: %s", where)
			}
		})
	}
}
