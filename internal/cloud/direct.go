package cloud

import (
	"context"
	"net/url"
	"regexp"
	"strings"
)

// DirectPlaylist 只允许通过已发布视频的鉴权接口临时返回，禁止持久化或记录正文。
type DirectPlaylist struct {
	Text    string   `json:"playlist"`
	Parts   []string `json:"parts"`
	Agent   string   `json:"user_agent"`
	Quality string   `json:"quality"`
}

var directHost = regexp.MustCompile(`^cpats[0-9]+\.115\.com$`)

func directPart(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.User == nil && directHost.MatchString(u.Host)
}

// 每次请求重新签发，播放器刷新时仍传入首次选中的实际档位。
func (d *Drive) Direct(ctx context.Context, f DriveFile, quality string) (DirectPlaylist, error) {
	return d.DirectTrack(ctx, f, quality, "")
}

func (d *Drive) DirectTrack(ctx context.Context, f DriveFile, quality, track string) (DirectPlaylist, error) {
	var out DirectPlaylist
	if !f.Valid() || !validPlaybackStream(quality, track) {
		return out, errMedia
	}
	err := d.session(ctx, f.Account, func(s *Session, _ string) error {
		p, err := loadPlaylist(ctx, s, f, quality, track, true)
		if err != nil {
			return err
		}
		if len(p.Parts) == 0 {
			// 多轨主清单没有直连分片。旧客户端校验后会自动改用项目的 HLS 入口。
			out = DirectPlaylist{Text: p.Text, Parts: []string{}, Quality: p.quality}
			return nil
		}
		if !strings.Contains(p.Text, "#EXT-X-ENDLIST") {
			return mediaFailure("直连清单缺少结束标记")
		}
		for _, part := range p.Parts {
			if !directPart(part) {
				return mediaFailure("分片地址不支持直连")
			}
		}
		var ua string
		if s.Evaluate(ctx, "navigator.userAgent", &ua) != nil || ua == "" || strings.ContainsAny(ua, "\r\n") {
			return mediaFailure("无法取得直连所需的浏览器标识")
		}
		out = DirectPlaylist{Text: p.Text, Parts: p.Parts, Agent: ua, Quality: p.quality}
		return nil
	})
	return out, err
}
