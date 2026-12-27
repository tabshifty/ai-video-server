package tvskip

import (
	"math/bits"
	"slices"
)

type match struct {
	from, to                                   int // 当前集窗口内的采样格，左闭右开
	audio, visual, hits, motion, change, clear int
	offset                                     int // 对应位置在参考集窗口内的相对偏移
	videoPair, conflict                        bool
}

func (m match) span() int  { return m.to - m.from }
func (m match) score() int { return m.hits + min(m.visual, m.audio) }

// 自动跳过要求音画在同一位置同时获得支持。只有独立音轨的情况
// 可以通过更长的匹配和更多同季样本提升置信度，但不自动跳过回放。
func (m match) strong() bool {
	n := m.span()
	if m.videoPair {
		return !m.conflict && m.visual*100 >= n*78 && m.audio*100 >= n*75 && m.motion >= 4 && m.change >= 4
	}
	return n >= 45_000/stepMS && m.audio*100 >= n*92 && m.clear*100 >= n*79 && m.change >= n/5
}

// 片头常由发行标识、短暂无声黑场和主题曲组成。仅在双方同步留白时
// 容许越过更长的间隔，且空白本身不增加匹配分。
func blank(a, b []feature, video bool) bool {
	for i, p := range a {
		q := b[i]
		if p.sound != 0 || q.sound != 0 || (video && (p.image != 0 || q.image != 0)) {
			return false
		}
	}
	return true
}

// 音乐可能在新镜头中继续播放，画面也可能重复配上新对白。
// 即便整体一致度很高，局部持续分歧时也只给出提示。
func conflicts(a, b []feature, m match) bool {
	var pictures, sounds int
	for i := m.from; i < m.to; i++ {
		p, q := a[i], b[i+m.offset]
		if p.image == 0 && q.image == 0 || pictureMatches(p, q) {
			pictures = 0
		} else {
			pictures++
		}
		if bits.OnesCount64(p.sound^q.sound) <= 17 {
			sounds = 0
		} else {
			sounds++
		}
		if pictures > 6 || sounds > 8 || pictures > 3 && (i == m.to-1 || i == m.from+3) {
			return true
		}
	}
	return false
}

func pictureMatches(p, q feature) bool {
	if p.image == 0 || q.image == 0 || bits.OnesCount64(p.image^q.image) > 12 || bits.OnesCount64(p.gradient^q.gradient) > 16 {
		return false
	}
	sum := 0
	for i := range p.light {
		sum += abs(int(p.light[i]) - int(q.light[i]))
	}
	return sum <= 17*len(p.light)
}

// 平移参考窗口，寻找保持同一时间差的最长连续内容。容许跳接和转场
// 造成的短暂漏检，不允许孤立的相同台标、静帧或静音构成证据。
func align(a, b []feature, video, recap bool) match {
	minLen := 20_000 / stepMS
	if recap {
		minLen = 5_000 / stepMS
	}
	var best match
	for d := -len(a) + minLen; d <= len(b)-minLen; d++ {
		var m match
		save := func() {
			n := m.span()
			if n < minLen || m.hits*100 < n*68 || m.score() <= best.score() {
				return
			}
			sound := m.audio*100 >= n*62 && m.change >= 4
			picture := m.visual*100 >= n*68 && m.motion >= 3
			if !sound && !picture {
				return
			}
			if recap && video && !picture {
				return
			}
			if recap && !sound && n < 8_000/stepMS {
				return
			}
			best = m
		}
		for i, last := max(0, -d), min(len(a), len(b)-d); i < last; i++ {
			p, q := a[i], b[i+d]
			dist := bits.OnesCount64(p.sound ^ q.sound)
			snd := dist <= 13 && p.sound != 0 && q.sound != 0
			img := video && pictureMatches(p, q)
			if !snd && !img {
				continue
			}
			gap := i - m.to
			if m.hits == 0 || gap > 7 && (gap > 4000/stepMS || !blank(a[m.to:i], b[m.to+d:i+d], video)) {
				save()
				m = match{from: i, offset: d, videoPair: video}
			}
			if snd {
				m.audio++
				if dist <= 9 {
					m.clear++
				}
				if i > m.from && bits.OnesCount64(p.sound^a[i-1].sound) >= 10 {
					m.change++
				}
			}
			if img {
				m.visual++
				if i > m.from && bits.OnesCount64(p.image^a[i-1].image) >= 7 {
					m.motion++
				}
			}
			m.hits++
			m.to = i + 1
		}
		save()
	}
	if best.videoPair {
		best.conflict = conflicts(a, b, best)
	}
	return best
}

// 片尾可能复用片头曲，也可能在片尾后播放下集预告，这些部分都不是上集正片。
func beforeCredits(tail []feature, credits match) []feature {
	if credits.span() > 0 {
		return tail[:credits.from+credits.offset]
	}
	return tail
}

// Detect 比较同季其他集的首尾。previous 必须是同季紧邻上一集，缺集时传 nil。
func Detect(current Fingerprint, peers []Fingerprint, previous *Fingerprint) []Segment {
	if !current.usable() {
		return nil
	}
	head, tail := current.decode(current.Head), current.decode(current.Tail)
	seen := []Fingerprint{current}
	var intros, outros []match
	var prior []feature
	for _, other := range peers {
		if !other.usable() || slices.ContainsFunc(seen, other.same) {
			continue
		}
		seen = append(seen, other)
		video := current.Visual && other.Visual
		peerTail := other.decode(other.Tail)
		outro := align(tail, peerTail, video, false)
		intros = append(intros, align(head, other.decode(other.Head), video, false))
		outros = append(outros, outro)
		if previous != nil && other.same(*previous) {
			prior = beforeCredits(peerTail, outro)
		}
	}
	var segments []Segment
	intro, ok := consensus(Intro, intros, 0, current.DurationMS, len(head))
	if ok {
		segments = append(segments, intro)
	}
	credits, ok := consensus(Credits, outros, current.TailMS, current.DurationMS, len(tail))
	if ok {
		segments = append(segments, credits)
	}
	if previous != nil && previous.usable() && !current.same(*previous) {
		video := current.Visual && previous.Visual
		if prior == nil {
			prevTail := previous.decode(previous.Tail)
			prior = beforeCredits(prevTail, align(tail, prevTail, video, false))
		}
		m := align(head, prior, video, true)
		if recap, ok := recapSegment(m, intro, len(head), previous.DurationMS-previous.TailMS); ok {
			segments = append(segments, recap)
		}
	}
	slices.SortFunc(segments, func(a, b Segment) int { return int(a.StartMS - b.StartMS) })
	return segments
}

func recapSegment(m match, intro Segment, steps int, prevTailMS int64) (Segment, bool) {
	begin, end := int64(m.from*stepMS), int64(m.to*stepMS)
	// 没有识别出上集片尾时，单凭上集最后几秒的音乐不能认定为回放。
	atEnd := int64((m.to+m.offset)*stepMS) >= prevTailMS-2000
	if m.span() == 0 || atEnd && !m.videoPair || end > intro.StartMS && begin < intro.EndMS {
		return Segment{}, false
	}
	afterIntro := intro.EndMS > 0 && begin >= intro.EndMS && begin <= intro.EndMS+3000
	auto := !atEnd && m.videoPair && m.strong() && m.span() >= 10_000/stepMS &&
		(begin <= 2000 || afterIntro) && m.to < steps-1
	return Segment{Recap, begin, end - 600, auto}, true
}

// 每个参考集只投一次票，取边界一致的多数区间。提前结束片头、延后
// 进入片尾，给正片留余量。如果片尾之后还有内容，只能手动跳到区间结束。
func consensus(kind string, votes []match, offset, duration int64, steps int) (Segment, bool) {
	var group []match
	best := 0
	for _, m := range votes {
		if m.span() == 0 {
			continue
		}
		var agreed []match
		weight := 0
		for _, v := range votes {
			if v.span() > 0 && abs(v.from-m.from) <= 15 && abs(v.to-m.to) <= 15 {
				agreed = append(agreed, v)
				weight += v.score()
			}
		}
		if len(agreed) > len(group) || len(agreed) == len(group) && weight > best {
			group = agreed
			best = weight
		}
	}
	if len(group) == 0 {
		return Segment{}, false
	}
	start, stop := 0, steps
	dual, single := 0, 0
	disagree := false
	for _, m := range group {
		start = max(start, m.from)
		stop = min(stop, m.to)
		if m.strong() {
			if m.videoPair {
				dual++
			} else {
				single++
			}
		} else if m.videoPair {
			disagree = true
		}
	}
	begin, end := offset+int64(start*stepMS), offset+int64(stop*stepMS)
	// 同时有可比较的画面但意见相左时，不能只靠独立音轨的票数升级。
	certain := dual >= 2 || dual+single >= 3 && !disagree
	auto := certain && (dual+single)*2 > len(votes)
	if kind == Intro {
		auto = auto && stop < steps-1 && (dual >= 2 || begin <= 2000)
		if begin <= stepMS {
			begin = 0
		}
		end -= 600
	} else {
		auto = auto && start > 1 && stop >= steps-1 && abs(duration-end) <= 1200
		begin += 800
		if auto {
			end = duration
		} else {
			end = min(end-600, duration-2200)
		}
	}
	return Segment{kind, begin, end, auto}, end > begin
}
