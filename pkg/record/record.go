// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package record

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/asticode/go-astiav"

	"github.com/bluenviron/mediacommon/v2/pkg/formats/fmp4"

	"github.com/xukongzangpusa/cundi/pkg/crash"
)

// queueSize bounds how many packets the writer may lag behind the decode loop:
// 600 packets, several seconds of backlog at typical rates. A full queue means
// the disk cannot keep up; rather than freeze playback or silently write a
// broken timeline, the recorder cuts a new file at the gap and drops a
// non-key frame there. See enqueue for the exact policy.
//
// queueSize 限制写入器落后解码循环多少包：600 包，常见码率下数秒积压。队列满
// 意味着磁盘跟不上；录像器在缺口处切新文件、优先丢非关键帧，既不冻结播放也不
// 悄悄写坏时间线。具体策略见 enqueue。
const queueSize = 600

// Recorder saves one cell's stream to fMP4 files. It implements
// PacketSink: the decode loop feeds it packet clones, its own goroutine
// writes them, so playback never waits on disk. One file per hour; a parameter
// change (or a reconnect with new parameters) closes the current file and
// opens the next, so an interrupted recording is always a set of complete
// files.
//
// Recorder 把一个 cell 的流存成 fMP4 文件。它实现 PacketSink：解码循环
// 喂它包克隆，它自己的 goroutine 写入，播放因此从不等磁盘。一小时一个文件；
// 参数变化（或重连后参数不同）关闭当前文件开下一个，中断的录像总是一组完整
// 文件。
type Recorder struct {
	root   string
	folder string

	// qMu guards the queue and the stop handshake. The queue is a slice rather
	// than a bare channel so an under-pressure drop can skip a parameter report
	// and keep it in place: dropping it would write later packets with the old
	// parameters. The writer's final drain and every enqueue share qMu, so a
	// packet can never slip into the queue after the writer has drained it.
	// qMu 保护队列与停止握手。用切片而非裸 channel，是为了背压丢包时能跳过
	// 参数报告、把它留在原位：丢了它，后续包就会用旧参数写。写入器的最终排空
	// 与每次入队共用 qMu，因此包不可能在写入器排空后溜进队列。
	qMu      sync.Mutex
	queue    []recEvent
	stopping bool
	notify   chan struct{} // buffered 1: wakes the writer when the queue grows
	done     chan struct{} // closed by finish, after finalErr is set
	doneOnce sync.Once
	finalErr error

	mu      sync.Mutex
	w       *segmentWriter
	videoP  *trackParams
	audioP  *trackParams
	videoTB astiav.Rational
	audioTB astiav.Rational
	sig     string // fingerprint of the parameters the current tracks were built from
	// videoInit/audioInit are the declared tracks, cached across files; nil
	// until the parameters allow declaring them.
	videoInit *fmp4.InitTrack
	audioInit *audioTrack
	// audioDead marks an audio track that cannot be declared (AAC without its
	// configuration): recording continues video-only.
	audioDead bool
	seq       int    // file sequence number
	flacNum   uint64 // FLAC sample counter, monotonic across files
	werr      error  // first write error; stops the recorder
	lastFile  string // the most recent file written, for the operator's toast
	// fileHook, when set, is called with each new segment path when a file is
	// opened or rotated. It must be fast and must not call back into Recorder:
	// the GUI uses it to post a sidecar-subtitle update to the main thread.
	fileHook func(string)

	dropped atomic.Int64
}

// audioTrack carries an audio track's declaration plus what the sample writer
// needs beyond it: the FLAC rate, channels and depth for the codecs stored as
// FLAC verbatim frames.
type audioTrack struct {
	init      *fmp4.InitTrack
	flacRate  uint32
	flacCh    uint8
	flacDepth uint8
	alaw      bool
}

// recEvent is one queued item for the writer: a video or audio packet, or a
// parameter report. All three ride the one queue so the writer sees them in
// stream order — a parameter change reaches the writer before the packets the
// new parameters describe. cut marks the first event after a backpressure
// gap: the writer closes the current file before it, so the gap becomes a
// clean file boundary and the next file starts at its own first keyframe.
//
// recEvent 是写入器队列的一项：视频/音频包，或参数报告。三类同队 FIFO，写入器
// 按流产生顺序看到它们——参数变化先于新参数的包。cut 标记背压缺口后的第一个
// 事件：写入器在它之前关闭当前文件，缺口变成干净的文件边界，下一个文件从自身
// 首个关键帧起。
type recEvent struct {
	kind   eventKind
	pkt    *astiav.Packet
	params CodecParams
	cut    bool
}

type eventKind int

const (
	evVideo eventKind = iota
	evAudio
	evParams
)

// NewRecorder starts the writer goroutine for one recording. folder names the
// stream's directory under root.
//
// NewRecorder 为一段录像启动写入 goroutine。folder 是流在 root 下的目录名。
func NewRecorder(root, folder string) *Recorder {
	r := &Recorder{
		root:   root,
		folder: folder,
		queue:  make([]recEvent, 0, queueSize),
		notify: make(chan struct{}, 1),
		done:   make(chan struct{}),
	}
	go r.run()
	return r
}

// WriteVideo enqueues one video packet clone. Never blocks: a full queue drops
// the oldest event so the decode loop keeps its pace.
//
// WriteVideo 入队一个视频包克隆。从不阻塞：满队列丢最旧事件，解码循环保持节奏。
func (r *Recorder) WriteVideo(pkt *astiav.Packet) {
	r.enqueue(recEvent{kind: evVideo, pkt: pkt})
}

// WriteAudio enqueues one audio packet clone, the same way.
func (r *Recorder) WriteAudio(pkt *astiav.Packet) {
	r.enqueue(recEvent{kind: evAudio, pkt: pkt})
}

// freeEvent releases the CGO packet carried by an event, if any. Parameter
// reports carry no packet and need no release.
//
// freeEvent 释放事件携带的 CGO 包（若有）；参数报告不带包，无需释放。
func freeEvent(ev recEvent) {
	if ev.pkt != nil {
		ev.pkt.Free()
	}
}

// dropIndex chooses the queued event to sacrifice under backpressure, searching
// from the head so the oldest eligible packet is the one that goes. A non-key
// video frame is preferred: a key frame is the only clean start for the file
// that comes after the gap. Audio frames go next — losing one is a brief
// silence — and a key video frame only if nothing else is available. Parameter
// reports are excluded, and a cut marker on a candidate is preserved by
// enqueue, which transfers it to the following event. If a queue made only of
// parameter reports ever occurs, make room for the new event anyway by giving
// up the oldest report — a dropped report is a far smaller evil than
// deadlocking the writer.
//
// dropIndex 选出背压时要牺牲的队列项，从头搜索，因此优先丢最旧的合格包。非关键
// 视频帧优先：关键帧是缺口之后新文件唯一干净的起点。其次是音频帧（丢一帧只是
// 短暂静音），最后才是关键视频帧。参数报告不可丢；候选事件上的切标记由 enqueue
// 转移到后继项，因此也不会消失。若队列真的只剩参数报告，仍要让出新事件的位置——
// 丢一份报告远好过让写入器停摆。
func dropIndex(q []recEvent) int {
	for i := range q {
		if q[i].kind == evVideo && q[i].pkt != nil &&
			!q[i].pkt.Flags().Has(astiav.PacketFlagKey) {
			return i
		}
	}
	for i := range q {
		if q[i].kind == evAudio {
			return i
		}
	}
	for i := range q {
		if q[i].kind == evVideo {
			return i
		}
	}
	for i := range q {
		if q[i].kind == evParams {
			return i
		}
	}
	return 0
}

// enqueue hands one event to the writer. Backpressure means the disk cannot
// keep up: instead of letting the gap corrupt a file's timeline, it sacrifices
// one packet and marks the NEXT event with cut, so the writer closes the file
// at the gap. The following file starts at its own first keyframe — the
// existing "drop non-sync samples until a keyframe arrives" rule in
// handlePacket does that — and never inherits a broken reference chain.
//
// Parameter reports are never sacrificed: losing a report would mislabel every
// packet behind it. A cut marker on the dropped event is transferred to the
// event after it, so a gap always stays a clean file boundary. A packet is
// chosen in this order: the oldest non-key video frame, then an audio frame,
// then a key video frame —
// a key frame is the only place a new file can start cleanly, so it is the
// last thing thrown away.
//
// The queue and the stop flag share qMu, so nothing can be appended after the
// writer has begun its final drain — a packet can neither be leaked there nor
// freed twice.
//
// enqueue 把事件交给写入器。背压意味着磁盘跟不上：此时不任由缺口写坏文件时间线，
// 而是牺牲一个包，并给紧随其后的事件打 cut 标记，让写入器在缺口处关文件。新文件
// 从自身首个关键帧起——handlePacket 里"关键帧之前丢弃非同步样本"的既有规则负责
// 这一点——不会继承断掉的参考链。
//
// 参数报告永不牺牲：丢了报告会让后续所有包贴错参数；若被丢事件带切文件标记，
// 标记会转移给后继项，两段不连续的数据不会缝进同一文件。包的选择顺序：最旧的
// 非关键视频帧 → 音频帧 → 关键视频帧——关键帧是新文件唯一干净的起点，所以最后才丢。
//
// 队列与停止标志共用 qMu，因此写入器开始最终排空后不会再有事件入队——包既不会
// 泄漏在那里，也不会被释放两次。
func (r *Recorder) enqueue(ev recEvent) {
	r.qMu.Lock()
	if r.stopping {
		r.qMu.Unlock()
		freeEvent(ev)
		return
	}
	if len(r.queue) >= queueSize {
		drop := dropIndex(r.queue)
		freeEvent(r.queue[drop])
		// Cut the file right after the gap. Marking the item that follows the
		// dropped packet — rather than the new arrival — keeps everything
		// still dependent on that packet out of the file that follows it.
		// If the gap was the last queued item, the new arrival carries the cut.
		// 在缺口之后立刻切文件。标记被丢包的后继项（而非新到包），让所有依赖
		// 被丢包的数据都不落进切后的文件；若缺口正是队尾，则由新到包携带标记。
		if drop+1 < len(r.queue) {
			r.queue[drop+1].cut = true
		} else {
			ev.cut = true
		}
		copy(r.queue[drop:], r.queue[drop+1:])
		r.queue = r.queue[:len(r.queue)-1]
		r.dropped.Add(1)
	}
	r.queue = append(r.queue, ev)
	r.qMu.Unlock()
	// Wake a writer waiting on an empty queue; the channel is a coalescing
	// signal, so a full one simply means it is already awake.
	// 唤醒在空队列上等待的写入器；channel 只作合并信号，已满即写入器已醒。
	select {
	case r.notify <- struct{}{}:
	default:
	}
}

// ParamsChanged enqueues one parameter report. The queue is FIFO, so a report
// the stream produced before a packet reaches the writer before that packet —
// the recorder never writes a packet with the parameters it replaced.
//
// ParamsChanged 入队一份参数报告。队列 FIFO，流先产生报告后产生包时，写入
// 器先见报告后见包——录像器绝不会用被替换的参数写那个包。
func (r *Recorder) ParamsChanged(p CodecParams) {
	r.enqueue(recEvent{kind: evParams, params: p})
}

// Close stops the writer after it has flushed everything queued, and reports
// the first error met along the way. It is safe to call more than once and
// EVERY call waits for the flush to finish, so a second caller never sees a
// nil error while the first is still writing. Because the stop flag and the
// queue share qMu, packets arriving after the stop are freed at the gate
// without touching the disk, and none is left stranded in the queue.
//
// Close 停止写入器并冲掉队列里的全部内容，报告沿途遇到的第一个错误。可多次
// 调用，每次都会等冲刷完成——后来的调用者不会在第一次还在写时收到 nil。停止
// 标志与队列共用 qMu，停止后到达的包在入口就被释放而不落盘，也不会滞留在队列。
func (r *Recorder) Close() error {
	r.qMu.Lock()
	r.stopping = true
	r.qMu.Unlock()
	// Wake the writer if it is sleeping on an empty queue.
	select {
	case r.notify <- struct{}{}:
	default:
	}
	<-r.done
	return r.finalErr
}

// Dropped reports how many packets the recorder discarded under backpressure.
func (r *Recorder) Dropped() int64 { return r.dropped.Load() }

// finish publishes the writer's result and wakes every Close caller exactly
// once, whether the writer ended normally or recovered from a panic.
//
// finish 发布写入器结果，无论正常结束还是 panic 恢复，都只唤醒所有 Close 调用者一次。
func (r *Recorder) finish(err error) {
	r.doneOnce.Do(func() {
		r.finalErr = err
		close(r.done)
	})
}

// run is the writer goroutine: events in, fMP4 out, one file per hour. It owns
// the queue: each pass takes one event under qMu, so an enqueue that arrives
// after the drain-found-empty cannot slip in unnoticed. When the queue is empty
// and stopping is set, the writer finalizes and returns; every later enqueue
// sees the same flag under the same mutex and frees its packet at the gate.
//
// run 是写入 goroutine：事件进，fMP4 出，一小时一个文件。它独占队列：每轮在 qMu
// 下取一个事件，因此排空判空之后到达的入队不会被漏掉。队列空且已置停止时，写入器
// 收尾返回；此后每次入队在同一把锁下看到同一标志，在入口就释放包。
func (r *Recorder) run() {
	// A panic in the writer would vanish with the process — there is no
	// console to print to — and hang Close on a done nobody answers. Logged
	// and handed back, the recording stops with the fragments already on
	// disk, which fMP4 leaves playable on their own.
	defer func() {
		if pv := recover(); pv != nil {
			crash.Note("record.writer", pv)
			r.finish(fmt.Errorf("record: %v", pv))
		}
	}()
	ticker := time.NewTicker(partInterval)
	defer ticker.Stop()
	for {
		r.qMu.Lock()
		if len(r.queue) > 0 {
			ev := r.queue[0]
			copy(r.queue, r.queue[1:])
			r.queue = r.queue[:len(r.queue)-1]
			r.qMu.Unlock()
			r.handleEvent(ev)
			continue
		}
		stopping := r.stopping
		r.qMu.Unlock()
		if stopping {
			r.finalize()
			r.finish(r.werr)
			return
		}
		select {
		case <-r.notify:
		case <-ticker.C:
			r.mu.Lock()
			if r.w != nil && r.werr == nil {
				if err := r.w.flushPart(); err != nil {
					r.failLocked(err)
				}
			}
			r.mu.Unlock()
		}
	}
}

// handleEvent routes one queued item to the writer: a packet becomes a sample,
// a parameter report rebuilds the tracks. A cut marker closes the file before
// the event that follows a backpressure gap, so the missing packets become a
// clean boundary rather than a stretched last frame in the middle of a file.
//
// handleEvent 把队列里的一项交给写入器：包转样本，参数报告重建轨道。cut 标记
// 在背压缺口的后继事件之前关文件，缺失的包因此变成干净的文件边界，而不是文件
// 中间被拉长的最后一帧。
func (r *Recorder) handleEvent(ev recEvent) {
	if ev.cut {
		r.handleRotate()
	}
	switch ev.kind {
	case evParams:
		r.handleParams(ev.params)
	default:
		r.handlePacket(ev)
	}
}

// handlePacket converts one packet to an fMP4 sample and writes it. When no
// file is open yet, the first packet of each kind also finishes its track's
// initialization: a stream whose extradata carries no parameter sets is
// recordable from its first keyframe.
//
// handlePacket 把一个包转成 fMP4 样本并写入。还没有文件时，每种轨道的首个包
// 同时完成其轨道的初始化：extradata 无参数集的流从首个关键帧起可录。
func (r *Recorder) handlePacket(p recEvent) {
	r.mu.Lock()
	if r.werr != nil {
		r.mu.Unlock()
		p.pkt.Free()
		return
	}
	kind := trackVideo
	if p.kind == evAudio {
		kind = trackAudio
	}
	if r.w == nil && !r.ensureTracks(p, kind) {
		// Tracks are not ready (parameters not yet reported, or the parameter
		// sets still missing): the packet cannot be written yet.
		// 轨道未就绪（参数未报告或参数集仍缺）：包暂时写不进去。
		r.mu.Unlock()
		p.pkt.Free()
		return
	}
	sample, dts, err := r.convert(p, kind)
	r.mu.Unlock()
	if err != nil {
		r.fail(err)
		p.pkt.Free()
		return
	}
	r.mu.Lock()
	if r.w != nil && r.werr == nil {
		if sample == nil {
			r.mu.Unlock()
			p.pkt.Free()
			return
		}
		// A file whose video track has no sample yet starts at the first
		// keyframe: earlier P-frames decode nothing (no reference pictures), so
		// they are dropped instead of writing a file that opens with garbage.
		// 视频轨还没有样本的文件从首个关键帧起步：更早的 P 帧解不出任何东西
		// （没有参考帧），丢弃而不是写一个开头就是花屏的文件。
		if kind == trackVideo && !r.w.videoSeen() && sample.IsNonSyncSample {
			r.mu.Unlock()
			p.pkt.Free()
			return
		}
		if r.w.addSample(kind, sample, dts) && r.w.expired() {
			r.rotateLocked()
		}
	}
	r.mu.Unlock()
	p.pkt.Free()
}

// ensureTracks declares whatever tracks the stream's parameters allow, then
// opens the first file. A video track whose parameter sets are missing from
// extradata waits for this video packet; the audio track needs only its
// parameters, so a stream that has both records them into the one file the
// first packet opens. A video track arriving after the file was opened
// audio-only rotates, so the stream's tracks never straddle two files.
//
// ensureTracks 声明流参数允许的所有轨道，再开第一个文件。extradata 缺参数集
// 的视频轨等本视频包；音频轨只要参数即可。两轨都有的流，首个包开的文件同时
// 录两轨。音频先行开文件后视频才到则轮换，两轨不跨两个文件。
func (r *Recorder) ensureTracks(p recEvent, kind trackKind) bool {
	if r.videoInit == nil && r.videoP != nil && kind == trackVideo {
		if vt, ok := r.buildVideoInit(p.pkt.Data()); ok {
			r.videoInit = vt
			// The file that an audio-first stream opened has no video track; the
			// arrival of one is a parameter change, so it rotates.
			// 音频先到的流开的文件没有视频轨；视频轨一到就是参数变化，轮换。
			if r.w != nil && r.w.video == nil {
				r.rotateLocked()
			}
		}
	}
	if r.audioInit == nil && !r.audioDead && r.audioP != nil {
		if at, err := r.audioP.initTrack(2, nil); err != nil {
			// An audio codec the recorder cannot declare (AAC without its
			// configuration): recording continues video-only rather than
			// failing.
			// 录像器声明不了的音频 codec（缺配置的 AAC）：录像继续，仅视频。
			r.audioDead = true
		} else {
			r.audioInit = &audioTrack{init: at}
			r.fillAudioTrack(r.audioInit)
		}
	}
	return r.tryOpenLocked()
}

// buildVideoInit declares the video track, using this packet's NALUs as the
// parameter-set fallback when extradata carried none.
//
// buildVideoInit 声明视频轨道；extradata 没有参数集时，用本包的 NALU 兜底。
func (r *Recorder) buildVideoInit(pktData []byte) (*fmp4.InitTrack, bool) {
	fallback := func() ([]byte, error) { return pktData, nil }
	vt, err := r.videoP.initTrack(1, fallback)
	if err != nil {
		return nil, false
	}
	return vt, true
}

// fillAudioTrack records the FLAC details a codec stored as verbatim frames
// needs; AAC and Opus pass their packets through untouched.
//
// fillAudioTrack 记录以 verbatim 帧存储的 codec 所需的 FLAC 细节；AAC 与 Opus
// 的包原样透传。
func (r *Recorder) fillAudioTrack(at *audioTrack) {
	switch r.audioP.codecID {
	case astiav.CodecIDPcmAlaw:
		at.alaw, at.flacDepth = true, 16
		at.flacRate, at.flacCh = audioRate(r.audioP), 1
	case astiav.CodecIDPcmMulaw:
		at.alaw, at.flacDepth = false, 16
		at.flacRate, at.flacCh = audioRate(r.audioP), 1
	case astiav.CodecIDPcmU8, astiav.CodecIDPcmS16Le, astiav.CodecIDPcmS16Be,
		astiav.CodecIDPcmS24Le, astiav.CodecIDPcmS24Be,
		astiav.CodecIDPcmS32Le, astiav.CodecIDPcmS32Be:
		at.flacDepth = pcmBitDepth(r.audioP.codecID)
		at.flacRate = audioRate(r.audioP)
		at.flacCh = uint8(r.audioP.channels)
	}
}

// audioRate resolves the track's sample rate, defaulting like the declaration
// does so both agree.
//
// audioRate 解析轨道采样率，与声明的默认值一致。
func audioRate(p *trackParams) uint32 {
	if p.sampleRate > 0 {
		return uint32(p.sampleRate)
	}
	return 8000
}

// tryOpenLocked opens the first file (or the next one after a rotation) with
// whatever tracks are declared. It reports whether a file is open.
//
// tryOpenLocked 用已声明的轨道开第一个（或轮换后的下一个）文件。报告文件是否
// 已开。
func (r *Recorder) tryOpenLocked() bool {
	if r.w != nil || (r.videoInit == nil && r.audioInit == nil) {
		return r.w != nil
	}
	r.seq++
	now := time.Now()
	name := fmt.Sprintf("%s-%09d-%03d.mp4",
		now.Format("20060102-150405"), now.Nanosecond(), r.seq)
	path := filepath.Join(r.root, r.folder, name)
	// The stream's folder is created on demand: a first recording for a stream
	// must not need the operator to have made the directory by hand.
	// 流的文件夹按需创建：流的首次录像不需要操作员先手工建目录。
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.failLocked(err)
		return false
	}
	var video *fmp4.InitTrack
	if r.videoInit != nil {
		video = r.videoInit
	}
	var audio *fmp4.InitTrack
	if r.audioInit != nil {
		audio = r.audioInit.init
	}
	sw, err := openSegment(path, video, audio)
	if err != nil {
		r.failLocked(err)
		return false
	}
	r.w = sw
	r.lastFile = path
	if hook := r.fileHook; hook != nil {
		hook(path)
	}
	return true
}

// SetFileHook installs a callback that runs on the writer goroutine whenever a
// recording segment is opened or rotated. It cannot block or call back into
// this Recorder.
func (r *Recorder) SetFileHook(fn func(string)) {
	r.mu.Lock()
	r.fileHook = fn
	last := r.lastFile
	r.mu.Unlock()
	if fn != nil && last != "" {
		fn(last)
	}
}

// LastFile is the most recent file the recorder wrote, or empty when it never
// opened one. Used for the operator's stop toast.
//
// LastFile 是录像器最近写入的文件，或空（从未开过文件）。用于停止时的提示。
func (r *Recorder) LastFile() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lastFile
}

// handleParams stores the reported parameters, rotates when they changed, and
// re-declares the tracks for the next file. A report with no video (or audio)
// drops that track entirely: notifyParams reports the whole stream, so the
// missing kind means the stream has none, not that the report was partial.
//
// handleParams 存储报告的参数，变化时轮换，并为下一个文件重新声明轨道。视频
// （或音频）缺席的报告把该轨整个去掉：notifyParams 报告整条流，缺席即没有，
// 而不是报告不完整。
func (r *Recorder) handleParams(up CodecParams) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.werr != nil {
		return
	}
	if sig := paramsSig(up); sig != r.sig {
		// The stream switched: close the current file (it is complete as it
		// stands) and rebuild the tracks for the next one.
		// 流换了：关闭当前文件（现况已完整），为下一个重建轨道。
		if r.w != nil {
			r.rotateLocked()
		}
		r.videoInit, r.audioInit, r.audioDead = nil, nil, false
		r.sig = sig
	}
	if up.Video == 0 {
		r.videoP, r.videoTB = nil, astiav.Rational{}
	} else {
		r.videoP = &trackParams{kind: trackVideo, codecID: up.Video, extra: up.VideoExtra}
		r.videoTB = up.VideoTimeBase
	}
	if up.Audio == 0 {
		r.audioP, r.audioTB = nil, astiav.Rational{}
	} else {
		r.audioP = &trackParams{
			kind:       trackAudio,
			codecID:    up.Audio,
			extra:      up.AudioExtra,
			channels:   up.AudioChannels,
			sampleRate: up.AudioRate,
		}
		r.audioTB = up.AudioTimeBase
	}
}

// handleRotate closes the file at a backpressure gap. The next video packet
// opens a new one, and handlePacket's "no sample until a keyframe" rule keeps
// the frames that depended on the dropped packet out of that new file.
//
// handleRotate 在背压缺口处关闭文件。下一个视频包开新文件，handlePacket 的
// "关键帧之前不写样本" 规则把依赖被丢包的帧挡在新文件之外。
func (r *Recorder) handleRotate() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.werr == nil && r.w != nil {
		r.rotateLocked()
	}
}

// rotateLocked closes the current file; the next packet opens the next one.
//
// rotateLocked 关闭当前文件；下一个包开下一个文件。
func (r *Recorder) rotateLocked() {
	if err := r.w.close(); err != nil && r.werr == nil {
		r.werr = err
	}
	r.w = nil
}

// finalize flushes the last fragment of the last file on close.
//
// finalize 在关闭时冲掉最后一个文件的末尾 fragment。
func (r *Recorder) finalize() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.w != nil && r.werr == nil {
		if err := r.w.close(); err != nil && r.werr == nil {
			r.werr = err
		}
	}
}

// fail records the first error and stops the writer: further packets are
// dropped, the queued ones drained without writing.
//
// fail 记录第一个错误并停止写入器：后续包丢弃，队列里的不再写入。
func (r *Recorder) fail(err error) {
	r.mu.Lock()
	r.failLocked(err)
	r.mu.Unlock()
}

// failLocked is fail under the lock.
func (r *Recorder) failLocked(err error) {
	if r.werr == nil {
		r.werr = err
	}
	if r.w != nil {
		_ = r.w.close()
		r.w = nil
	}
}

// convert turns one packet into an fMP4 sample and its DTS in the track's
// timescale. The caller holds the lock.
//
// convert 把一个包转成 fMP4 样本及其轨道时标制下的 DTS。调用者持锁。
func (r *Recorder) convert(p recEvent, kind trackKind) (*fmp4.Sample, int64, error) {
	if kind == trackVideo {
		return r.videoSample(p.pkt)
	}
	return r.audioSample(p.pkt)
}

// videoSample splits one packet into NALUs — in whichever wire form it arrived
// — and packs them as an AVCC sample. PTS minus DTS rides as the composition
// offset, and a packet that carries fresh parameter sets rotates the file
// first, so the sample lands where the declaration matches it.
//
// videoSample 把包切成 NALU——不管线上是什么形式——打包成 AVCC 样本。PTS 减
// DTS 作为组成偏移；带新参数集的包先轮换文件，样本落在声明与它一致的地方。
func (r *Recorder) videoSample(pkt *astiav.Packet) (*fmp4.Sample, int64, error) {
	if r.videoP == nil || r.videoInit == nil {
		return nil, 0, errors.New("record: no video track")
	}
	// FLV and MP4 deliver the packet in the length-prefixed form; TS delivers
	// Annex B. The recorder takes whichever arrives, so one path serves every
	// protocol the player opens.
	au := splitNALUs(pkt.Data())
	if len(au) == 0 {
		return nil, 0, errors.New("record: video packet has no NALU")
	}
	// A keyframe may carry its own fresh parameter sets; when they differ from
	// the ones the current file declares, the file is rotated and the track
	// re-declared before this sample is written, so the sample lands in a file
	// whose declaration matches it.
	//
	// 关键帧可能自带新参数集；与当前文件声明的不同时，先轮换文件、重建轨道，
	// 再写这个样本——样本落在声明与它一致的文件里。
	if r.applyInBandParams(au) {
		if r.videoInit == nil {
			return nil, 0, errors.New("record: rebuild video track failed")
		}
	}
	sample := &fmp4.Sample{}
	var err error
	switch r.videoP.codecID {
	case astiav.CodecIDH264:
		err = sample.FillH264(r.ptsOffset(pkt), au)
	case astiav.CodecIDH265:
		err = sample.FillH265(r.ptsOffset(pkt), au)
	default:
		return nil, 0, fmt.Errorf("record: unsupported video codec %s", r.videoP.codecID)
	}
	if err != nil {
		return nil, 0, err
	}
	dts := ticks(pkt.Dts(), 90000, r.videoTB)
	if dts < 0 {
		dts = 0
	}
	return sample, dts, nil
}

// ptsOffset is PTS minus DTS in the video track's 90 kHz timescale; most
// streams carry none, and a bogus one is clamped into range.
//
// ptsOffset 是 PTS 减 DTS（视频轨 90kHz 时标制）；多数流没有，异常值钳回范围内。
func (r *Recorder) ptsOffset(pkt *astiav.Packet) int32 {
	off := ticks(pkt.Pts()-pkt.Dts(), 90000, r.videoTB)
	if off > 1<<31-1 {
		off = 1<<31 - 1
	}
	if off < -(1 << 31) {
		off = -(1 << 31)
	}
	return int32(off)
}

// applyInBandParams watches a video packet's parameter sets and rotates when
// they change: a GB camera — or the FLV puller repackaging it — sends fresh
// SPS/PPS/VPS with a keyframe while the container's extradata stays what it
// was at the open, so the packet itself is the only place the switch is
// visible. The current file is closed complete, the track is re-declared from
// the new sets, and the next file opens right away; the sample that carried
// the change is written into the new file, whose declaration matches it.
//
// applyInBandParams 盯视频包的参数集，变化即轮换：GB 摄像机（或重封装它的
// FLV 拉流器）随关键帧送新 SPS/PPS/VPS，而容器的 extradata 还停在开流时的
// 样子——切换只能在包里看到。当前文件完整关闭，轨道按新参数集重建，下一个
// 文件随即打开；携带变化的那一样本写进新文件，声明与它一致。
func (r *Recorder) applyInBandParams(au [][]byte) bool {
	if r.videoP == nil || r.videoInit == nil {
		return false
	}
	vps, sps, pps := inBandParams(r.videoP.codecID, au)
	if !inBandChanged(r.videoP.codecID, r.videoInit, vps, sps, pps) {
		return false
	}
	// Re-declare from the fresh sets. A rebuild that fails (sets the codec
	// library cannot parse) keeps the old declaration: the stream keeps
	// recording rather than dying on one bad keyframe.
	np := trackParams{kind: trackVideo, codecID: r.videoP.codecID, extra: annexBJoin(vps, sps, pps)}
	vt, err := np.initTrack(1, nil)
	if err != nil {
		return false
	}
	if r.w != nil {
		r.rotateLocked()
	}
	r.videoInit = vt
	r.tryOpenLocked()
	return true
}

// audioSample packs one audio packet as an fMP4 sample: AAC and Opus pass
// their payload through; G.711 and PCM become FLAC verbatim frames.
//
// audioSample 把一个音频包打成 fMP4 样本：AAC 与 Opus 原样透传；G.711 与 PCM
// 封装成 FLAC verbatim 帧。
func (r *Recorder) audioSample(pkt *astiav.Packet) (*fmp4.Sample, int64, error) {
	if r.audioInit == nil {
		return nil, 0, errors.New("record: no audio track")
	}
	var payload []byte
	switch r.audioP.codecID {
	case astiav.CodecIDAac, astiav.CodecIDOpus:
		payload = pkt.Data()
	case astiav.CodecIDPcmAlaw, astiav.CodecIDPcmMulaw:
		payload = flacEncodeFrame(g711ToPCM16(pkt.Data(), r.audioInit.alaw),
			r.audioInit.flacRate, r.audioInit.flacCh, r.audioInit.flacDepth, r.flacNum)
		r.flacNum += uint64(len(pkt.Data()))
	case astiav.CodecIDPcmU8, astiav.CodecIDPcmS16Le, astiav.CodecIDPcmS16Be,
		astiav.CodecIDPcmS24Le, astiav.CodecIDPcmS24Be,
		astiav.CodecIDPcmS32Le, astiav.CodecIDPcmS32Be:
		raw := pcmNormalize(pkt.Data(), r.audioInit.flacDepth,
			pcmLittleEndian(r.audioP.codecID))
		payload = flacEncodeFrame(raw, r.audioInit.flacRate, r.audioInit.flacCh,
			r.audioInit.flacDepth, r.flacNum)
		r.flacNum += uint64(len(raw) / int(bytesPerSample(r.audioInit.flacDepth)) / int(r.audioInit.flacCh))
	default:
		return nil, 0, fmt.Errorf("record: unsupported audio codec %s", r.audioP.codecID)
	}
	if len(payload) == 0 {
		// An empty packet (or one whose PCM holds no whole sample) cannot make
		// an audio sample; skip it instead of writing an empty one.
		return nil, 0, nil
	}
	dts := ticks(pkt.Dts(), int64(r.audioInit.init.TimeScale), r.audioTB)
	if dts < 0 {
		dts = 0
	}
	return &fmp4.Sample{Payload: payload}, dts, nil
}

// ticks converts a stream timestamp in the stream's own time base into the
// given track timescale: seconds are the common denominator, so the value is
// rescaled through both fractions rather than divided by the numerator alone.
//
// ticks 把流时基下的时间戳换算到给定轨道时标制：秒是公共分母，需要穿过两个
// 分数换算，而不是只除分子。
func ticks(t int64, scale int64, tb astiav.Rational) int64 {
	if tb.Num() <= 0 || tb.Den() <= 0 {
		return 0
	}
	return t * int64(tb.Num()) * scale / int64(tb.Den())
}

// pcmLittleEndian says whether one PCM codec's samples arrive little-endian,
// by the codec's own name: an explicit list, because the codec ids are not
// ordered by endianness.
//
// pcmLittleEndian 依 codec 名判断其 PCM 样本是否小端到达：显式列表，因为
// codec id 并不按字节序排序。
func pcmLittleEndian(id astiav.CodecID) bool {
	switch id {
	case astiav.CodecIDPcmS16Le, astiav.CodecIDPcmS24Le, astiav.CodecIDPcmS32Le:
		return true
	}
	return false
}

// paramsSig is the fingerprint the recorder compares parameter reports with:
// both codecs, their extradata, and the audio layout — everything that decides
// the shape of the tracks the next file would declare.
//
// paramsSig 是录像器比对参数报告的指纹：两个 codec、其 extradata、音频布局——
// 即决定下一个文件轨道形状的全部内容。
func paramsSig(p CodecParams) string {
	return fmt.Sprintf("v:%d:%x a:%d:%x:%d:%d", p.Video, p.VideoExtra, p.Audio, p.AudioExtra, p.AudioChannels, p.AudioRate)
}
