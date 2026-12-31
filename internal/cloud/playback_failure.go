package cloud

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// 保持调用方原有错误文案，诊断仅携带这里构造的安全摘要。
type playbackFailure struct {
	reason string
	cause  error
}

func (e *playbackFailure) Error() string { return e.cause.Error() }
func (e *playbackFailure) Unwrap() error { return e.cause }
func mediaFailure(reason string) error   { return &playbackFailure{reason, errMedia} }

type mediaStatusCode int

// HTTPStatus 仅提取已核实的上游状态，绝不从可能带有凭据的错误原文猜测。
func HTTPStatus(err error) int {
	var status mediaStatusCode
	if errors.As(err, &status) {
		return int(status)
	}
	return 0
}

func (s mediaStatusCode) Error() string { return errMedia.Error() }
func (s mediaStatusCode) Unwrap() error { return errMedia }

func mediaStatus(status int) error {
	if status < 100 || status > 599 {
		return mediaFailure("上游响应无效")
	}
	return &playbackFailure{fmt.Sprintf("上游返回 HTTP %d", status), mediaStatusCode(status)}
}

var (
	// ErrSegmentTooLarge 仅用于已确认超限的 TS，刷新签名不能缩小同一个分片。
	ErrSegmentTooLarge = mediaFailure("上游分片过大")
	errDriveLogin      = errors.New("请检查部署机 115 浏览器并重新扫码登录")
	errDriveAccount    = errors.New("115 账号不匹配，请检查登录状态")
)

func segmentFailure(err error, index int, quality, track string, p *Playlist) error {
	// quality 和 track 已通过 validPlaybackStream 校验。标签由解析器生成，不取上游原文。
	if p != nil && p.qualityLabel != "" {
		quality = p.qualityLabel
	} else if quality == "" {
		quality = "默认"
	}
	if track != "" {
		quality += "，轨道 " + track
	}
	return &playbackFailure{fmt.Sprintf("%s（分片 %d.ts，画质 %s）", PlaybackFailureReason(err), index, quality), err}
}

// PlaybackFailureReason 不能直接记录浏览器异常或网络错误，可能包含网盘凭据。
func PlaybackFailureReason(err error) string {
	var failure *playbackFailure
	switch {
	case errors.As(err, &failure):
		return failure.reason
	case errors.Is(err, context.DeadlineExceeded):
		return "上游请求超时"
	case errors.Is(err, ErrBrowserDown):
		return "115 浏览器不可用"
	case errors.Is(err, ErrLoginRequired):
		return "115 登录已失效"
	case errors.Is(err, errDriveLogin):
		return "115 浏览器会话不可用，请检查登录"
	case errors.Is(err, errDriveAccount):
		return "115 账号与文件所属账号不一致"
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return "原文件数据提前结束"
	case errors.Is(err, errMedia):
		return "视频源或播放参数无效"
	default:
		return "取流请求未完成"
	}
}
