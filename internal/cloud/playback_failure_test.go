package cloud

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestPlaybackFailureReason(t *testing.T) {
	_, invalid := parseMedia("https://example.invalid/?token=secret", "private")
	if !errors.Is(invalid, errMedia) || invalid.Error() != errMedia.Error() {
		t.Fatalf("未保留原有媒体错误: %v", invalid)
	}
	for _, tc := range []struct {
		err  error
		want string
	}{
		{invalid, "播放清单格式无效"},
		{mediaStatus(403), "上游返回 HTTP 403"},
		{fmt.Errorf("token=secret: %w", errDriveLogin), "115 浏览器会话不可用，请检查登录"},
		{errDriveAccount, "115 账号与文件所属账号不一致"},
		{context.DeadlineExceeded, "上游请求超时"},
		{errors.New("https://example.invalid/?token=secret"), "取流请求未完成"},
	} {
		if got := PlaybackFailureReason(tc.err); got != tc.want {
			t.Errorf("期望 %q，实际 %q", tc.want, got)
		}
	}
}
