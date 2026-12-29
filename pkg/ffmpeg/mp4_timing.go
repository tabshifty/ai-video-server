package ffmpeg

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// MP4VideoTimescale 是时间基未知或刻度过高时的安全值，也是 MPEG-TS 的常用刻度。
const MP4VideoTimescale = "90000"

type mp4Track struct {
	ID       string `json:"id"`
	TimeBase string `json:"time_base"`
}

// VideoTimeBase 返回所选正片流的原始时间基，用于保留可变帧率与分数帧率的精度。
func (p VideoProbe) VideoTimeBase() string { return p.videoTrack.TimeBase }

// 只调整封装刻度。MOV 写入器把超出 int32 的 DTS 间隔修正成 1。
// 微秒及更粗的时间基可容纳至少 35 分钟的单次停顿，保留其整数倍刻度，
// 否则 60000/1001 等帧率在 90 kHz 下会交替舍入，改变部分文件的平均帧率。
func outputTimescale(timeBase string) string {
	n, d, ok := strings.Cut(timeBase, "/")
	num, err := strconv.ParseUint(n, 10, 32)
	if !ok || err != nil || num == 0 {
		return MP4VideoTimescale
	}
	scale, err := strconv.ParseUint(d, 10, 32)
	if err != nil || scale == 0 || scale > 1_000_000 {
		return MP4VideoTimescale
	}
	// 按 MOV 的常规倍增规则提升低刻度，避免丢失原有整刻度位置。
	for scale < 10000 {
		scale *= 2
	}
	return strconv.FormatUint(scale, 10)
}

// 只查 ffprobe 选中的正片轨。用真实轨道 ID 避开前置音轨、封面和其他视频流。
func (t mp4Track) checkTiming(ctx context.Context, path, format string) error {
	if !strings.Contains(format, "mp4") {
		return nil
	}
	denominator, unit := strings.CutPrefix(t.TimeBase, "1/")
	scale, err := strconv.ParseUint(denominator, 10, 32)
	// 仅当一个刻度不超过 0.1 毫秒才检查。低刻度视频的正常帧长可能就是 1。
	if !unit || err != nil || scale < 10000 {
		return nil
	}
	id, err := strconv.ParseUint(t.ID, 0, 32)
	if err != nil || id == 0 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	return checkMP4Track(ctx, io.NewSectionReader(f, 0, info.Size()), uint32(id))
}

func checkMP4Track(ctx context.Context, file *io.SectionReader, id uint32) error {
	moov, err := mp4Child(ctx, file, "moov")
	if moov == nil || err != nil {
		return err
	}
	for {
		track, err := mp4Child(ctx, moov, "trak")
		if err != nil || track == nil {
			return err
		}
		tkhd, err := mp4Child(ctx, io.NewSectionReader(track, 0, track.Size()), "tkhd")
		if err != nil {
			return err
		}
		if tkhd == nil || tkhd.Size() < 16 {
			continue
		}
		var header [24]byte
		if _, err = io.ReadFull(tkhd, header[:16]); err != nil {
			return err
		}
		offset := 12
		if header[0] == 1 {
			if _, err = io.ReadFull(tkhd, header[16:]); err != nil {
				return err
			}
			offset = 20
		}
		if header[0] > 1 || binary.BigEndian.Uint32(header[offset:]) != id {
			continue
		}
		for _, tag := range []string{"mdia", "minf", "stbl", "stts"} {
			track, err = mp4Child(ctx, track, tag)
			if err != nil || track == nil {
				return err
			}
		}
		return checkSampleDeltas(ctx, track)
	}
}

// 从父盒当前游标起按边界查找，只读头部并跳过媒体区。未提供常规索引的分片文件沿用原有校验。
func mp4Child(ctx context.Context, parent *io.SectionReader, tag string) (*io.SectionReader, error) {
	var h [8]byte
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(parent, h[:]); err != nil {
			if err == io.EOF {
				return nil, nil
			}
			return nil, err
		}
		kind := string(h[4:])
		size, header := uint64(binary.BigEndian.Uint32(h[:4])), uint64(8)
		if size == 1 {
			if _, err := io.ReadFull(parent, h[:]); err != nil {
				return nil, err
			}
			size, header = binary.BigEndian.Uint64(h[:]), 16
		}
		pos, err := parent.Seek(0, io.SeekCurrent)
		if err != nil {
			return nil, err
		}
		if size == 0 {
			size = uint64(parent.Size()-pos) + header
		}
		if size < header || size-header > uint64(parent.Size()-pos) {
			return nil, nil
		}
		length := int64(size - header)
		if _, err = parent.Seek(length, io.SeekCurrent); err != nil {
			return nil, err
		}
		if kind == tag {
			return io.NewSectionReader(parent, pos, length), nil
		}
	}
}

// stts 已按相同间隔合并。只认连续的极短间隔，单次舍入、正常长停顿和低刻度视频不据此判坏。
func checkSampleDeltas(ctx context.Context, table *io.SectionReader) error {
	var pair [8]byte
	if _, err := io.ReadFull(table, pair[:]); err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(pair[4:])
	if pair[0] != 0 || int64(n)*8 != table.Size()-8 {
		return nil
	}
	r := bufio.NewReaderSize(table, min(32<<10, int(n)*8))
	var run uint64
	for i := uint32(0); i < n; i++ {
		if i%4096 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		if _, err := io.ReadFull(r, pair[:]); err != nil {
			return err
		}
		if binary.BigEndian.Uint32(pair[4:]) != 1 {
			run = 0
			continue
		}
		run += uint64(binary.BigEndian.Uint32(pair[:4]))
		if run >= 8 {
			return fmt.Errorf("%w，视频时间轴异常，连续 %d 个帧间隔仅为一个刻度，已保留输入", ErrInvalidMediaData, run)
		}
	}
	return nil
}
