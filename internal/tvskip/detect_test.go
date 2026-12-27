package tvskip

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"math/rand"
	"testing"
)

const duration = 1_800_000

// 每个测试格使用独立的带限噪声和动态色块，没有依赖真实媒体。
func sample(seed int64, n int, tail bool) Sample {
	r := rand.New(rand.NewSource(seed))
	s := Sample{PCM: make([]byte, n*5*pcmSize), Gray: make([]byte, n*5*graySize)}
	if tail {
		s.OffsetMS = duration - int64(n*1000)
	}
	for i := 0; i < n*5; i++ {
		stride := 1 + r.Intn(16)
		for j := 0; j < pcmSize/2; j += stride {
			v := uint16(r.Intn(65536))
			for k := j; k < min(j+stride, pcmSize/2); k++ {
				binary.LittleEndian.PutUint16(s.PCM[(i*pcmSize/2+k)*2:], v)
			}
		}
		for j := 0; j < 60; j++ {
			v := byte(r.Intn(256))
			for y := 0; y < 8; y++ {
				for x := 0; x < 8; x++ {
					s.Gray[i*graySize+(j/10*8+y)*80+j%10*8+x] = v
				}
			}
		}
	}
	return s
}

func insert(dst Sample, at int, src Sample) {
	copy(dst.PCM[at*5*pcmSize:], src.PCM)
	copy(dst.Gray[at*5*graySize:], src.Gray)
}

func build(t testing.TB, h, r Sample) Fingerprint {
	t.Helper()
	f, err := Build(h, r, duration)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestEpisodeDetection(t *testing.T) {
	intro, credits, recap := sample(1, 40, false), sample(2, 56, false), sample(3, 15, false)
	ep := func(n int64, prelude int, withRecap bool, extra int) Fingerprint {
		h, r := sample(n, 100, false), sample(100+n, 110, true)
		insert(h, prelude, intro)
		insert(r, 54-extra, credits)
		if withRecap {
			insert(h, prelude+40, recap)
		} else {
			insert(r, 30, recap)
		}
		return build(t, h, r)
	}
	a, b, c := ep(7, 0, false, 0), ep(8, 10, false, 0), ep(9, 20, true, 0)
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var f Fingerprint
	if err = json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	got := Detect(f, []Fingerprint{a, b}, &b)
	if len(got) != 3 {
		t.Fatalf("应有片头、上集回放、片尾，得到 %+v", got)
	}
	for i, want := range []Segment{{Intro, 20000, 60000, true}, {Recap, 60000, 75000, true}, {Credits, duration - 56000, duration, true}} {
		v := got[i]
		if v.Kind != want.Kind || v.Automatic != want.Automatic || v.StartMS < want.StartMS || v.StartMS > want.StartMS+1500 || v.EndMS > want.EndMS || v.EndMS < want.EndMS-1500 {
			t.Errorf("期望 %+v 的保守边界，得到 %+v", want, v)
		}
	}
	// 没有上一集时不得拿同季其他集填补空位。片尾后有新内容时不得提前切集。
	d := ep(10, 10, true, 8)
	got = Detect(d, []Fingerprint{a, b}, nil)
	if len(got) != 2 || got[1].Kind != Credits || got[1].EndMS > duration-8000 || got[1].Automatic {
		t.Errorf("跨缺集或误跳彩蛋 %+v", got)
	}
}

func TestOnlyOneSignalAgrees(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		sameAudio, sameVideo bool
		n                    int
		prompt               bool
	}{
		{"配乐变了但镜头连续一致", false, true, 17, true},
		{"相同音乐但画面不同", true, false, 17, false},
		{"一秒镜头重用", false, true, 1, false},
		{"六秒镜头重用但音频不同", false, true, 6, false},
		{"对白和画面都相同但太短", true, true, 6, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, r := sample(9, 40, false), sample(10, 40, true)
			common := sample(11, tc.n, false)
			insert(r, 5, common)
			if !tc.sameAudio {
				common.PCM = nil
			}
			if !tc.sameVideo {
				common.Gray = nil
			}
			insert(h, 0, common)
			p := build(t, sample(12, 40, false), r)
			f := build(t, h, sample(13, 40, true))
			got := Detect(f, nil, &p)
			if tc.prompt && (len(got) != 1 || got[0].Kind != Recap || got[0].Automatic) || !tc.prompt && len(got) != 0 {
				t.Fatal(got)
			}
		})
	}
}

func TestBadOrStaticSample(t *testing.T) {
	h, r := sample(1, 15, false), sample(2, 15, true)
	for _, v := range []Sample{
		{}, {PCM: h.PCM}, {PCM: h.PCM[1:], Gray: h.Gray},
		{PCM: h.PCM, Gray: h.Gray[1:]}, {PCM: h.PCM, Gray: h.Gray[11*graySize:]},
		{PCM: h.PCM, Gray: h.Gray, OffsetMS: -1},
	} {
		if _, err := Build(v, r, duration); err == nil {
			t.Error("未拒绝异常输入")
		}
	}
	if _, err := Build(h, r, 90_000); err == nil {
		t.Error("未拒绝短片")
	}
	drift := r
	drift.Gray = drift.Gray[5*graySize:]
	drift.OffsetMS += 1000
	if _, err := Build(h, drift, duration); err != nil {
		t.Error("尾部解码相差一秒应容许", err)
	}
	clear(h.Gray)
	clear(r.Gray)
	clear(h.PCM)
	clear(r.PCM)
	f := build(t, h, r)
	if g := Detect(f, []Fingerprint{f, f, Fingerprint{}}, &f); len(g) != 0 {
		t.Fatal(g)
	}
}

func TestSteadyToneDoesNotCountAsChangingAudio(t *testing.T) {
	for _, frequency := range []float64{147.3, 438, 2049.3} {
		s := Sample{PCM: make([]byte, 60*5*pcmSize)}
		for i := 0; i < len(s.PCM)/2; i++ {
			v := int16(12000 * math.Sin(2*math.Pi*float64(i)*frequency/11025))
			binary.LittleEndian.PutUint16(s.PCM[i*2:], uint16(v))
		}
		var f Fingerprint
		a := f.decode(f.encode(s))
		if m := align(a, a, false, false); m.span() != 0 {
			t.Errorf("持续的 %.1f Hz 测试信号误判为动态片段 %+v", frequency, m)
		}
	}
}

func TestIndependentAudioNeedsConsensus(t *testing.T) {
	head, tail := sample(19, 60, false), sample(21, 70, false)
	makeAudio := func(i int64) Fingerprint {
		h, r := sample(i, 90, false), sample(i+1, 90, true)
		insert(h, 0, head)
		insert(r, 20, tail)
		h.Gray, r.Gray = nil, nil
		return build(t, h, r)
	}
	cur := makeAudio(100)
	peers := []Fingerprint{makeAudio(101), makeAudio(102), makeAudio(103)}
	got := Detect(cur, peers, nil)
	if len(got) != 2 || !got[0].Automatic || !got[1].Automatic {
		t.Fatal(got)
	}
	for _, s := range Detect(cur, peers[:1], nil) {
		if s.Automatic {
			t.Fatal(s)
		}
	}
}

func TestSilentGapAndDifferentScenes(t *testing.T) {
	shared := sample(88, 60, false)
	gap := Sample{PCM: make([]byte, 15*pcmSize), Gray: make([]byte, 15*graySize)}
	makeEpisode := func(seed int64, scene int) Fingerprint {
		h := sample(seed, 75, false)
		insert(h, 0, shared)
		insert(h, 6, gap)
		if scene != 0 {
			// 片头音乐仍在播放，画面已经进入本集正片。
			different := sample(seed+100, 5, false)
			different.PCM = nil
			insert(h, scene, different)
		}
		return build(t, h, sample(seed+200, 15, true))
	}
	peers := []Fingerprint{makeEpisode(1, 0), makeEpisode(2, 0)}
	for _, at := range []int{0, 25, 55} {
		got := Detect(makeEpisode(3, at), peers, nil)
		if len(got) != 1 || got[0].Kind != Intro || got[0].StartMS != 0 {
			t.Errorf("未识别完整片头 %d %+v", at, got)
			continue
		}
		if at == 0 && (!got[0].Automatic || got[0].EndMS < 59_000) {
			t.Errorf("无声黑场隔开的共同片头识别不全 %+v", got)
		}
		if at != 0 && got[0].Automatic && got[0].EndMS > int64(at)*1000 {
			t.Errorf("自动区间跨过了本集新画面 %d %+v", at, got)
		}
	}
}

func TestOneSignalOnlyNeverHidesNewContent(t *testing.T) {
	story := sample(20, 45, false)
	makeEpisode := func(seed int64, sameImage bool) Fingerprint {
		h := sample(seed, 60, false)
		common := story
		if sameImage {
			common.PCM = nil
		} else {
			common.Gray = nil
		}
		insert(h, 0, common)
		return build(t, h, sample(seed+123, 15, true))
	}
	for _, same := range []bool{true, false} {
		v := Detect(makeEpisode(1, same), []Fingerprint{makeEpisode(2, same), makeEpisode(3, same), makeEpisode(4, same)}, nil)
		for _, s := range v {
			if s.Automatic {
				t.Errorf("音画不一致时自动跳过 %+v", s)
			}
		}
	}
}

func TestAudioOnlyRecapAndOffsets(t *testing.T) {
	shared, repeat := sample(77, 70, false), sample(78, 16, false)
	makeEpisode := func(seed int64, shift int, previous bool) Fingerprint {
		h, r := sample(seed, 105, false), sample(seed+200, 50, true)
		copy(h.PCM[2*(11025*shift/1000):], shared.PCM)
		if previous {
			insert(r, 20, repeat)
		} else {
			insert(h, 71, repeat)
		}
		h.Gray, r.Gray = nil, nil
		return build(t, h, r)
	}
	f, p := makeEpisode(1, 0, false), makeEpisode(2, 10, true)
	peers := []Fingerprint{p, makeEpisode(3, 47, true), makeEpisode(4, 90, true), makeEpisode(5, 112, true)}
	v := Detect(f, peers, &p)
	if len(v) != 2 || v[0].Kind != Intro || v[0].EndMS < 68000 || v[0].EndMS > 70000 || v[1].Kind != Recap || v[1].Automatic {
		t.Errorf("未识别错位音轨或自动跳过了回放 %+v", v)
	}
}

func TestVotesNeedIndependentEvidence(t *testing.T) {
	theme := sample(8, 60, false)
	episode := func(seed int64, visual bool) Fingerprint {
		h, r := sample(seed, 75, false), sample(seed+100, 15, true)
		insert(h, 0, theme)
		if !visual {
			h.Gray, r.Gray = nil, nil
		}
		return build(t, h, r)
	}
	current := episode(1, true)
	other := episode(2, true)
	contradiction := sample(3, 75, false)
	copy(contradiction.PCM, theme.PCM)
	audio := []Fingerprint{episode(4, false), episode(5, false), episode(6, false)}
	for _, peers := range [][]Fingerprint{
		{other, other, other},
		append(audio, build(t, contradiction, sample(3, 15, true))),
		{audio[0], audio[1]},
	} {
		v := Detect(current, peers, nil)
		if len(v) != 1 || v[0].Automatic {
			t.Errorf("票数不足或有画面分歧，误自动跳过 %+v", v)
		}
	}
	if len(current.Head) != 4*len(audio[0].Head) {
		t.Error("独立音轨不应存储空白图像特征")
	}
	if v := Detect(current, []Fingerprint{current}, nil); len(v) != 0 {
		t.Errorf("同一集重复绑定 %+v", v)
	}
}

func TestClippedCreditsAndReuseOfCreditsInOpening(t *testing.T) {
	common := sample(19, 40, false)
	episode := func(seed int64) Fingerprint {
		h, r := sample(seed, 70, false), sample(seed+20, 60, true)
		insert(r, 20, common)
		return build(t, h, r)
	}
	peers := []Fingerprint{episode(1), episode(2)}
	h, r := sample(3, 70, false), sample(23, 60, true)
	insert(h, 0, common)
	insert(r, 20, common)
	v := Detect(build(t, h, r), peers, &peers[0])
	if len(v) != 1 || v[0].Kind != Credits || !v[0].Automatic {
		t.Errorf("本集开场与上集片尾相同，不应当标记为回放 %+v", v)
	}
	r = common
	r.OffsetMS = duration - 40_000
	v = Detect(build(t, sample(4, 70, false), r), peers, nil)
	if len(v) != 1 || v[0].Kind != Credits || v[0].Automatic || v[0].EndMS >= duration-2000 {
		t.Errorf("片尾左边界被窗口截断，不能自动跳过或触发下一集 %+v", v)
	}
}

func TestInvalidStoredFingerprint(t *testing.T) {
	valid := build(t, sample(1, 20, false), sample(2, 20, true))
	for _, d := range []Fingerprint{
		{},
		{Version: version, DurationMS: duration, Head: valid.Head, TailMS: valid.TailMS, Tail: valid.Tail[:7], Visual: true},
		{DurationMS: duration, Head: valid.Head, TailMS: valid.TailMS, Tail: valid.Tail, Visual: true},
	} {
		if d.usable() || len(Detect(d, []Fingerprint{valid}, &valid)) != 0 || len(Detect(valid, []Fingerprint{d}, &d)) != 0 {
			t.Error("损坏或版本不匹配的摘要产生了匹配")
		}
	}
}

func TestRecapMustBeDistinctFromPreviewAndCommonMusic(t *testing.T) {
	playback, opening, credits := sample(1, 15, false), sample(2, 25, false), sample(3, 30, false)
	episode := func(seed int64, repeatedStart, repeatedTail int, audioOnly bool, includeCredits bool) Fingerprint {
		h, r := sample(seed, 100, false), sample(seed+1000, 90, true)
		insert(h, 55, opening)
		if includeCredits {
			insert(r, 30, credits)
		}
		if repeatedStart >= 0 {
			insert(h, repeatedStart, playback)
		}
		if repeatedTail >= 0 {
			insert(r, repeatedTail, playback)
		}
		if audioOnly {
			h.Gray, r.Gray = nil, nil
		}
		return build(t, h, r)
	}
	before := episode(101, -1, 10, false, true)
	another := episode(102, -1, -1, false, true)
	middle := episode(103, 18, -1, false, true)
	v := Detect(middle, []Fingerprint{before, another}, &before)
	for _, s := range v {
		if s.Kind == Recap && s.Automatic {
			t.Errorf("片头前的正片中插重复画面时不应自动跳过 %+v", s)
		}
	}
	preview := episode(104, -1, 70, false, true)
	next := episode(105, 0, -1, false, true)
	v = Detect(next, []Fingerprint{preview, another}, &preview)
	for _, s := range v {
		if s.Kind == Recap {
			t.Errorf("上集片尾后的预告被当作回放 %+v", s)
		}
	}
	audio := episode(106, -1, 75, true, false)
	music := episode(107, 0, -1, true, false)
	if v = Detect(music, nil, &audio); len(v) > 0 {
		t.Errorf("片尾的同一首歌被当作回放 %+v", v)
	}
}

func TestSilentStillAndDifferentDialogue(t *testing.T) {
	shared := sample(5, 60, false)
	episode := func(seed int64, changeDialogue, still bool) Fingerprint {
		h, r := sample(seed, 70, false), sample(seed+100, 20, true)
		insert(h, 0, shared)
		if changeDialogue {
			// 仅在中间插入五秒其他对白，保留原有背景声和全部画面。
			voice := sample(222, 5, false)
			for i := 0; i < len(voice.PCM); i += 2 {
				dst := h.PCM[125*pcmSize+i:]
				bg := int16(binary.LittleEndian.Uint16(dst))
				line := int16(binary.LittleEndian.Uint16(voice.PCM[i:]))
				binary.LittleEndian.PutUint16(dst, uint16(line/2+bg/4))
			}
		}
		if still {
			clear(h.PCM)
			for i := graySize; i < len(h.Gray); i += graySize {
				copy(h.Gray[i:], h.Gray[:graySize])
			}
		}
		return build(t, h, r)
	}
	for _, still := range []bool{true, false} {
		peers := []Fingerprint{episode(1, false, still), episode(2, false, still)}
		v := Detect(episode(3, true, still), peers, nil)
		for _, s := range v {
			if still || s.Automatic && s.EndMS > 25000 {
				t.Errorf("静止画面或附加对白仍产生了不安全的标记 %+v", s)
			}
		}
	}
}

func BenchmarkBuild(b *testing.B) {
	h, r := sample(11, 300, false), sample(12, 300, true)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		build(b, h, r)
	}
}

func BenchmarkDetect(b *testing.B) {
	common := sample(11, 100, false)
	makeEpisode := func(seed int64) Fingerprint {
		h, r := sample(seed, 300, false), sample(seed+100, 300, true)
		insert(h, 0, common)
		insert(r, 200, common)
		return build(b, h, r)
	}
	f := makeEpisode(1)
	peers := []Fingerprint{makeEpisode(2), makeEpisode(3), makeEpisode(4), makeEpisode(5)}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if v := Detect(f, peers, &peers[0]); len(v) != 2 {
			b.Fatal(v)
		}
	}
}
