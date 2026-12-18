package cloud

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os/exec"
	"time"
)

// 部分 115 分片的 AAC 帧头标注 44100 Hz，但每 1024 个样本在
// MPEG-TS 时间轴上只占 1920 个 90 kHz 时钟刻度（48000 Hz）。
// 仅接受完整、单音轨、连续且全段符合这种偏差的分片。
type audioClock struct {
	start  int64
	frames int64
}

// 每个 PES 从完整 ADTS 帧开始，拒绝跨 PES 的帧和非双声道 AAC-LC。
func (c *audioClock) addPES(pes []byte) bool {
	if len(pes) < 14 || int(binary.BigEndian.Uint16(pes[4:]))+6 != len(pes) || pes[7]&0x80 == 0 || pes[8] < 5 {
		return false
	}
	p := pes[9:14]
	if p[0]&1 == 0 || p[2]&1 == 0 || p[4]&1 == 0 {
		return false
	}
	pts := int64(p[0]>>1&7)<<30 | int64(p[1])<<22 | int64(p[2]>>1)<<15 | int64(p[3])<<7 | int64(p[4]>>1)
	if c.frames == 0 {
		c.start = pts
	}
	// 允许封装抖动，拒绝时间戳跳变和片内采样率变化。
	if delta := pts - c.start - c.frames*1920; delta < -1800 || delta > 1800 {
		return false
	}
	offset := 9 + int(pes[8])
	if offset >= len(pes) {
		return false
	}
	for b := pes[offset:]; len(b) > 0; {
		if len(b) < 7 || b[0] != 0xff || b[1]&0xf7 != 0xf1 || b[6]&3 != 0 {
			return false
		}
		profile, rate, channels := b[2]>>6, (b[2]>>2)&15, (b[2]&1)<<2|b[3]>>6
		if profile != 1 || rate != 4 || channels != 2 {
			return false
		}
		size := int(b[3]&3)<<11 | int(b[4])<<3 | int(b[5]>>5)
		if size < 7 || size > len(b) {
			return false
		}
		c.frames++
		b = b[size:]
	}
	return true
}

func mismatchedAudioClock(ts []byte) (audioClock, bool) {
	var c audioClock
	var pes []byte
	pid := -1
	var last byte

	if len(ts)%188 != 0 {
		return c, false
	}
	for len(ts) > 0 {
		pkt := ts[:188]
		ts = ts[188:]
		if pkt[0] != 0x47 || pkt[1]&0x80 != 0 {
			return c, false
		}
		if pkt[3]&0x10 == 0 {
			continue
		}
		offset := 4
		if pkt[3]&0x20 != 0 {
			offset += 1 + int(pkt[4])
		}
		if offset >= 188 {
			return c, false
		}
		data := pkt[offset:]
		id := int(binary.BigEndian.Uint16(pkt[1:]) & 0x1fff)
		if pkt[1]&0x40 != 0 {
			if len(data) < 4 || data[0] != 0 || data[1] != 0 || data[2] != 1 || data[3]&0xe0 != 0xc0 {
				if pid == id {
					return c, false
				}
				continue
			}
			if pid == -1 {
				pid = id
			} else if pid != id {
				return c, false
			}
			if len(pes) > 0 {
				if !c.addPES(pes) {
					return c, false
				}
				pes = pes[:0]
			}
		}
		if id != pid {
			continue
		}
		if pkt[3]&0xc0 != 0 || len(pes)+len(data) > 65535+6 {
			return c, false
		}
		if (len(pes) > 0 || c.frames > 0) && pkt[3]&15 != (last+1)&15 {
			return c, false
		}
		last = pkt[3] & 15
		pes = append(pes, data...)
	}
	// 最后一组的 PTS 只能验证它之前的样本，至少观察约三秒。
	if c.frames < 140 || !c.addPES(pes) {
		return c, false
	}
	return c, true
}

// 对齐到同一条 44100 Hz AAC 帧网格，避免每个分片都多出一帧编码延迟或尾部填充。
// 视频直接复制，保留原始时间戳。异常或超时退回原片，播放不依赖修正成功。
func correctAudioClock(ctx context.Context, ts []byte) []byte {
	c, ok := mismatchedAudioClock(ts)
	if !ok {
		return ts
	}
	grid := func(ticks int64) int64 { return (ticks*44100 + 90000*512) / (90000 * 1024) * 1024 }
	start := grid(c.start)
	samples := grid(c.start+c.frames*1920) - start
	filter := fmt.Sprintf("asetrate=48000,aresample=44100,apad=whole_len=%d,atrim=end_sample=%d,asetpts=%d+N", samples, samples, start)
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-xerror", "-copyts", "-protocol_whitelist", "pipe", "-f", "mpegts", "-i", "pipe:0",
		"-map", "0:v:0", "-map", "0:a:0", "-c:v", "copy", "-af", filter, "-c:a", "aac", "-b:a", "160k", "-bsf:a", `noise=drop=eq(n\,0)`,
		"-mpegts_copyts", "1", "-muxdelay", "0", "-avoid_negative_ts", "disabled", "-f", "mpegts", "pipe:1")
	cmd.Stdin = bytes.NewReader(ts)
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return ts
	}
	const limit = 16 << 20
	data, err := io.ReadAll(io.LimitReader(out, limit+1))
	out.Close()
	if cmd.Wait() != nil || err != nil || len(data) > limit || len(data) < 188 || len(data)%188 != 0 || data[0] != 0x47 {
		return ts
	}
	return data
}
