package tvskip

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"math/bits"
	"slices"
)

// Fingerprint 是单集摘要。每 200 毫秒存储 8 字节音频特征和可选的 24 字节画面特征。
type Fingerprint struct {
	Version    int    `json:"version"`
	DurationMS int64  `json:"duration_ms"`
	TailMS     int64  `json:"tail_ms"`
	Visual     bool   `json:"visual"`
	Head       []byte `json:"head"`
	Tail       []byte `json:"tail"`
}

const (
	version  = 1
	stepMS   = 200
	pcmSize  = 11025 * stepMS / 1000 * 2
	graySize = 80 * 48
	minSteps = 10 * 1000 / stepMS
	maxSteps = 360 * 1000 / stepMS
)

func (f Fingerprint) stride() int {
	if f.Visual {
		return 32
	}
	return 8
}

type feature struct {
	sound, image, gradient uint64
	light                  [8]byte
}

// Build 消费按播放时间戳对齐的两个窗口。全流程以毫秒为单位，不用帧数估算片长。
func Build(head, tail Sample, durationMS int64) (Fingerprint, error) {
	f := Fingerprint{Version: version, DurationMS: durationMS, TailMS: tail.OffsetMS, Visual: len(head.Gray) > 0}
	if head.OffsetMS != 0 || f.Visual != (len(tail.Gray) > 0) || !f.valid(len(head.PCM)/pcmSize, len(tail.PCM)/pcmSize) {
		return Fingerprint{}, errors.New("分集时长或首尾窗口异常")
	}
	for _, s := range []Sample{head, tail} {
		if len(s.PCM)%2 != 0 || len(s.Gray)%graySize != 0 || (f.Visual && abs(len(s.Gray)/graySize-len(s.PCM)/pcmSize) > 10) {
			return Fingerprint{}, errors.New("音画采样不完整或不同步")
		}
	}
	f.Head = f.encode(head)
	f.Tail = f.encode(tail)
	return f, nil
}

func (f Fingerprint) valid(h, t int) bool {
	return f.Version == version && f.DurationMS >= 720_000 && f.DurationMS <= 86_400_000 &&
		h >= minSteps && h <= maxSteps && t >= minSteps && t <= maxSteps &&
		f.TailMS >= int64(h*stepMS) && f.TailMS < f.DurationMS &&
		abs(f.DurationMS-f.TailMS-int64(t*stepMS)) <= 2000
}

func (f Fingerprint) usable() bool {
	size := f.stride()
	return len(f.Head)%size == 0 && len(f.Tail)%size == 0 && f.valid(len(f.Head)/size, len(f.Tail)/size)
}

func (f Fingerprint) same(g Fingerprint) bool {
	return f.Visual == g.Visual && bytes.Equal(f.Head, g.Head) && bytes.Equal(f.Tail, g.Tail)
}

func abs[T int | int64](n T) T {
	if n < 0 {
		return -n
	}
	return n
}

// 固定字节序便于跨机器复用，避免把音频、解码画面或临时地址写入库。
func (f Fingerprint) encode(s Sample) []byte {
	size := f.stride()
	out := make([]byte, len(s.PCM)/pcmSize*size)
	var prev, curr, next, last [33]float64
	next = spectrum(s.PCM, 0)
	for i := 0; i < len(out)/size; i++ {
		dst := out[i*size:]
		prev, curr, next = curr, next, spectrum(s.PCM, i+1)
		// 相邻格做三角平滑，减少分片时间轴偏移对谱峰的影响。
		var bands [33]float64
		for j := range bands {
			bands[j] = prev[j] + 2*curr[j] + next[j]
		}
		binary.LittleEndian.PutUint64(dst, audioHash(&bands, &last))
		last = bands
		if (i+1)*graySize <= len(s.Gray) {
			v := pictureHash(s.Gray[i*graySize:][:graySize])
			binary.LittleEndian.PutUint64(dst[8:], v.image)
			binary.LittleEndian.PutUint64(dst[16:], v.gradient)
			copy(dst[24:32], v.light[:])
		}
	}
	return out
}

func (f Fingerprint) decode(data []byte) []feature {
	size := f.stride()
	out := make([]feature, len(data)/size)
	for i := range out {
		p := data[i*size:]
		out[i].sound = binary.LittleEndian.Uint64(p)
		if f.Visual {
			out[i].image = binary.LittleEndian.Uint64(p[8:])
			out[i].gradient = binary.LittleEndian.Uint64(p[16:])
			copy(out[i].light[:], p[24:32])
		}
	}
	return out
}

// 采样率 11025 Hz。一个时间格内均匀取 12 个加 Hann 窗的短时频谱，合并为
// 33 个频带。记录相邻带强弱和局部谱形的变化，忽略响度与静音。
const (
	fftBits = 9
	fftSize = 1 << fftBits
)

var hann [fftSize]float64
var twiddle [fftSize / 2]complex128
var edges [34]int
var cosX [8][36]float64
var cosY [8][18]float64

func init() {
	for i := range hann {
		hann[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/(fftSize-1))
	}
	for i := range twiddle {
		s, c := math.Sincos(-2 * math.Pi * float64(i) / fftSize)
		twiddle[i] = complex(c, s)
	}
	edges[0] = 3
	for i := 1; i < len(edges); i++ {
		edges[i] = max(edges[i-1]+1, int(math.Round(3*math.Pow(74, float64(i)/33))))
	}
	for k := range cosX {
		for x := range cosX[k] {
			cosX[k][x] = math.Cos(math.Pi * (float64(x) + .5) * float64(k) / 36)
		}
		for y := range cosY[k] {
			cosY[k][y] = math.Cos(math.Pi * (float64(y) + .5) * float64(k) / 18)
		}
	}
}

func spectrum(data []byte, step int) [33]float64 {
	var bands [33]float64
	if step >= len(data)/pcmSize {
		return bands
	}
	const count = 12
	for w := 0; w < count; w++ {
		start := step*pcmSize/2 + (w*2+1)*pcmSize/(4*count) - fftSize/2
		start = max(0, min(start, len(data)/2-fftSize))
		src := data[2*start:]
		var x [fftSize]complex128
		for i := range x {
			v := int16(binary.LittleEndian.Uint16(src[2*i:]))
			x[bits.Reverse16(uint16(i))>>(16-fftBits)] = complex(float64(v)*hann[i], 0)
		}
		for n := 1; n < fftSize; n *= 2 {
			for j := 0; j < fftSize; j += 2 * n {
				for k := 0; k < n; k++ {
					u, v := x[j+k], twiddle[k*(fftSize/2/n)]*x[j+k+n]
					x[j+k], x[j+k+n] = u+v, u-v
				}
			}
		}
		for i := range bands {
			for _, z := range x[edges[i]:edges[i+1]] {
				bands[i] += real(z)*real(z) + imag(z)*imag(z)
			}
		}
	}
	var peak float64
	for i := range bands {
		bands[i] /= float64(edges[i+1] - edges[i])
		peak = max(peak, bands[i])
	}
	if peak < 1e6 {
		return [33]float64{}
	}
	// 窄带长音中很弱的旁瓣和量化噪声会制造虚假的频谱变化。
	for i, v := range bands {
		if v < peak*1e-5 {
			bands[i] = 0
		}
	}
	return bands
}

func audioHash(bands, last *[33]float64) uint64 {
	var h uint64
	for i := 0; i < 32; i++ {
		if bands[i] > bands[i+1] {
			h |= 1 << i
		}
		if bands[i]*last[i+1] > bands[i+1]*last[i] {
			h |= 1 << (32 + i)
		}
	}
	return h
}

// 去掉台标、字幕常见的画面边缘区域。DCT 的低频符号刻画整体构图，
// 水平亮度梯度和分区亮度用于剔除构图相似但并非同一镜头的画面。
func pictureHash(data []byte) feature {
	var f feature
	var block [2][4]int
	var tmp [18][8]float64
	var grad [8][9]int
	for y := 0; y < 18; y++ {
		for x := 0; x < 36; x++ {
			p := (2*y+5)*80 + 2*x + 4
			v := int(data[p]) + int(data[p+1]) + int(data[p+80]) + int(data[p+81])
			block[y/9][x/9] += v
			if y > 0 && y <= 16 {
				grad[(y-1)/2][x/4] += v
			}
			for k := 0; k < 8; k++ {
				tmp[y][k] += float64(v) * cosX[k][x]
			}
		}
	}
	var lo, hi = 255, 0
	for i := range f.light {
		v := block[i/4][i%4] / 324
		f.light[i] = byte(v)
		lo, hi = min(lo, v), max(hi, v)
	}
	if hi-lo < 9 {
		return feature{}
	}
	var coeff [64]float64
	for y := range tmp {
		for k := range cosY {
			for x := range tmp[y] {
				coeff[k*8+x] += tmp[y][x] * cosY[k][y]
			}
		}
	}
	sorted := coeff
	slices.Sort(sorted[1:])
	for i := 1; i < 64; i++ {
		if coeff[i] > sorted[32] {
			f.image |= 1 << i
		}
	}
	for i := 0; i < 64; i++ {
		if grad[i/8][i%8] < grad[i/8][i%8+1] {
			f.gradient |= 1 << i
		}
	}
	return f
}
