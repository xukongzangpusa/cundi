// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package record

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"time"

	"github.com/bluenviron/mediacommon/v2/pkg/formats/fmp4"
)

// partInterval is how often a fragment (moof+mdat) is flushed to the file, so a
// crash or an interrupted recording still leaves playable fragments behind and
// the file never buffers an unbounded amount in memory.
//
// partInterval 是 fragment（moof+mdat）写入文件的间隔：中断或崩溃后仍留下可播
// 的片段，文件也不会在内存里无界缓冲。
const partInterval = time.Second

// segmentDuration is how long one file holds before the recorder starts the
// next: an hour, as the operator asked. A file is self-contained — init, then
// fragments — so one that is interrupted is complete and playable as it is.
//
// segmentDuration 是一个文件的时长上限：一小时。每个文件自包含——init 加若干
// fragment——因此中断的文件完整、可播。
const segmentDuration = time.Hour

// trackState accumulates one track's samples for the current fragment and
// tracks the timestamps that turn gaps into sample durations.
type trackState struct {
	initTrack *fmp4InitTrack
	// held is the samples of the current fragment with the relative DTS each
	// carries (relative to the track's origin, which is the first sample's
	// own DTS, so the file's timeline starts at zero).
	// held 是当前 fragment 的样本及其相对 DTS（相对轨道起点，即首样本自身的
	// DTS，因此文件时间线从零开始）。
	held []heldSample
	// origin is the DTS the file's timeline begins at: every sample's DTS is
	// rebased against it, so the file plays from zero however late the stream
	// was when the recording started.
	// origin 是文件时间线的起点 DTS：每样样本的 DTS 按它重定基，录像开始得多
	// 晚文件都从 0 播。
	origin int64
	// lastDTS is the most recent sample's DTS in the track's timescale.
	lastDTS int64
	// seen reports the first sample has arrived, the one that set origin.
	seen bool
	// written is how much media the track has written to the file so far, in
	// its timescale — the sum of the sample durations actually written, not the
	// difference between two timestamps, so a clock that jumps or a variable
	// frame rate cannot stretch or shrink the hour a file holds.
	// written 是轨道已写入文件的媒体量（时标制）——已写样本时长之和，不是两个
	// 时间戳的差，跳变的时钟或可变帧率都无法因此拉长或缩短一个文件的一小时。
	written int64
}

// heldSample is one sample of the fragment in hand plus its DTS relative to
// the track's origin.
//
// heldSample 是手中 fragment 的一个样本及其相对轨道起点的 DTS。
type heldSample struct {
	sample *fmp4.Sample
	rel    int64
}

// segmentWriter writes one fMP4 file: the initialization block once, then one
// fragment per partInterval. It is not safe for concurrent use; the recorder's
// goroutine owns it.
type segmentWriter struct {
	file  *os.File
	bw    *bufio.Writer
	init  *fmp4.Init
	video *trackState
	audio *trackState
	// partSeq numbers the fragments from 1.
	partSeq uint32
	// lastDur is the duration the last sample of a fragment carries when no
	// successor has fixed it: the track's own latest real gap, never a made-up
	// frame period, so a variable frame rate stream does not play at the wrong
	// speed. Zero stays zero only for the first sample of the first fragment,
	// which every player treats as one frame of nothing before the keyframe
	// arrives — the fragment that follows holds the real gaps.
	//
	// lastDur 是 fragment 末样本在没有后继者定时长时携带的时长：轨道自己最近的
	// 真实间隔，绝非编造的帧周期——可变帧率流不会以错误速度播放。
	lastDurV uint32
	lastDurA uint32
}

// openSegment creates one recording file with the given tracks and writes its
// initialization block. Either track may be nil for a stream that has only the
// other kind.
//
// openSegment 创建一个录像文件并写入初始化块。两轨都可为 nil（只有另一轨的流）。
func openSegment(path string, video, audio *fmp4InitTrack) (*segmentWriter, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	sw := &segmentWriter{
		file:    f,
		bw:      bufio.NewWriterSize(f, 256*1024),
		partSeq: 1, // fMP4 sequence numbers start at one
	}
	tracks := []*fmp4.InitTrack{}
	if video != nil {
		tracks = append(tracks, &fmp4.InitTrack{ID: video.ID, TimeScale: video.TimeScale, Codec: video.Codec})
		sw.video = &trackState{initTrack: video}
	}
	if audio != nil {
		tracks = append(tracks, &fmp4.InitTrack{ID: audio.ID, TimeScale: audio.TimeScale, Codec: audio.Codec})
		sw.audio = &trackState{initTrack: audio}
	}
	sw.init = &fmp4.Init{Tracks: tracks}
	if err := sw.init.Marshal(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("record: write init segment failed: %w", err)
	}
	return sw, nil
}

// addSample appends one sample to its track. The PREVIOUS sample's duration
// becomes the real gap between the two timestamps — a sample's MP4 duration is
// how long it stays on screen, which its successor announces. The first sample
// anchors the track's timeline at zero. A DTS that would move the track
// backwards (a seek backwards in a local file) drops the sample instead of
// writing a broken fragment.
//
// addSample 把样本追加到其轨道。前一样本的时长取两时间戳的真实间隔——样本的
// MP4 时长是它在屏上停留多久，这由它的后继者宣布。首样本把轨道时间线锚在零。
// DTS 回退（本地文件后退 seek）直接丢弃该样本，不写坏 fragment。
func (sw *segmentWriter) addSample(kind trackKind, s *fmp4.Sample, dts int64) bool {
	t := sw.track(kind)
	if t == nil {
		return false
	}
	if t.seen && dts < t.lastDTS {
		return false
	}
	if t.seen {
		if dur := dts - t.lastDTS; dur > 0 {
			// A sample duration is a 32-bit field: a long gap (a paused stream,
			// a seek in the source) must clamp at the maximum rather than wrap
			// into a tiny duration that would break the fragment's timing.
			u32 := sampleDuration(dur)
			// A flushPart between two samples empties held: the previous
			// sample already lives in the file and its duration was sealed
			// there, so there is nothing left to patch. The gap still has to
			// update lastDur, which seals the fragment's final sample.
			// 两次样本之间的 flushPart 会清空 held：前一样本已落盘、时长已
			// 定，无处可改。但间隔仍要更新 lastDur，供分片末样本定时长。
			if len(t.held) > 0 {
				prev := t.held[len(t.held)-1].sample
				if prev.Duration == 0 {
					prev.Duration = u32
				}
			}
			if t == sw.video {
				sw.lastDurV = u32
			} else {
				sw.lastDurA = u32
			}
		}
	} else {
		t.seen = true
		t.origin = dts
	}
	// The sample is stored relative to the track's origin: the file's timeline
	// starts at the first sample, so a recording that joined a stream minutes
	// in still plays from zero instead of from the stream's clock.
	// 样本按轨道起点存储：文件时间线从首样本开始，中途加入录像的流也从 0 播，
	// 而不是从流的时钟播起。
	t.held = append(t.held, heldSample{sample: s, rel: dts - t.origin})
	// A sample's duration is not known until its successor arrives, and the
	// fragment's last one not until flushPart. Count every duration exactly
	// once there, never here where s.Duration is still zero.
	t.lastDTS = dts
	return true
}

// sampleDuration converts a positive timestamp gap in track ticks into the
// 32-bit MP4 sample duration, clamping at the field's maximum instead of
// truncating the high bits.
//
// sampleDuration 把轨道时标下的正时间戳间隔换算成 32 位 MP4 样本时长；超过字段
// 上限就钳到最大值，而不是截断高位。
func sampleDuration(dur int64) uint32 {
	if dur <= 0 {
		return 0
	}
	if dur > math.MaxUint32 {
		return math.MaxUint32
	}
	return uint32(dur)
}

// track returns the state of one kind, or nil when the stream has no such
// track.
func (sw *segmentWriter) track(kind trackKind) *trackState {
	switch kind {
	case trackVideo:
		return sw.video
	default:
		return sw.audio
	}
}

// videoSeen reports whether the video track has any sample in hand: the file
// starts at the first keyframe, so until one arrives the P-frames are dropped.
//
// videoSeen 报告视频轨是否已有样本：文件从首个关键帧起步，关键帧到之前 P 帧
// 全部丢弃。
func (sw *segmentWriter) videoSeen() bool {
	return sw.video != nil && sw.video.seen
}

// seekBuffer is a WriteSeeker over an in-memory buffer: fMP4 fragments are
// marshalled with seeks (the trun data offsets are patched once the mdat size
// is known), so they are built here first and handed to the file whole. The
// buffer really overwrites on a seek-back, which is what the patch step needs.
//
// seekBuffer 是内存缓冲上的 WriteSeeker：fMP4 fragment 的写入带 seek（trun
// 数据偏移在 mdat 尺寸确定后回填），先在此构建，再整块交给文件。缓冲在回跳后
// 是真正覆盖写——回填步骤正需要如此。
type seekBuffer struct {
	buf []byte
	pos int
}

func (s *seekBuffer) Write(p []byte) (int, error) {
	end := s.pos + len(p)
	if end > len(s.buf) {
		if end > cap(s.buf) {
			grown := make([]byte, end, 2*end)
			copy(grown, s.buf)
			s.buf = grown
		}
		s.buf = s.buf[:end]
	}
	copy(s.buf[s.pos:], p)
	s.pos = end
	return len(p), nil
}

func (s *seekBuffer) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		s.pos = int(offset)
	case io.SeekCurrent:
		s.pos += int(offset)
	case io.SeekEnd:
		s.pos = len(s.buf) + int(offset)
	}
	if s.pos < 0 {
		s.pos = 0
	}
	return int64(s.pos), nil
}

// flushPart writes the accumulated samples as one fragment. The last sample of
// each track carries the track's own latest real gap: a fabricated frame period
// would play a variable frame rate stream at the wrong speed, and the gap the
// next packet would have reported is reconstructed from the timestamps the
// track already saw.
//
// flushPart 把累积的样本写成一个 fragment。每轨末样本携带该轨自己最近的真实
// 间隔：编造的帧周期会让可变帧率流以错误速度播放；下一包本可给出的间隔，从
// 轨道已见过的时间戳重建出来。
func (sw *segmentWriter) flushPart() error {
	v, a := sw.video, sw.audio
	if v != nil && len(v.held) > 0 && v.held[len(v.held)-1].sample.Duration == 0 {
		v.held[len(v.held)-1].sample.Duration = sw.lastDurV
	}
	if a != nil && len(a.held) > 0 && a.held[len(a.held)-1].sample.Duration == 0 {
		a.held[len(a.held)-1].sample.Duration = sw.lastDurA
	}
	// Every sample's duration is final now: the successors set the middle
	// ones in addSample, the fragment's last one above. Summing here counts
	// each once, which is what the one-hour rotation is measured against.
	if v != nil {
		for _, h := range v.held {
			v.written += int64(h.sample.Duration)
		}
	}
	if a != nil {
		for _, h := range a.held {
			a.written += int64(h.sample.Duration)
		}
	}
	if (v == nil || len(v.held) == 0) && (a == nil || len(a.held) == 0) {
		return nil
	}
	part := fmp4.Part{SequenceNumber: sw.partSeq}
	if v != nil && len(v.held) > 0 {
		samples := make([]*fmp4.Sample, len(v.held))
		for i, h := range v.held {
			samples[i] = h.sample
		}
		part.Tracks = append(part.Tracks, &fmp4.PartTrack{
			ID:       v.initTrack.ID,
			BaseTime: uint64(v.held[0].rel),
			Samples:  samples,
		})
	}
	if a != nil && len(a.held) > 0 {
		samples := make([]*fmp4.Sample, len(a.held))
		for i, h := range a.held {
			samples[i] = h.sample
		}
		part.Tracks = append(part.Tracks, &fmp4.PartTrack{
			ID:       a.initTrack.ID,
			BaseTime: uint64(a.held[0].rel),
			Samples:  samples,
		})
	}
	sb := &seekBuffer{}
	if err := part.Marshal(sb); err != nil {
		return fmt.Errorf("record: write fragment failed: %w", err)
	}
	if _, err := sw.bw.Write(sb.buf); err != nil {
		return fmt.Errorf("record: write fragment failed: %w", err)
	}
	sw.partSeq++
	if v != nil {
		v.held = nil
	}
	if a != nil {
		a.held = nil
	}
	return nil
}

// expired reports whether the file has an hour of media written, so the
// recorder can close it and start the next one. ANY track reaching the limit
// rotates: a stream that declares a video track but keeps sending only audio
// must still rotate on the audio clock, instead of growing forever while the
// preferred video track stays at zero. Each track's limit uses its own
// timescale.
//
// expired 报告文件是否已写满一小时媒体，录像器据此关文件开新文件。任一轨到达
// 上限即轮换：声明了视频轨却只持续送音频的流必须按音频时钟轮换，而不能因为优先
// 看的视频轨停在零就无限增长。每轨按各自时标制算上限。
func (sw *segmentWriter) expired() bool {
	for _, t := range []*trackState{sw.video, sw.audio} {
		if t == nil {
			continue
		}
		limit := int64(segmentDuration) * int64(t.initTrack.TimeScale) / int64(time.Second)
		if t.written >= limit {
			return true
		}
	}
	return false
}

// close flushes the last fragment and closes the file. A fragment is a
// complete unit, so an interrupted recording still leaves a playable file.
//
// close 冲掉最后一个 fragment 并关文件。fragment 是完整单元，中断的录像仍留
// 下可播文件。
func (sw *segmentWriter) close() error {
	// Every step must run even when an earlier one fails: an unclosed file
	// leaks a handle, and an unflushed buffer loses the fragments already
	// marshalled. Keep the first error, which is the one worth reporting.
	err := sw.flushPart()
	if ferr := sw.bw.Flush(); err == nil {
		err = ferr
	}
	if cerr := sw.file.Close(); err == nil {
		err = cerr
	}
	return err
}
