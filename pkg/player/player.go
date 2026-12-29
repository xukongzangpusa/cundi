// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
// Package player decodes a node's stream into the frames MyGo's video player
// shows, and into PCM for an audio sink. It is the desktop's answer to the
// browser's EasyPlayer: FFmpeg demuxes and decodes, while the puller in
// internal/pull owns every network protocol.
//
// A Stream implements ui.VideoDecoder. Open runs off the main thread and decodes
// the first frame before returning, because ui.NewVideoPlayer calls Next once on
// the thread that creates it and a network read there would freeze the window.
package player

import (
	"context"
	"errors"
	"fmt"
	"github.com/xukongzangpusa/cundi/pkg/record"
	"image"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/asticode/go-astiav"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/pkg/crash"
)

// Errors a Stream answers. Callers can map them to localized UI text.
var (
	// ErrClosed is what a Stream answers once it has been closed.
	ErrClosed = errors.New("player: stream closed")
	// ErrNoMedia marks a stream that carries neither a video nor an audio track.
	ErrNoMedia = errors.New("player: no decodable video or audio stream")
	// ErrNotSeekable marks a stream that cannot rewind to its beginning.
	ErrNotSeekable = errors.New("player: stream cannot rewind")
	// ErrNoAudio marks a request for audio output on a stream without an audio track.
	ErrNoAudio = errors.New("player: stream has no audio track")
)

// Option customizes a Stream.
type Option func(*Stream)

// WithTimeout bounds opening the stream and every single read on it. A live
// address that stops answering must end the video with an error rather than hold
// a grid cell forever.
func WithTimeout(d time.Duration) Option {
	return func(s *Stream) { s.timeout = d }
}

// WithMaxHeight caps the decoded height, keeping the aspect ratio. A nine-cell
// grid does not need nine 1080p RGBA copies per frame; the window scales the
// smaller picture up. Zero decodes at the source resolution. SetMaxHeight changes
// it later, which is what resizing the grid does.
func WithMaxHeight(h int) Option {
	return func(s *Stream) { s.maxHeight.Store(int32(h)) }
}

// SetMaxHeight changes the cap after Open and is safe to call from the main
// thread while the decoder runs: the next frame reads the new value, rebuilds
// the scale context for the new destination size and keeps its old picture until
// then.
func (s *Stream) SetMaxHeight(h int) {
	if h < 0 {
		h = 0
	}
	s.maxHeight.Store(int32(h))
}

// WithStart begins a seekable input d in instead of at its first frame, which is
// how the desktop resumes a film or moves its transport bar. An input that
// cannot seek (a pipe, a live stream) simply starts at its beginning; the
// offset the stream really used is StartOffset.
func WithStart(d time.Duration) Option {
	return func(s *Stream) {
		if d > 0 {
			s.start = d
		}
	}
}

// WithAudioPrefill keeps the audio sink d ahead of the picture. A file's packets
// interleave with the video, and Next is paced by the picture, so without this
// the sink runs dry between frames and the sound stutters; feeding audio while
// video packets wait in the queue fixes that. Live streams leave it off.
func WithAudioPrefill(d time.Duration) Option {
	return func(s *Stream) {
		if d > 0 {
			s.prefill = d
		}
	}
}

// WithDuration states the input's length for a source that cannot report one
// itself. A container read back from a pipe has no duration field FFmpeg can
// read, so Duration would stay zero and the transport bar would treat a film of
// known length as a live stream; the caller that built the pipe knows the
// length instead (a packet capture measures it from the RTP timestamps) and
// states it here.
func WithDuration(d time.Duration) Option {
	return func(s *Stream) {
		if d > 0 {
			s.length = d
		}
	}
}

// WithLowLatency asks for the least delay a live source can show: the video
// decoder is told not to hold pictures back, the picture stops tracking the
// audio clock, and the demuxer stops probing frame rate. The puller's pipe is
// already unbuffered. The caller also has to stop the audio sink from blocking
// (internal/audio's SetDropWhenFull), which is what keeps a slow device from
// pacing the whole stream. Local files never use it: their picture is meant to
// follow their sound.
func WithLowLatency() Option {
	return func(s *Stream) { s.lowLatency.Store(true) }
}

// WithHardwareDecode switches GPU decoding on or off. It is on unless the
// operator turns it off, which is the escape hatch for a misbehaving driver;
// even with it on, a stream the device cannot decode falls back to the CPU on
// its own.
func WithHardwareDecode(enabled bool) Option {
	return func(s *Stream) { s.noHardware.Store(!enabled) }
}

// maxQueuedVideo bounds the video packets read ahead while the audio sink fills.
// A short burst hides a slow disk without letting a file far outrun its picture.
const maxQueuedVideo = 48

// maxReadBurst bounds one pass of reading during prefill, so a section with no
// video packets cannot hold Next for long.
const maxReadBurst = 64

const (
	// liveResumeGap is how long a live picture may go unshown before Next treats
	// the pause as stale buffering. While nothing draws the cell its puller keeps
	// filling the socket, so the pictures waiting there are already old.
	liveResumeGap = 1500 * time.Millisecond
	// liveKeep is how much of that backlog a catch-up keeps: jumping exactly to
	// the live edge would run dry on the read after.
	liveKeep = 200 * time.Millisecond
	// liveSkipMax bounds the stream time one catch-up skips, so a stream hidden
	// for a very long time cannot aim past anything it will ever receive.
	liveSkipMax = 30 * time.Minute
	// liveSkipWall bounds how long a catch-up may drop pictures. A source whose
	// timestamps do not follow the wall clock can never reach the target, and a
	// live cell must not stay frozen behind it.
	liveSkipWall = 20 * time.Second
)

// Stream is one open video stream. Next is called from MyGo's decode goroutine;
// Close from MyGo's own closer goroutine; everything else from the thread that
// opened it. The reusable picture buffer is safe because MyGo copies every frame
// it is handed before asking for the next.
type Stream struct {
	url    string
	format string
	input  io.ReadCloser
	// readErr holds an error that came back alongside bytes from input.Read.
	// go-astiav's AVIO callback drops the byte count when a read reports both
	// data and an error, so readSource keeps the error for the next call.
	readErr error
	// sourceErr remembers the last non-EOF error from input.Read. go-astiav
	// maps any error other than io.EOF to AVERROR_UNKNOWN and discards its
	// text, so readPacket and probe include it in the error they report.
	sourceErr error
	timeout   time.Duration
	// maxHeight is read by the decoder goroutine and written by the main thread
	// when the grid resizes, so it is atomic rather than a plain int.
	maxHeight atomic.Int32
	audioSink AudioSink
	// start is where in a seekable input this stream began (WithStart);
	// prefill is how far ahead the audio sink is kept (WithAudioPrefill);
	// length is the stated duration of an input that cannot report one
	// itself (WithDuration), zero when the container carries its own.
	start   time.Duration
	prefill time.Duration
	length  time.Duration
	// lowLatency is read by the decoding goroutine and written by the main
	// thread when the menu switch flips, so it is atomic.
	lowLatency atomic.Bool
	// noHardware is the inverse of the configuration switch, so the zero value
	// keeps the default: GPU decoding on.
	noHardware atomic.Bool
	// vqueue holds video packets read ahead while the audio sink filled, so
	// the demuxer can keep pulling audio without losing the picture's packet.
	vqueue []*astiav.Packet
	// skipUntil is the video timestamp the first shown picture must reach after
	// a seek; skipping drops the audio fed while the picture catches up.
	skipUntil int64
	skipping  bool
	// skipDeadline bounds a live catch-up skip; zero for a seek, which must
	// reach its target whatever the wall clock says.
	skipDeadline time.Time
	// lastNext is when Next was last entered, which is what tells a window that
	// stopped drawing the cell apart from a network that briefly stalled: a
	// stalled read happens inside Next, so it does not stretch this gap.
	lastNext time.Time

	// audioMu guards the audio chain, which EnableAudio and DisableAudio create
	// and free from the main thread while Next decodes.
	audioMu     sync.Mutex
	audioStream *astiav.Stream
	audioIndex  int
	audio       *audioChain
	// audioOnly marks a stream with no video track at all. Such a stream has
	// no decoder and no picture: Next drives the demuxer so audio and a
	// recorder still receive packets, and shows a static placeholder instead.
	// audioOnly is set once in probe, before the stream is handed out, and is
	// never written again, so Next/Snapshot/Rewind may read it without a lock.
	audioOnly bool

	// recMu guards recSink, which is attached from the main thread (a cell
	// starts recording) while packets are fed on the decode loop.
	recMu   sync.Mutex
	recSink record.PacketSink
	// videoSigCodec/videoSigExtra are the video track's parameters as last
	// reported to the recorder; the decode loop compares them packet by packet
	// to catch a mid-stream change. extra is a private copy: CodecParameters
	// owns the bytes ExtraData returns, which may change underneath us.
	videoSigCodec astiav.CodecID
	videoSigExtra []byte
	// paramsPending asks the decode loop to re-report the codec parameters on
	// its next packet. SetRecorder runs on the main thread, where reading
	// AVCodecParameters would race FFmpeg updating them in ReadFrame (an HLS
	// swap changes them in place); setting a flag and letting the decode loop
	// read them keeps that access on one goroutine.
	paramsPending atomic.Bool

	// videoBasePts anchors the sync correction below; lastPts tracks frame gaps.
	videoBasePts int64
	videoBaseSet bool

	fc          *astiav.FormatContext
	pb          *astiav.IOContext
	cc          *astiav.CodecContext
	codec       *astiav.Codec
	video       *astiav.Stream
	streamIndex int
	pkt         *astiav.Packet
	src         *astiav.Frame
	dst         *astiav.Frame
	// sw receives the software copy of a hardware frame; the scaler reads it
	// instead of src. Its buffer is kept between pictures.
	sw *astiav.Frame
	// hwPixelFormat is the hardware pixel format get_format picked for this
	// stream; PixelFormatNone means the decoder runs, or fell back to, software.
	// hwFailed pins the stream to software after a hardware failure, so a retry
	// never reopens the device that just refused it.
	hwPixelFormat astiav.PixelFormat
	hwFailed      bool
	// hwDevice records that the decoder opened on the hardware device even if
	// get_format later picked a software format, so a device error still falls
	// back to the CPU decoder.
	hwDevice   bool
	sws        *astiav.SoftwareScaleContext
	swsW, swsH int
	swsFormat  astiav.PixelFormat
	// swsDstW/swsDstH are part of the scale context's cache key: they change
	// whenever maxHeight does, and a context built for the old destination would
	// keep emitting the old size.
	swsDstW, swsDstH int
	// pix is the RGBA buffer image.RGBA points at. It is grown in place across
	// frames instead of being reallocated, and only aliased while a frame is
	// handed out: mygo copies the picture into its pooled canvas before asking
	// for the next one, so the next copy can overwrite it safely.
	pix []byte
	img *image.RGBA
	// interruptMu guards interrupter. Teardown frees the C object while a
	// watchdog or a cancelled open may still be calling into it, and astiav
	// does not check for a freed context: it crashes the process instead of
	// panicking, which is why the pointer is never read without the lock.
	interruptMu sync.Mutex
	interrupter *astiav.IOInterrupter

	// pending is the frame Open decoded, handed to the first Next so creating
	// the player never waits on the network.
	pending *ui.VideoFrame
	// frameMu guards the picture buffer: convert fills it on the decoding
	// goroutine while the view may copy it for a snapshot.
	frameMu sync.Mutex

	frameDur time.Duration
	lastPts  int64
	havePts  bool
	eof      bool
	// flushed records that the decoder was sent its end-of-input packet, which
	// must happen only after the read-ahead queue is empty.
	flushed bool

	deadline  atomic.Int64
	closed    atomic.Bool
	quit      chan struct{}
	watchDone chan struct{}
	closeOnce sync.Once
	srcOnce   sync.Once
	// decoded counts the pictures the decoder produced; it is what the stream
	// information dialog shows, since FFmpeg exposed no frame counter here.
	decoded atomic.Uint64
}

// Open opens rawURL and decodes its first frame. The URL is whatever the node
// answered for the chosen protocol; a local path works too, which is how the
// tests feed it a recorded clip.
func Open(ctx context.Context, rawURL string, opts ...Option) (*Stream, error) {
	s, err := newStream(opts...)
	if err != nil {
		return nil, err
	}
	s.url = rawURL
	return s.begin(ctx)
}

// OpenSource decodes a stream the desktop pulls itself. FFmpeg only demuxes and
// decodes the bytes src yields; it never opens a URL or touches the network, so
// every protocol lives in the puller that fills src. format names the demuxer
// ("flv" for FLV, "h264"/"hevc" for a bare Annex-B stream); the caller keeps
// ownership of the connection and Close closes src as well.
func OpenSource(ctx context.Context, src io.ReadCloser, format string, opts ...Option) (*Stream, error) {
	if src == nil {
		return nil, errors.New("player: source must not be nil")
	}
	s, err := newStream(opts...)
	if err != nil {
		_ = src.Close()
		return nil, err
	}
	s.input, s.format = src, format
	return s.begin(ctx)
}

func newStream(opts ...Option) (*Stream, error) {
	s := &Stream{
		timeout:    10 * time.Second,
		audioIndex: -1,
		// PixelFormat's zero value is a real format, so "no hardware" has to be
		// stated explicitly or every software frame would look like a hardware
		// one to nextFrame.
		hwPixelFormat: astiav.PixelFormatNone,
		quit:          make(chan struct{}),
		watchDone:     make(chan struct{}),
	}
	for _, opt := range opts {
		opt(s)
	}
	if s.timeout <= 0 {
		return nil, errors.New("player: timeout must be positive")
	}
	if s.maxHeight.Load() < 0 {
		return nil, errors.New("player: max_height must not be negative")
	}
	return s, nil
}

// begin allocates FFmpeg's contexts and opens the stream; it runs on the caller's
// goroutine, never the main thread.
func (s *Stream) begin(ctx context.Context) (*Stream, error) {
	i := astiav.NewIOInterrupter()
	s.interruptMu.Lock()
	s.interrupter = i
	s.interruptMu.Unlock()
	s.fc = astiav.AllocFormatContext()
	if s.fc == nil {
		s.releaseInterrupter()
		s.closeSource()
		return nil, errors.New("player: cannot allocate format context")
	}
	s.fc.SetIOInterrupter(i)
	go s.watch()

	// A cancelled caller interrupts the blocking open the same way a timeout
	// does; FFmpeg has no context of its own. The watcher is joined before any
	// teardown runs, so a cancellation that lands at the same moment as a
	// failed open cannot interrupt an interrupter that shutdown already freed.
	stop := make(chan struct{})
	watcherDone := make(chan struct{})
	go func() {
		defer close(watcherDone)
		select {
		case <-ctx.Done():
			s.Interrupt()
		case <-stop:
		}
	}()

	err := s.open()
	close(stop)
	<-watcherDone
	if err != nil {
		s.shutdown()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		// The caller gave up while open was finishing. The watcher already
		// interrupted and closed the source, so hand back the cancellation
		// instead of a stream that can never deliver a frame.
		s.shutdown()
		return nil, err
	}
	return s, nil
}

// URL is the address this stream was opened on.
func (s *Stream) URL() string { return s.url }

// StartOffset is where in the input this stream began: the offset WithStart
// asked for, or zero when the input could not seek.
func (s *Stream) StartOffset() time.Duration { return s.start }

// Duration reports the input's length, zero when the container does not carry
// one (a live stream) and the caller stated none either. ui.VideoPlayer reads
// it through its Duration method.
func (s *Stream) Duration() time.Duration {
	if s.length > 0 {
		return s.length
	}
	s.frameMu.Lock()
	defer s.frameMu.Unlock()
	if s.fc == nil {
		return 0
	}
	// avformat reports microseconds regardless of the stream time bases.
	us := s.fc.Duration()
	if us <= 0 {
		return 0
	}
	return time.Duration(us) * time.Microsecond
}

// Size is the decoded picture size in pixels, which is what the grid cell shows.
func (s *Stream) Size() (w, h int) {
	s.frameMu.Lock()
	defer s.frameMu.Unlock()
	if s.img == nil {
		return 0, 0
	}
	return s.img.Rect.Dx(), s.img.Rect.Dy()
}

// Snapshot returns a private copy of the picture the decoder produced last, or
// nil before the first one. Taking it costs one picture copy and never pauses
// the stream: the view asks for a still and the decoder keeps decoding.
func (s *Stream) Snapshot() *image.RGBA {
	s.frameMu.Lock()
	defer s.frameMu.Unlock()
	return cloneRGBA(s.img)
}

// audioOnlyFrameDur is how long each placeholder picture shows for a stream
// with no video. It is deliberately slow: there is no picture to refresh, so
// the frame only paces how often the decode loop tops up the audio sink and
// feeds the recorder. A fifth of a second keeps both supplied without a busy
// loop.
const audioOnlyFrameDur = 200 * time.Millisecond

// cloneRGBA copies a picture, pixels and all, so a snapshot never aliases the
// buffer the decoder overwrites with its next frame. convert always hands out an
// *image.RGBA, so anything else has no pixels to keep.
func cloneRGBA(img image.Image) *image.RGBA {
	rgba, ok := img.(*image.RGBA)
	if !ok || rgba == nil {
		return nil
	}
	return &image.RGBA{
		Pix:    append([]byte(nil), rgba.Pix...),
		Stride: rgba.Stride,
		Rect:   rgba.Rect,
	}
}

// SetLowLatency flips the live low-latency pacing on a running stream. It takes
// effect at the next frame: the picture stops tracking the audio clock, so it
// no longer waits for the device to reach it. The decoder flag was chosen when
// the stream was opened and cannot change, so the sink's SetDropWhenFull is what
// removes the remaining wait.
func (s *Stream) SetLowLatency(on bool) { s.lowLatency.Store(on) }

// Next decodes the next picture. io.EOF ends the video; any other error ends it
// with that error, which the player surfaces through Err.
func (s *Stream) Next() (frame ui.VideoFrame, err error) {
	// The renderer runs this on the window's paint goroutine, where a panic
	// takes the whole process down without a line to show for it — there is
	// no console to print to. A caught panic marks the stream dead: the
	// FFmpeg state that broke mid-decode is not one to feed again, and the
	// error returned here is the picture the wall shows instead, with the
	// stack kept in the log for the real cause.
	defer func() {
		if r := recover(); r != nil {
			crash.Note("player.decode", r)
			s.closed.Store(true)
			frame, err = ui.VideoFrame{}, fmt.Errorf("player: %v", r)
		}
	}()
	if s.closed.Load() {
		return ui.VideoFrame{}, ErrClosed
	}
	// An audio-only stream has no decoder to pull frames from. Drive the
	// demuxer here instead: audio packets reach the sink and the recorder, and
	// the placeholder picture keeps the video player's frame loop alive. The
	// first frame was already queued in probe, so creating the player never
	// waits on the network.
	if s.audioOnly {
		if s.pending != nil {
			f := *s.pending
			s.pending = nil
			return f, nil
		}
		return s.nextAudioFrame()
	}
	s.catchUpLive()
	// A file's sound must not wait for the picture decoder to run out of
	// packets: with B-frames and a deep decoder queue that can take seconds,
	// and the sink drains to a few milliseconds before the next burst refills
	// it. Topping the audio up on every frame keeps the prefill steady, so
	// waveOut never runs dry between bursts.
	if s.prefill > 0 {
		if err := s.readAhead(); err != nil {
			return ui.VideoFrame{}, err
		}
	}
	if s.pending != nil {
		f := *s.pending
		s.pending = nil
		return f, nil
	}
	return s.nextFrame()
}

// catchUpLive skips the pictures a live stream buffered while nothing was
// drawing it, so playback resumes at the live edge instead of replaying a
// backlog. A hidden, minimized or otherwise unbuilt cell stops asking for
// frames, but its puller keeps filling the socket; the picture picked up later
// is then seconds old, and playing it in real time would leave the cell behind
// the live edge for the rest of the session — the delay never shrinks on its
// own, because every frame that is merely due is shown rather than dropped.
//
// Only the live low-latency path does this. A local file must resume on its own
// place, and with 低延迟直播 off the picture is meant to follow the sound, which
// this jump would break.
func (s *Stream) catchUpLive() {
	now := time.Now()
	prev := s.lastNext
	s.lastNext = now
	if s.input == nil || prev.IsZero() || !s.lowLatency.Load() || s.video == nil || !s.havePts {
		return
	}
	gap := now.Sub(prev)
	if gap < liveResumeGap {
		return
	}
	if gap > liveSkipMax+liveKeep {
		gap = liveSkipMax + liveKeep
	}
	if to := s.livePtsFrom(gap - liveKeep); to > s.lastPts {
		// The seek's skip already drops the pictures and the sound that belongs
		// to them, and clears itself on the first picture past the target.
		s.skipUntil, s.skipping = to, true
		s.skipDeadline = now.Add(liveSkipWall)
	}
}

// livePtsFrom converts a wall-clock gap into the video stream's own timeline,
// which is where the live edge has moved to while nothing was drawn.
func (s *Stream) livePtsFrom(d time.Duration) int64 {
	if d <= 0 || s.video == nil {
		return 0
	}
	tb := s.video.TimeBase()
	if tb.Num() <= 0 || tb.Den() <= 0 {
		return 0
	}
	return s.lastPts + int64(float64(d)/float64(time.Second)*float64(tb.Den())/float64(tb.Num()))
}

// Rewind seeks back to the start, for a player that loops. A live stream has no
// start to return to, so it answers with the seek's own refusal instead of
// pretending to restart.
func (s *Stream) Rewind() error {
	if s.closed.Load() {
		return ErrClosed
	}
	s.resume()
	s.arm()
	defer s.deadline.Store(0)
	s.dropQueued()
	s.skipUntil, s.skipping = 0, false
	s.skipDeadline = time.Time{}
	if err := s.fc.SeekFrame(s.streamIndex, 0, astiav.NewSeekFlags(astiav.SeekFlagBackward)); err != nil {
		return fmt.Errorf("%w: %v", ErrNotSeekable, err)
	}
	if err := s.fc.Flush(); err != nil {
		return fmt.Errorf("player: rewind flush failed: %w", err)
	}
	// go-astiav exposes no avcodec_flush_buffers, so a clean decoder is a fresh
	// one: drop the old context and its pre-seek reference frames, then reopen.
	// An audio-only stream has no video decoder to flush; its audio chain
	// rebuilds itself if the parameters change on the resampled frames.
	if !s.audioOnly {
		s.freeCodec()
		if err := s.openCodec(); err != nil {
			return err
		}
	}
	s.eof, s.havePts, s.pending = false, false, nil
	if s.audioOnly {
		s.pending = &ui.VideoFrame{Image: s.img, Duration: s.frameDur}
	}
	s.flushed = false
	s.videoBaseSet = false
	s.resetAudioClock()
	return nil
}

// Close releases FFmpeg's buffers and unblocks any read still in flight.
func (s *Stream) Close() error {
	s.shutdown()
	return nil
}

// Interrupt ends the blocking read in progress without freeing anything, so a
// caller can stop a stream another goroutine is decoding: that read returns at
// once, its decoder leaves FFmpeg, and only then may Close free the contexts.
// Closing while a frame is being decoded would free the codec under it.
func (s *Stream) Interrupt() {
	s.interrupt()
	s.closeSource()
}

// interrupt forwards a cancellation into FFmpeg's blocking call. It is a no-op
// once teardown has detached the interrupter, so a watchdog tick or a stopping
// cell that arrives late cannot dereference freed memory.
func (s *Stream) interrupt() {
	s.interruptMu.Lock()
	defer s.interruptMu.Unlock()
	if s.interrupter != nil {
		s.interrupter.Interrupt()
	}
}

// resume clears a previous interrupt before a seek. Like interrupt it ignores a
// detached context; the caller checked closed first, and losing the race to
// teardown is not an error worth dereferencing for.
func (s *Stream) resume() {
	s.interruptMu.Lock()
	defer s.interruptMu.Unlock()
	if s.interrupter != nil {
		s.interrupter.Resume()
	}
}

// releaseInterrupter detaches the interrupter so later interrupts turn into
// no-ops, then frees it. Only teardown calls this.
func (s *Stream) releaseInterrupter() {
	s.interruptMu.Lock()
	i := s.interrupter
	s.interrupter = nil
	s.interruptMu.Unlock()
	if i != nil {
		i.Free()
	}
}

func (s *Stream) shutdown() {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		close(s.quit)
		s.interrupt()
		// FFmpeg's interrupt callback cannot reach a read parked in a Go puller,
		// so closing the source is what unblocks it.
		s.closeSource()
		<-s.watchDone
		s.free()
	})
}

// closeSource releases the caller's connection exactly once, unblocking a read
// that is already parked in the puller.
func (s *Stream) closeSource() {
	if s.input == nil {
		return
	}
	s.srcOnce.Do(func() { _ = s.input.Close() })
}

// arm gives the watchdog a deadline for the blocking call about to run.
func (s *Stream) arm() {
	s.deadline.Store(time.Now().Add(s.timeout).UnixNano())
}

// watch interrupts FFmpeg when a read outlives its deadline. FFmpeg checks the
// callback inside its own blocking loops, so this is what turns a dead camera
// into an error instead of a hung goroutine.
func (s *Stream) watch() {
	defer crash.Recover("player.watch")
	defer close(s.watchDone)
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.quit:
			return
		case <-ticker.C:
			if d := s.deadline.Load(); d != 0 && time.Now().UnixNano() > d {
				s.deadline.Store(0)
				s.Interrupt()
			}
		}
	}
}

var _ ui.VideoDecoder = (*Stream)(nil)
var _ io.Closer = (*Stream)(nil)
