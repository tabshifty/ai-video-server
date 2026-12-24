package cloud

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// 保持调用方原有错误文案，诊断仅携带这里构造的安全摘要。
type playbackFailure struct{ reason string }

func (e playbackFailure) Error() string { return errMedia.Error() }
func (e playbackFailure) Unwrap() error { return errMedia }
func mediaFailure(reason string) error  { return playbackFailure{reason} }
func mediaStatus(status int) error {
	if status < 100 || status > 599 {
		return mediaFailure("上游响应无效")
	}
	return mediaFailure(fmt.Sprintf("上游返回 HTTP %d", status))
}

var (
	errDriveLogin   = errors.New("请检查部署机 115 浏览器并重新扫码登录")
	errDriveAccount = errors.New("115 账号不匹配，请检查登录状态")
)

// PlaybackFailureReason 不能直接记录浏览器异常或网络错误，可能包含网盘凭据。
func PlaybackFailureReason(err error) string {
	var failure playbackFailure
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "上游请求超时"
	case errors.Is(err, errDriveLogin):
		return "115 浏览器会话不可用，请检查登录"
	case errors.Is(err, errDriveAccount):
		return "115 账号与文件所属账号不一致"
	case errors.As(err, &failure):
		return failure.reason
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return "原文件数据提前结束"
	case errors.Is(err, errMedia):
		return "视频源或播放参数无效"
	default:
		return "取流请求未完成"
	}
}
