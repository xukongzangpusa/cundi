// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package player

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"time"

	"github.com/asticode/go-astiav"
	"github.com/egoist/mygo/ui"
)

// picturelessPacket reports whether a demuxed video packet carries no picture
// slice at all — only SEI, AUD or filler NALUs. Some nodes (EasyGBS among them)
// send a standalone SEI once per GOP; FFmpeg hands it to the decoder, which
// then logs "missing picture in access unit with size N" and "no frame!" on
// every one. Such a packet holds nothing decodable: a real frame's SEI always
// travels together with its slices in the same packet. Dropping the standalone
// ones quiets the decoder and keeps them out of recordings without losing a
// picture.
//
// The test is deliberately conservative: an unparseable packet, or one holding
// any slice, parameter set or unknown NALU, is kept. Only a packet whose every
// NALU is a known non-picture type is dropped.
//
// picturelessPacket 判断一个解复用后的视频包是否完全不含图像切片——只有 SEI、
// AUD 或填充 NALU。有些节点（如 EasyGBS）每个 GOP 单独发一个 SEI；FFmpeg 把它
// 交给解码器，解码器于是不停报 "missing picture in access unit with size N" 与
// "no frame!"。这种包没有任何可解码内容：真实帧的 SEI 总与切片同包。丢掉单独
// 的 SEI 既能让解码器安静，也不会让录像带上无用包，且不损失画面。
//
// 判断刻意保守：无法解析的包、或含有任意切片、参数集、未知 NALU 的包一律保留。
// 只有每个 NALU 都是已知非图像类型时才丢弃。
func picturelessPacket(data []byte, codec astiav.CodecID) bool {
	nalus := packetNALUs(data)
	if len(nalus) == 0 {
		return false
	}
	for _, nalu := range nalus {
		if len(nalu) == 0 {
			continue
		}
		var typ byte
		switch codec {
		case astiav.CodecIDH265:
			typ = (nalu[0] >> 1) & 0x3F
			// SEI prefix/suffix 39/40, AUD 35, filler 38.
			if typ != 35 && typ != 38 && typ != 39 && typ != 40 {
				return false
			}
		default: // H.264
			typ = nalu[0] & 0x1F
			// SEI 6, AUD 9, filler 12.
			if typ != 6 && typ != 9 && typ != 12 {
				return false
			}
		}
	}
	return true
}

// packetNALUs splits one demuxed packet into NALUs in whichever form the
// demuxer delivered it: FLV/MP4 use 4-byte length prefixes, TS uses Annex B
// start codes. A buffer that matches neither yields no NALUs, so callers keep
// the packet rather than guessing.
func packetNALUs(data []byte) [][]byte {
	annexB := len(data) >= 3 && data[0] == 0 && data[1] == 0 && data[2] == 1
	if !annexB {
		var out [][]byte
		for len(data) >= 4 {
			n := int(binary.BigEndian.Uint32(data[:4]))
			if n <= 0 || n > len(data)-4 {
				return nil
			}
			out = append(out, data[4:4+n])
			data = data[4+n:]
		}
		return out
	}
	var out [][]byte
	for len(data) >= 3 {
		start, size := -1, 0
		for i := 0; i+2 < len(data); i++ {
			if data[i] == 0 && data[i+1] == 0 && data[i+2] == 1 {
				start, size = i, 3
				break
			}
		}
		if start < 0 {
			break
		}
		data = data[start+size:]
		end := len(data)
		for i := 0; i+2 < len(data); i++ {
			if data[i] == 0 && data[i+1] == 0 && data[i+2] == 1 {
				end = i
				break
			}
		}
		out = append(out, data[:end])
		data = data[end:]
	}
	return out
}

// open wires the demuxer and decoder and decodes the first frame into pending.
// It runs on the opening goroutine, never the main thread, so the network reads
// here cannot freeze the window.
func (s *Stream) open() error {
	if s.input != nil {
		return s.openSource()
	}
	// RTSP over TCP survives NAT and firewalls that drop the UDP media ports;
	// the option is ignored by the http/flv/hls demuxers, so one dictionary
	// serves every protocol the node can answer with.
	dict := astiav.NewDictionary()
	defer dict.Free()
	_ = dict.Set("rtsp_transport", "tcp", 0)
	s.applyLowLatencyDemux(dict)

	s.arm()
	err := s.fc.OpenInput(s.url, nil, dict)
	s.deadline.Store(0)
	if err != nil {
		return fmt.Errorf("player: cannot open %s: %w", s.url, err)
	}
	return s.probe()
}

// openSource wires the demuxer to a byte stream the desktop pulled itself. The
// custom AVIO is what keeps FFmpeg off the network: its read callback pulls from
// the puller's pipe, and the input format is fixed so FFmpeg never probes a URL.
func (s *Stream) openSource() error {
	if s.format == "" {
		return errors.New("player: custom source requires a format")
	}
	in := astiav.FindInputFormat(s.format)
	if in == nil {
		return fmt.Errorf("player: unsupported container format %q", s.format)
	}
	// No seek callback: avio marks any input with one as seekable, and the FLV
	// demuxer then jumps to the end to guess a duration. A live pull cannot
	// rewind, so that probe would leave the demuxer four bytes off and every
	// tag after it unreadable.
	pb, err := astiav.AllocIOContext(32*1024, false, s.readSource, nil, nil)
	if err != nil {
		return fmt.Errorf("player: create custom IO failed: %w", err)
	}
	s.pb = pb
	s.fc.SetPb(pb)
	// CUSTOM_IO makes avformat_close_input leave the AVIO context to us, so free
	// order is deterministic: close the input, then free pb. The demuxer itself
	// cannot buffer: the puller's pipe is unbuffered, so every tag reaches FFmpeg
	// as it arrives and NOBUFFER would only make find_stream_info discard the
	// packets it is inspecting.
	s.fc.SetFlags(astiav.NewFormatContextFlags(astiav.FormatContextFlagCustomIo))

	dict := astiav.NewDictionary()
	defer dict.Free()
	s.applyLowLatencyDemux(dict)

	s.arm()
	err = s.fc.OpenInput("", in, dict)
	s.deadline.Store(0)
	if err != nil {
		return fmt.Errorf("player: open %s stream failed: %w", s.format, s.wrapSourceErr(err))
	}
	return s.probe()
}

// applyLowLatencyDemux tells the demuxer not to spend frames guessing the
// picture rate. find_stream_info otherwise reads about forty video frames before
// it returns, which a live pull shows as a start-up pause of a second or more;
// fpsprobesize 0 skips that estimate, and the player paces on the timestamps
// anyway. probesize and analyzeduration keep their defaults on purpose: a camera
// whose first keyframe is late must still be given time to send it, or the open
// would succeed with the sound alone.
func (s *Stream) applyLowLatencyDemux(dict *astiav.Dictionary) {
	if s.lowLatency.Load() {
		_ = dict.Set("fpsprobesize", "0", 0)
	}
}

// readSource hands the puller's bytes to FFmpeg. A read that ends with data and
// an error reports the data first and the error on the next call: the AVIO
// callback drops the byte count whenever the Go read returns both, so returning
// them together would lose either the bytes or the error.
func (s *Stream) readSource(b []byte) (int, error) {
	if s.readErr != nil {
		err := s.readErr
		s.readErr = nil
		s.sourceErr = err
		return 0, err
	}
	n, err := s.input.Read(b)
	if n > 0 {
		if err != nil {
			s.readErr = err
		}
		return n, nil
	}
	if err == nil {
		return 0, io.EOF
	}
	s.sourceErr = err
	return 0, err
}

// wrapSourceErr restores the puller's error text that go-astiav's AVIO callback
// replaced with AVERROR_UNKNOWN ("Unknown error occurred").
func (s *Stream) wrapSourceErr(err error) error {
	if err != nil && errors.Is(err, astiav.ErrUnknown) && s.sourceErr != nil {
		return fmt.Errorf("%w: %w", err, s.sourceErr)
	}
	return err
}

// probe reads the stream parameters, sets up the video decoder and decodes the
// first frame, whatever transport opened the input. A stream with no video
// track at all is still opened: it runs in audio-only mode, feeding the audio
// sink and any recorder while showing a static placeholder picture. The wall
// is built around a picture, so a silent placeholder is what lets an audio
// source occupy a cell without inventing frames that are not in the stream.
func (s *Stream) probe() error {
	s.arm()
	err := s.fc.FindStreamInfo(nil)
	s.deadline.Store(0)
	if err != nil {
		return fmt.Errorf("player: find stream info failed: %w", s.wrapSourceErr(err))
	}

	stream, codec, verr := s.fc.FindBestStream(astiav.MediaTypeVideo, -1, -1)
	if verr == nil {
		s.video, s.codec, s.streamIndex = stream, codec, stream.Index()
	} else {
		// No video decoder can be built. Keep the stream alive for its audio
		// track; if there is none either, the error below reports the stream
		// as unusable rather than opening a cell that can never show anything.
		s.streamIndex = -1
	}

	// The audio track is looked up even when output is off, so EnableAudio can
	// start it later without reopening the stream.
	if aStream, _, aerr := s.fc.FindBestStream(astiav.MediaTypeAudio, -1, -1); aerr == nil {
		s.audioStream, s.audioIndex = aStream, aStream.Index()
	}
	if s.video == nil {
		if s.audioStream == nil {
			return fmt.Errorf("%w: %v", ErrNoMedia, verr)
		}
		s.audioOnly = true
	}

	// A recorder attached before the open (the cell was already recording when
	// the stream opened) learns the codec parameters now, so it can build its
	// tracks without waiting for the first packet.
	s.notifyParams()

	// A requested start moves the demuxer before the decoder is configured, so
	// the first picture decoded is already at the offset; an input that cannot
	// seek keeps s.start at zero and plays from its beginning. An audio-only
	// stream has no picture to skip, so there is no video offset to wait for.
	if s.start > 0 {
		s.arm()
		serr := s.fc.SeekFrame(-1, s.start.Microseconds(), astiav.NewSeekFlags(astiav.SeekFlagBackward))
		s.deadline.Store(0)
		if serr != nil {
			s.start = 0
		} else if !s.audioOnly {
			s.skipUntil = s.videoPts(s.start)
			s.skipping = true
		}
	}

	s.pkt = astiav.AllocPacket()
	if s.pkt == nil {
		return errors.New("player: cannot allocate packet")
	}
	if s.audioOnly {
		// No decoder is opened, so the picture and scaler buffers are never
		// used. A small static frame is enough for the view to draw a cell.
		s.img = audioOnlyPlaceholder()
		s.frameDur = audioOnlyFrameDur
		s.pending = &ui.VideoFrame{Image: s.img, Duration: s.frameDur}
	} else {
		s.src = astiav.AllocFrame()
		s.dst = astiav.AllocFrame()
		s.img = &image.RGBA{}
		if s.src == nil || s.dst == nil {
			return errors.New("player: cannot allocate frame")
		}
		if err := s.openCodec(); err != nil {
			return err
		}
		s.frameDur = frameDuration(stream)
	}

	// Audio is optional: a decoder that refuses to open must not cost the page
	// its picture, so the failure is dropped along with the sink. On an
	// audio-only stream it leaves the placeholder and the recorder running.
	if s.audioSink != nil {
		if err := s.EnableAudio(s.audioSink); err != nil {
			s.audioSink = nil
		}
	}

	if s.audioOnly {
		// The placeholder is already pending; no frame needs decoding.
		return nil
	}

	// Decode the first frame now so ui.NewVideoPlayer's immediate Next() returns
	// a picture without touching the network on the creating thread.
	f, err := s.nextFrame()
	if err != nil {
		return fmt.Errorf("player: decode first frame failed: %w", err)
	}
	s.pending = &f
	return nil
}

// audioOnlyPlaceholder is the picture an audio-only stream shows in its cell.
// The wall is a grid of pictures, so even a stream with no video track needs
// something to draw: a small, dark frame with a centred three-bar glyph reads
// as "audio only" instead of a black hole that looks like a broken camera.
// No font is used, so the picture is identical on Windows and Linux. Every
// frame aliases this one image; MyGo's Bitmap and Snapshot copy it before the
// next frame, the same contract a decoded frame has.
func audioOnlyPlaceholder() *image.RGBA {
	const w, h = 320, 180
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 30, G: 36, B: 48, A: 255})
		}
	}
	bars := []struct{ x, top int }{
		{w/2 - 28, h/2 + 6}, {w / 2, h/2 - 16}, {w/2 + 28, h/2 - 2},
	}
	for _, b := range bars {
		for y := b.top; y < b.top+30; y++ {
			for x := b.x - 4; x <= b.x+4; x++ {
				if x >= 0 && x < w && y >= 0 && y < h {
					img.SetRGBA(x, y, color.RGBA{R: 110, G: 200, B: 160, A: 255})
				}
			}
		}
	}
	return img
}

// openCodec allocates and opens a decoder from the stream parameters. Rewind
// calls it again after freeing the old context, because go-astiav exposes no
// avcodec_flush_buffers and a fresh decoder is the only way to drop the
// reference frames a seek leaves behind.
//
// A hardware decoder draws the picture on the GPU, which is the cheapest decode
// a desktop can do; a device that refuses the stream, or a stream whose codec
// has no config for it, falls back to the CPU for this stream alone.
func (s *Stream) openCodec() error {
	cc, err := s.newCodecContext()
	if err != nil {
		return err
	}
	if dev, hwFormat, ok := s.hardwareConfig(); ok {
		s.hwPixelFormat = hwFormat
		cc.SetHardwareDeviceContext(dev)
		cc.SetPixelFormatCallback(s.pickPixelFormat)
		// FFmpeg's Windows hwaccel profile list omits plain Baseline and Extended,
		// so a camera that leaves the constraint flags clear (a very common
		// encoder habit) is refused the GPU even though the device decodes the
		// same bitstream. The flag only widens the profile check; a stream the
		// device really cannot take still fails to initialise and falls back.
		var dict *astiav.Dictionary
		if s.codec.ID() == astiav.CodecIDH264 &&
			(cc.Profile() == astiav.ProfileH264Baseline || cc.Profile() == astiav.ProfileH264Extended) {
			dict = astiav.NewDictionary()
			defer dict.Free()
			_ = dict.Set("hwaccel_flags", "+allow_profile_mismatch", 0)
		}
		if err = cc.Open(s.codec, dict); err == nil {
			s.cc = cc
			s.hwDevice = true
			return nil
		}
		// The device opened but this decoder would not run on it: free the
		// half-open context and rebuild the same decoder without hardware.
		cc.SetPixelFormatCallback(nil)
		cc.Free()
		s.hwFailed = true
		if cc, err = s.newCodecContext(); err != nil {
			return err
		}
	}
	s.hwPixelFormat = astiav.PixelFormatNone
	s.hwDevice = false
	if err := cc.Open(s.codec, nil); err != nil {
		cc.Free()
		return fmt.Errorf("player: open decoder failed: %w", err)
	}
	s.cc = cc
	return nil
}

// newCodecContext allocates a decoder carrying the stream's parameters and, for
// a live pull, the low-delay flag. Hardware settings are the caller's: the
// software retry needs the same decoder without them.
func (s *Stream) newCodecContext() (*astiav.CodecContext, error) {
	cc := astiav.AllocCodecContext(s.codec)
	if cc == nil {
		return nil, errors.New("player: cannot allocate decoder")
	}
	if err := cc.FromCodecParameters(s.video.CodecParameters()); err != nil {
		cc.Free()
		return nil, fmt.Errorf("player: configure decoder failed: %w", err)
	}
	// LOW_DELAY has the decoder emit a picture as soon as it can instead of
	// holding it for reordering; it is what a live low-latency pull wants, and it
	// costs nothing on a stream without B-frames.
	if s.lowLatency.Load() {
		cc.SetFlags(astiav.NewCodecContextFlags(astiav.CodecContextFlagLowDelay))
	}
	return cc, nil
}

// freeCodec releases the decoder context. go-astiav keeps the get_format
// callback in a package map keyed by the C context, so the callback must be
// cleared before the context dies or the entry outlives every stream.
func (s *Stream) freeCodec() {
	if s.cc != nil {
		s.cc.SetPixelFormatCallback(nil)
		s.cc.Free()
		s.cc = nil
	}
}

// fallbackSoftware swaps a failed hardware decoder for a software one on the
// same stream and reports whether the swap worked. Decoding resumes at the next
// keyframe, because the packets already handed to the failed decoder are gone.
func (s *Stream) fallbackSoftware() bool {
	s.hwFailed = true
	s.hwPixelFormat = astiav.PixelFormatNone
	s.freeCodec()
	return s.openCodec() == nil
}

// nextFrame pulls one decoded picture, sending queued or freshly read packets
// until the decoder produces a frame. io.EOF means the stream ended cleanly.
func (s *Stream) nextFrame() (ui.VideoFrame, error) {
	for {
		if s.cc == nil {
			// A failed Rewind freed the decoder without reopening one.
			return ui.VideoFrame{}, errors.New("player: decoder unavailable")
		}
		err := s.cc.ReceiveFrame(s.src)
		if err == nil {
			if s.skipUntil != 0 && s.src.Pts() != astiav.NoPtsValue && s.src.Pts() < s.skipUntil {
				if !s.skipDeadline.IsZero() && time.Now().After(s.skipDeadline) {
					// A live catch-up that never reached its target: the source's
					// timestamps do not follow the wall clock, and dropping pictures
					// any longer would freeze a cell that must stay live.
					s.skipUntil, s.skipping, s.skipDeadline = 0, false, time.Time{}
				} else {
					// A seek lands on a keyframe before the target: drop the pictures
					// between so the resumed play starts where the operator asked.
					s.src.Unref()
					continue
				}
			}
			s.skipping = false
			s.skipDeadline = time.Time{}
			// A hardware decoder hands back a picture the CPU cannot read, so it
			// is copied into the reusable software frame before scaling. A device
			// that opens but cannot deliver pictures, here or on the receive
			// below, is replaced by the CPU decoder once for this stream.
			src := s.src
			if s.hwPixelFormat != astiav.PixelFormatNone && s.src.PixelFormat() == s.hwPixelFormat {
				// A hardware surface is allocated for one size and keeps it: when
				// the stream switches resolution mid-way (an HLS ad followed by the
				// channel), the decoder reports the new size while the old surface
				// keeps delivering pictures at the old one. The CPU decoder rebuilds
				// its buffer per picture, so it takes over from here.
				if s.src.Width() != s.cc.Width() || s.src.Height() != s.cc.Height() {
					s.src.Unref()
					if !s.fallbackSoftware() {
						return ui.VideoFrame{}, errors.New("player: failed to reopen decoder after resolution change")
					}
					continue
				}
				if derr := s.downloadFrame(s.src); derr != nil {
					s.src.Unref()
					if s.fallbackSoftware() {
						continue
					}
					return ui.VideoFrame{}, derr
				}
				s.src.Unref()
				src = s.sw
			}
			f, cerr := s.convert(src)
			if src != s.sw {
				s.src.Unref()
			}
			if cerr != nil {
				return ui.VideoFrame{}, cerr
			}
			return f, nil
		}
		if !errors.Is(err, astiav.ErrEagain) && !errors.Is(err, astiav.ErrEof) {
			// hwDevice covers the decoder that opened on the device but whose
			// get_format fell back to a software format: hwPixelFormat is None
			// then, yet a device error still warrants the CPU decoder.
			if (s.hwPixelFormat != astiav.PixelFormatNone || s.hwDevice) && s.fallbackSoftware() {
				continue
			}
			return ui.VideoFrame{}, fmt.Errorf("player: decode failed: %w", err)
		}
		// The decoder is drained; once the input has ended there is nothing left.
		if !s.sendQueued() {
			if s.eof {
				if !s.flushed {
					// Flush only now, with the queue empty, so the B-frames the
					// decoder still holds are emitted after every packet read.
					s.flushed = true
					if ferr := s.cc.SendPacket(nil); ferr != nil &&
						!errors.Is(ferr, astiav.ErrEof) && !errors.Is(ferr, astiav.ErrEagain) {
						return ui.VideoFrame{}, fmt.Errorf("player: flush decoder failed: %w", ferr)
					}
					continue
				}
				return ui.VideoFrame{}, io.EOF
			}
			if serr := s.readAhead(); serr != nil {
				return ui.VideoFrame{}, serr
			}
		}
	}
}

// nextAudioFrame drives an audio-only stream: it reads a bounded burst of
// packets so the audio sink and any recorder stay fed, then hands back the
// static placeholder picture. There is no video decoder to pace the read, so
// this is the only place the demuxer advances. The burst is bounded like
// readAhead's, and stops early once the sink holds enough sound, so a live
// source is not drained faster than it can be played.
//
// nextAudioFrame 驱动纯音频流：读一批有界的包，让音频输出与录像器保持有料，然后
// 交回静态占位图。这里没有视频解码器来带动读包，所以这是解复用器唯一前进的地方。
// 批量像 readAhead 一样有界，音频缓冲够了就提前停，因此直播源不会被抽得比播放快。
func (s *Stream) nextAudioFrame() (ui.VideoFrame, error) {
	for n := 0; n < maxReadBurst; n++ {
		if s.eof {
			return ui.VideoFrame{}, io.EOF
		}
		if err := s.readPacket(); err != nil {
			return ui.VideoFrame{}, err
		}
		if n > 0 && !s.audioLow() {
			// The sink is supplied; stop reading until the next placeholder
			// frame is due. With no sink audioLow is false, which drains a
			// bounded burst per frame and keeps a recorder moving.
			break
		}
	}
	return ui.VideoFrame{Image: s.img, Duration: s.frameDur}, nil
}

// sendQueued hands the next read-ahead video packet to the decoder, reporting
// false while the queue is empty. A refusal surfaces on the following receive.
func (s *Stream) sendQueued() bool {
	if len(s.vqueue) == 0 {
		return false
	}
	pkt := s.vqueue[0]
	s.vqueue[0] = nil
	s.vqueue = s.vqueue[1:]
	_ = s.cc.SendPacket(pkt)
	pkt.Free()
	return true
}

// readAhead reads packets until the decoder has a video packet to work on and,
// with prefill on, the audio sink holds enough sound to cover the picture. Only
// video packets are kept (cloned); audio goes straight to the sink.
func (s *Stream) readAhead() error {
	for n := 0; n < maxReadBurst; n++ {
		if s.eof {
			return nil
		}
		if len(s.vqueue) >= maxQueuedVideo {
			// A slow decoder fills this queue while the device keeps draining the
			// sound. Packets must keep coming while the sink is low, or the gap
			// between two decoded pictures is heard; the ceiling bounds the clone
			// backlog when the device itself is stalled.
			if !s.audioLow() || len(s.vqueue) >= 2*maxQueuedVideo {
				return nil
			}
		}
		if len(s.vqueue) > 0 && !s.audioLow() {
			return nil
		}
		if err := s.readPacket(); err != nil {
			return err
		}
	}
	return nil
}

// readPacket reads one packet and routes it: audio to the sink, video into the
// read-ahead queue, anything else dropped.
func (s *Stream) readPacket() error {
	s.arm()
	rerr := s.fc.ReadFrame(s.pkt)
	s.deadline.Store(0)
	if rerr != nil {
		if errors.Is(rerr, astiav.ErrEof) {
			// The end is recorded now; the decoder is flushed by nextFrame once
			// the packets already read ahead have been sent, so the tail of the
			// film is never cut off.
			s.eof = true
			return nil
		}
		return fmt.Errorf("player: read frame failed: %w", s.wrapSourceErr(rerr))
	}
	// A recorder attached from the main thread flagged a parameter re-report.
	// Reading the codec parameters here, on the decode loop, is the only safe
	// place: FFmpeg rewrites them in place during ReadFrame. Do it before the
	// packet is fed to the sink so the recorder declares matching tracks.
	// 主线程挂载录像器时置了参数补交标志。只有在解码循环、即此处读编码参数才安全：
	// FFmpeg 在 ReadFrame 内就地改写它们。在包喂给 sink 之前补交，录像器才能声明
	// 与包匹配轨道。
	if s.paramsPending.CompareAndSwap(true, false) {
		s.notifyParams()
	}
	if s.pkt.StreamIndex() != s.streamIndex {
		if s.audioIndex >= 0 && s.pkt.StreamIndex() == s.audioIndex {
			// The recorder sees every audio packet, seek or not: a recording is
			// the stream, not what the operator happened to watch.
			s.feedRecorderAudio(s.pkt)
			s.feedAudio(s.pkt)
		}
		s.pkt.Unref()
		return nil
	}
	// A mid-stream parameter change (an HLS playlist swapping the channel for
	// an ad) updates the track's codec parameters in place; a recorder holding
	// the old extradata would write a broken file. The signature is a codec id
	// plus a few dozen bytes, so it is checked on every video packet.
	// A standalone SEI/AUD access unit carries no picture. Feeding it to the
	// decoder only produces "missing picture in access unit" / "no frame!"
	// warnings and writes a useless sample into a recording. Drop it before
	// either path; a real frame keeps its in-band SEI, which rides with its
	// slices in the same packet and is therefore never dropped.
	// 单独的 SEI/AUD 访问单元不含图像。交给解码器只会刷 "missing picture in
	// access unit" / "no frame!"，还会在录像里写进无用样本。在解码与录像两条
	// 路径之前丢掉；真实帧的内带 SEI 与切片同包，永远不会被误丢。
	if picturelessPacket(s.pkt.Data(), s.video.CodecParameters().CodecID()) {
		s.pkt.Unref()
		return nil
	}
	vcp := s.video.CodecParameters()
	if videoParamsChanged(vcp.CodecID(), vcp.ExtraData(), s.videoSigCodec, s.videoSigExtra) {
		s.videoSigCodec = vcp.CodecID()
		s.videoSigExtra = append(s.videoSigExtra[:0], vcp.ExtraData()...)
		s.notifyParams()
	}
	cp := s.pkt.Clone()
	if cp == nil {
		s.pkt.Unref()
		// Losing a video packet silently would corrupt every following picture
		// until the next keyframe; ending the stream lets the cell reconnect.
		return errors.New("player: failed to clone video packet")
	}
	s.vqueue = append(s.vqueue, cp)
	s.feedRecorder(s.pkt)
	s.pkt.Unref()
	return nil
}

// audioLow reports whether the sink holds less than the prefill asked for. With
// prefill off it is always false, which is the live stream's one-packet read.
// During a seek's skip it is also false: the audio fed there is dropped, so
// racing the demuxer ahead for it would anchor the audio clock at the read-ahead
// position while the picture starts at the seek target, and the sync correction
// would run at its limit forever.
func (s *Stream) audioLow() bool {
	if s.prefill <= 0 || s.skipping {
		return false
	}
	s.audioMu.Lock()
	a := s.audio
	s.audioMu.Unlock()
	if a == nil || a.sink == nil {
		return false
	}
	return a.sink.Buffered() < s.prefill
}

// dropQueued releases the packets read ahead, used by Rewind and by Close.
func (s *Stream) dropQueued() {
	for _, pkt := range s.vqueue {
		if pkt != nil {
			pkt.Free()
		}
	}
	s.vqueue = nil
}

// videoPts converts a duration from the start of the input into the video
// stream's own timestamp, which is what the first picture after a seek must
// reach. The stream's start time is added because a container may begin at a
// non-zero timestamp (MPEG-TS starts around 1.4 s).
func (s *Stream) videoPts(d time.Duration) int64 {
	if s.video == nil {
		return 0
	}
	tb := s.video.TimeBase()
	if tb.Num() <= 0 || tb.Den() <= 0 {
		return 0
	}
	pts := int64(float64(d) / float64(time.Second) * float64(tb.Den()) / float64(tb.Num()))
	if start := s.video.StartTime(); start != astiav.NoPtsValue && start > 0 {
		pts += start
	}
	return pts
}

// convert scales src to RGBA, capping the height when asked, and aliases the
// reusable picture buffer onto the scaled frame. MyGo copies the picture before
// the next Next(), so reusing one buffer is safe.
func (s *Stream) convert(src *astiav.Frame) (ui.VideoFrame, error) {
	s.frameMu.Lock()
	defer s.frameMu.Unlock()
	srcW, srcH, srcFmt := src.Width(), src.Height(), src.PixelFormat()
	dstW, dstH := srcW, srcH
	if mh := int(s.maxHeight.Load()); mh > 0 && srcH > mh {
		dstH = mh
		dstW = srcW * dstH / srcH
		if dstW < 1 {
			dstW = 1
		}
	}
	// The destination size is a pure function of the source size and maxHeight,
	// so both pairs belong to the key: tracking only the source would let a grid
	// resize keep scaling into the size chosen for the previous split.
	if s.sws == nil || s.swsW != srcW || s.swsH != srcH || s.swsFormat != srcFmt ||
		s.swsDstW != dstW || s.swsDstH != dstH {
		if s.sws != nil {
			s.sws.Free()
		}
		// The destination frame is reused, so it still carries the buffer the
		// previous size needed. sws_scale_frame allocates lazily and would keep
		// that buffer, then reject a taller source with "Slice parameters ...
		// invalid" — which is exactly what an HLS ad (3600x1496) followed by the
		// channel (1280x720) triggers. Dropping the buffer lets sws allocate one
		// that matches the new context.
		s.dst.Unref()
		ctx, err := astiav.CreateSoftwareScaleContext(
			srcW, srcH, srcFmt, dstW, dstH, astiav.PixelFormatRgba,
			astiav.NewSoftwareScaleContextFlags(astiav.SoftwareScaleContextFlagBilinear),
		)
		if err != nil {
			return ui.VideoFrame{}, fmt.Errorf("player: create scale context failed: %w", err)
		}
		s.sws, s.swsW, s.swsH, s.swsFormat = ctx, srcW, srcH, srcFmt
		s.swsDstW, s.swsDstH = dstW, dstH
	}
	if err := s.sws.ScaleFrame(src, s.dst); err != nil {
		return ui.VideoFrame{}, fmt.Errorf("player: scale failed: %w", err)
	}
	// av_image_copy_to_buffer with align=1 packs the picture tightly, so the
	// stride is exactly four bytes per pixel. Copying into the reused buffer
	// keeps the per-frame allocation at zero; ToImage would allocate one whole
	// picture per frame and copy twice (once into it, once into mygo's canvas).
	// The size comes from the frame, not from dstW/dstH: the C copy trusts the
	// length it is handed and would write past a shorter buffer.
	w, h := s.dst.Width(), s.dst.Height()
	need := w * h * 4
	if cap(s.pix) < need {
		s.pix = make([]byte, need)
	}
	pix := s.pix[:need]
	if _, err := s.dst.ImageCopyToBuffer(pix, 1); err != nil {
		return ui.VideoFrame{}, fmt.Errorf("player: image conversion failed: %w", err)
	}
	s.img = &image.RGBA{Pix: pix, Stride: 4 * w, Rect: image.Rect(0, 0, w, h)}
	s.decoded.Add(1)
	return ui.VideoFrame{Image: s.img, Duration: s.duration(src)}, nil
}

// duration is how long the frame shows: the gap to the previous presentation
// timestamp when it is sane, otherwise the stream's average frame period. With
// audio playing, the gap is nudged so the picture tracks the audio clock instead
// of drifting away from it, which pure frame-rate pacing cannot prevent. A
// low-latency live stream skips the nudge: its picture must never wait for the
// sound device, even when the two end up a little apart.
func (s *Stream) duration(src *astiav.Frame) time.Duration {
	dur := s.frameDur
	pts := src.Pts()
	tb := s.video.TimeBase()
	valid := pts != astiav.NoPtsValue && tb.Num() > 0 && tb.Den() > 0
	if valid {
		if s.havePts {
			if delta := pts - s.lastPts; delta > 0 {
				d := time.Duration(float64(time.Second) * float64(delta) * float64(tb.Num()) / float64(tb.Den()))
				if d > 0 && d <= time.Second {
					dur = d
				}
			}
		}
		s.lastPts, s.havePts = pts, true
		if !s.videoBaseSet {
			s.videoBasePts, s.videoBaseSet = pts, true
		}
	}
	if valid && !s.lowLatency.Load() {
		if clock, ok := s.audioClock(); ok {
			pos := time.Duration(float64(time.Second) * float64(pts-s.videoBasePts) * float64(tb.Num()) / float64(tb.Den()))
			if pos >= 0 && pos < 24*time.Hour {
				// A positive drift means the picture is ahead of the sound, so it
				// must be held longer. The correction is a fraction of a frame and
				// never more than a fifth, so it stays invisible.
				adj := (pos - clock) / 5
				limit := dur / 5
				if adj > limit {
					adj = limit
				} else if adj < -limit {
					adj = -limit
				}
				dur += adj
			}
		}
	}
	return dur
}

// frameDuration is the fallback frame period from the stream's reported rate,
// defaulting to 25 fps when the node reports none.
func frameDuration(stream *astiav.Stream) time.Duration {
	rate := stream.AvgFrameRate()
	if rate.Num() <= 0 || rate.Den() <= 0 {
		rate = stream.RFrameRate()
	}
	if rate.Num() > 0 && rate.Den() > 0 {
		fps := float64(rate.Num()) / float64(rate.Den())
		if fps > 0 && fps <= 240 {
			return time.Duration(float64(time.Second) / fps)
		}
	}
	return time.Second / 25
}

// free releases every FFmpeg object. It runs once, after the watchdog has
// stopped and any in-flight read has been interrupted. Closing the audio sink
// first also unblocks a Next parked in WritePCM. frameMu keeps a concurrent
// Info/Duration/Size/Snapshot on the main thread from reading a freed context.
func (s *Stream) free() {
	// The recorder outlives the stream (it drains its queue after the decode
	// loop stops), so only the reference is dropped here; its owner closes it.
	s.ClearRecorder()
	s.frameMu.Lock()
	defer s.frameMu.Unlock()
	s.DisableAudio()
	s.dropQueued()
	if s.sws != nil {
		s.sws.Free()
		s.sws = nil
	}
	if s.dst != nil {
		s.dst.Free()
		s.dst = nil
	}
	if s.src != nil {
		s.src.Free()
		s.src = nil
	}
	if s.sw != nil {
		s.sw.Free()
		s.sw = nil
	}
	if s.pkt != nil {
		s.pkt.Free()
		s.pkt = nil
	}
	s.freeCodec()
	if s.fc != nil {
		s.fc.CloseInput()
		s.fc.Free()
		s.fc = nil
	}
	// A custom AVIO is ours to free, and only after the input stopped using it.
	if s.pb != nil {
		s.pb.Free()
		s.pb = nil
	}
	// Detach first so the watchdog and any late caller stop reaching the C
	// object before it is released.
	s.releaseInterrupter()
	s.img, s.pending = nil, nil
	s.video, s.audioStream, s.codec = nil, nil, nil
}
