package ffmpeg

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

// VerifyDisplayTimeline 仅处理索引帧数不等的争议成片。返回 0 表示证据不足。
// 同步读取两条正片流，遇到错位立即结束，不在内存中保存整片时间戳。
func VerifyDisplayTimeline(ctx context.Context, input, dst string, src, out VideoProbe) (int64, error) {
	if src.VideoFrames <= 0 || out.VideoFrames <= 0 || math.Abs(src.VideoStart-out.VideoStart) > 0.002 {
		return 0, nil
	}
	probeCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var streams [2]displayTimeline
	var cmds [2]*exec.Cmd
	for i, path := range []string{input, dst} {
		cmd := exec.CommandContext(probeCtx, "ffprobe", "-v", "error", "-threads", "2", "-select_streams", "V:0",
			"-show_entries", "packet=flags:frame=best_effort_timestamp_time:frame_side_data=:packet_side_data=",
			"-of", "compact=p=1:nk=1", path)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return 0, err
		}
		// ffprobe 在解码报错后仍可能成功退出，错误行也必须参与判定。
		cmd.Stderr = cmd.Stdout
		if err := cmd.Start(); err != nil {
			return 0, err
		}
		cmds[i] = cmd
		defer func() {
			if cmd.ProcessState == nil {
				cancel()
				_ = cmd.Wait()
			}
		}()
		streams[i].lines = bufio.NewScanner(stdout)
	}
	a, b := &streams[0], &streams[1]
	for {
		x, moreA := a.next()
		y, moreB := b.next()
		if a.damage != nil {
			return 0, fmt.Errorf("%w，%w，请换用完整原件重新上传", ErrSourceDamage, a.damage)
		}
		if b.damage != nil {
			return 0, fmt.Errorf("成片%w", b.damage)
		}
		// 复核命令失败不能当成一个确定的帧数差，须保留队列的重试机会。
		for i := range streams {
			if streams[i].eof {
				if err := cmds[i].Wait(); err != nil {
					return 0, err
				}
			}
		}
		if (!moreA && !a.eof) || (!moreB && !b.eof) {
			return 0, errors.New("正片解码报错或时间轴记录无效")
		}
		if moreA != moreB || math.Abs(x-y) > 0.002 {
			return 0, ctx.Err()
		}
		if !moreA {
			break
		}
	}
	if !a.complete(src.VideoFrames) || !b.complete(out.VideoFrames) {
		return 0, ctx.Err()
	}
	return a.frames, nil
}

type displayTimeline struct {
	lines                    *bufio.Scanner
	packets, visible, frames int64
	first, last              float64
	eof                      bool
	damage                   error
}

func (d *displayTimeline) next() (float64, bool) {
	for d.lines.Scan() {
		kind, field, ok := strings.Cut(strings.TrimRight(d.lines.Text(), "|"), "|")
		if !ok {
			// 解码器可能先报告切片异常，随后才报告损坏的帧头。只补读有限记录
			// 用于诊断，遇到首条异常后绝不能再按正常时间轴放行。
			for i := 0; i < 16; i++ {
				if storageDiagnostic(d.lines.Text()) != "" {
					d.damage = nil
					break
				}
				if d.damage == nil {
					d.damage = mediaDamage(d.lines.Text())
				}
				if i == 15 || !d.lines.Scan() {
					break
				}
			}
			return 0, false
		}
		switch kind {
		case "packet":
			// 不同版本的 ffprobe 可能省略第三位。拒绝损坏标记及未知组合。
			switch field {
			case "K__", "___", "K_", "__":
				d.visible++
			case "KD_", "_D_", "KD", "_D":
			default:
				return 0, false
			}
			d.packets++
		case "frame":
			pts, err := strconv.ParseFloat(field, 64)
			if err != nil || math.IsNaN(pts) || math.IsInf(pts, 0) || d.frames > 0 && pts <= d.last {
				return 0, false
			}
			if d.frames == 0 {
				d.first = pts
			}
			d.last = pts
			d.frames++
			return pts - d.first, true
		default:
			return 0, false
		}
	}
	d.eof = d.lines.Err() == nil
	return 0, false
}

func (d *displayTimeline) complete(indexed int64) bool {
	return d.eof && d.packets == indexed && d.frames > 0 && d.frames == d.visible
}
