// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package player

import (
	"errors"
	"fmt"
	"time"

	"github.com/asticode/go-astiav"
)

// AudioSink is where a Stream plays the audio it decodes: interleaved 16-bit
// stereo PCM at SampleRate. internal/audio's waveOut device implements it, and
// tests use a recording fake.
//
// A muted sink still consumes PCM; that keeps the audio clock running, so
// muting and unmuting never rebuilds a decoder.
type AudioSink interface {
	SampleRate() int
	// WritePCM queues PCM and reports how many bytes it accepted. A
	// drop-when-full device accepts less than it is handed (possibly zero);
	// the player rolls the unaccepted sound out of its audio clock.
	WritePCM(p []byte) (int, error)
	Buffered() time.Duration
	SetMuted(bool)
	Muted() bool
	Close() error
}

// WithAudio decodes the stream's audio track and plays it through sink. Without
// this option no audio decoder, resampler or output handle is created at all,
// which is what the player page's global audio switch relies on.
func WithAudio(sink AudioSink) Option {
	return func(s *Stream) { s.audioSink = sink }
}

// audioChain is the decoder, resampler and buffers of one audio track. It
// exists only while audio output is enabled; EnableAudio/DisableAudio create and
// free it, so turning audio off really releases everything.
type audioChain struct {
	// owner is the stream this chain plays for, so a timestamp jump can
	// restart the video sync anchor along with the audio clock.
	owner  *Stream
	sink   AudioSink
	stream *astiav.Stream
	cc     *astiav.CodecContext
	swr    *astiav.SoftwareResampleContext
	src    *astiav.Frame
	dst    *astiav.Frame

	// inRate/inLayout/inFormat describe the input the resampler was built for, so
	// a mid-stream audio track change rebuilds it instead of failing every frame.
	inRate   int
	inLayout string
	inFormat astiav.SampleFormat

	// frame and pcm are reuse buffers: frame is where the resampler's output is
	// copied, pcm accumulates the frames of one packet. Neither allocates once
	// warmed up; the sink copies what it is handed, so both survive the write.
	frame []byte
	pcm   []byte

	basePts int64
	baseSet bool
	// end is how much audio has been decoded, relative to basePts, measured
	// against the sink's clock rather than wall time.
	end time.Duration
}

// EnableAudio starts playing the stream's audio through sink. It is safe to call
// while Next is decoding; the chain is created from the track parameters the
// demuxer already found, so no stream restart is needed. Passing a nil sink or
// enabling a stream without audio closes sink and returns an error.
func (s *Stream) EnableAudio(sink AudioSink) error {
	if sink == nil {
		return errors.New("player: audio sink must not be nil")
	}
	s.audioMu.Lock()
	defer s.audioMu.Unlock()
	if s.closed.Load() {
		_ = sink.Close()
		return ErrClosed
	}
	if s.audioStream == nil {
		_ = sink.Close()
		return ErrNoAudio
	}
	if s.audio != nil {
		// Swapping sinks keeps the decoder: the same PCM just goes elsewhere.
		_ = s.audio.sink.Close()
		s.audio.sink = sink
		return nil
	}
	a, err := s.newAudioChain(sink)
	if err != nil {
		_ = sink.Close()
		return err
	}
	s.audio = a
	return nil
}

// DisableAudio stops playback and releases the decoder, resampler and the sink.
// Audio packets keep flowing through the demuxer and are simply dropped, so the
// video never stalls and re-enabling starts from the current position.
func (s *Stream) DisableAudio() {
	s.audioMu.Lock()
	defer s.audioMu.Unlock()
	s.freeAudio()
}

// AudioEnabled reports whether an audio chain is currently running.
func (s *Stream) AudioEnabled() bool {
	s.audioMu.Lock()
	defer s.audioMu.Unlock()
	return s.audio != nil
}

func (s *Stream) newAudioChain(sink AudioSink) (*audioChain, error) {
	codec := astiav.FindDecoder(s.audioStream.CodecParameters().CodecID())
	if codec == nil {
		return nil, errors.New("player: no audio decoder available")
	}
	cc := astiav.AllocCodecContext(codec)
	if cc == nil {
		return nil, errors.New("player: cannot allocate audio decoder")
	}
	if err := cc.FromCodecParameters(s.audioStream.CodecParameters()); err != nil {
		cc.Free()
		return nil, fmt.Errorf("player: configure audio decoder failed: %w", err)
	}
	if err := cc.Open(codec, nil); err != nil {
		cc.Free()
		return nil, fmt.Errorf("player: open audio decoder failed: %w", err)
	}
	// The resampler is created lazily in convert, which knows the input frame's
	// actual rate and layout; an HLS discontinuity can change them mid-stream.
	src, dst := astiav.AllocFrame(), astiav.AllocFrame()
	if src == nil || dst == nil {
		if src != nil {
			src.Free()
		}
		if dst != nil {
			dst.Free()
		}
		cc.Free()
		return nil, errors.New("player: cannot allocate audio buffer")
	}
	return &audioChain{
		owner:  s,
		sink:   sink,
		stream: s.audioStream,
		cc:     cc,
		src:    src,
		dst:    dst,
	}, nil
}

// freeAudio releases the chain and closes its sink. Callers hold audioMu.
func (s *Stream) freeAudio() {
	a := s.audio
	if a == nil {
		return
	}
	s.audio = nil
	if a.src != nil {
		a.src.Free()
	}
	if a.dst != nil {
		a.dst.Free()
	}
	if a.swr != nil {
		a.swr.Free()
	}
	if a.cc != nil {
		a.cc.Free()
	}
	if a.sink != nil {
		_ = a.sink.Close()
	}
}

// feedAudio decodes one audio packet and writes its PCM to the sink. The write
// happens outside audioMu: WritePCM blocks while the device is full, and holding
// the lock there would freeze a switch toggle or a mute click.
func (s *Stream) feedAudio(pkt *astiav.Packet) {
	if s.skipping {
		// After a seek the demuxer starts at a keyframe before the target; the
		// pictures in between are dropped, so their sound must not play either.
		return
	}
	s.audioMu.Lock()
	a := s.audio
	if a == nil {
		s.audioMu.Unlock()
		return
	}
	// a.pcm is the chain's own accumulation buffer: a packet holds a handful of
	// frames and audio is fed ~43 times a second, so neither the resample nor
	// the accumulation should allocate. The sink queues (copies) what it is
	// given, which is what makes reusing the buffer after the write safe.
	a.pcm = a.pcm[:0]
	if err := a.cc.SendPacket(pkt); err != nil &&
		!errors.Is(err, astiav.ErrEagain) && !errors.Is(err, astiav.ErrEof) {
		s.audioMu.Unlock()
		return
	}
	for {
		if err := a.cc.ReceiveFrame(a.src); err != nil {
			break
		}
		b, cerr := a.convert(a.src)
		a.src.Unref()
		if cerr != nil {
			a.pcm = a.pcm[:0]
			break
		}
		a.pcm = append(a.pcm, b...)
	}
	sink := a.sink
	pcm := a.pcm
	s.audioMu.Unlock()
	if len(pcm) > 0 {
		// A closed device answers with ErrClosed; the chain is gone anyway.
		n, _ := sink.WritePCM(pcm)
		if n < len(pcm) {
			// A drop-when-full device discarded the surplus of a burst. The
			// clock must not count sound that was never queued, or it stays
			// permanently ahead of what is heard once dropping stops. PCM is
			// 16-bit stereo: four bytes per sample at the sink's rate.
			dropped := time.Duration(len(pcm)-n) * time.Second / time.Duration(4*sink.SampleRate())
			s.audioMu.Lock()
			if s.audio == a {
				a.end -= dropped
				if a.end < 0 {
					a.end = 0
				}
			}
			s.audioMu.Unlock()
		}
	}
}

// convert resamples one decoded frame to the sink's format. The destination
// frame is released first so swr allocates exactly the output it produces
// instead of leaving samples behind in its own buffer.
func (a *audioChain) convert(src *astiav.Frame) ([]byte, error) {
	// A discontinuity in an HLS playlist can change the audio track's rate,
	// layout or sample format mid-stream (the demo's ad is 44.1 kHz stereo and
	// the channel is 8 kHz mono). A resampler built for the old input answers
	// AVERROR_INPUT_CHANGED for every frame, so rebuild it for the new one
	// instead of letting the sound die at the seam.
	rate, layout, format := src.SampleRate(), src.ChannelLayout().String(), src.SampleFormat()
	if a.swr == nil || a.inRate != rate || a.inLayout != layout || a.inFormat != format {
		if a.swr != nil {
			a.swr.Free()
		}
		a.swr = astiav.AllocSoftwareResampleContext()
		if a.swr == nil {
			return nil, errors.New("player: cannot allocate resampler")
		}
		a.inRate, a.inLayout, a.inFormat = rate, layout, format
	}
	a.dst.Unref()
	a.dst.SetSampleRate(a.sink.SampleRate())
	a.dst.SetSampleFormat(astiav.SampleFormatS16)
	a.dst.SetChannelLayout(astiav.ChannelLayoutStereo)
	if err := a.swr.ConvertFrame(src, a.dst); err != nil {
		return nil, fmt.Errorf("player: resample audio failed: %w", err)
	}
	n := a.dst.NbSamples()
	if n <= 0 {
		return nil, nil
	}
	// The length comes from the frame, not from a count worked out here:
	// SamplesCopyToBuffer trusts the buffer it is handed and would write past a
	// shorter one. align=1 means packed, so there is no tail padding to reserve.
	need, err := a.dst.SamplesBufferSize(1)
	if err != nil {
		return nil, fmt.Errorf("player: compute PCM size failed: %w", err)
	}
	if cap(a.frame) < need {
		a.frame = make([]byte, need)
	}
	b := a.frame[:need]
	if _, err := a.dst.SamplesCopyToBuffer(b, 1); err != nil {
		return nil, fmt.Errorf("player: read PCM failed: %w", err)
	}
	a.advance(src, n)
	return b, nil
}

// advance moves the audio clock to the end of this frame, using the frame's own
// timestamp when it has one and counting samples otherwise.
func (a *audioChain) advance(src *astiav.Frame, nsamples int) {
	played := time.Duration(nsamples) * time.Second / time.Duration(a.sink.SampleRate())
	tb := a.stream.TimeBase()
	pts := src.Pts()
	if pts == astiav.NoPtsValue || tb.Num() <= 0 || tb.Den() <= 0 {
		a.end += played
		return
	}
	if !a.baseSet {
		a.basePts, a.baseSet = pts, true
	}
	pos := time.Duration(float64(time.Second) * float64(pts-a.basePts) * float64(tb.Num()) / float64(tb.Den()))
	if pos < 0 || pos > 24*time.Hour {
		// A timestamp jump (HLS discontinuity) restarts the clock rather than
		// shoving the video hours away from the audio. The video sync anchor
		// restarts with it: left on the old timeline, the picture would chase
		// the restarted clock at the correction's limit forever.
		a.basePts, a.baseSet, a.end = pts, true, played
		if a.owner != nil {
			a.owner.videoBaseSet = false
		}
		return
	}
	if end := pos + played; end > a.end {
		a.end = end
	}
}

// audioClock is where the audio is being heard right now: what has been decoded
// minus what the device still holds. The bool is false until the first frame has
// been decoded.
func (s *Stream) audioClock() (time.Duration, bool) {
	s.audioMu.Lock()
	defer s.audioMu.Unlock()
	a := s.audio
	if a == nil || !a.baseSet {
		return 0, false
	}
	pos := a.end - a.sink.Buffered()
	if pos < 0 {
		pos = 0
	}
	return pos, true
}

// resetAudioClock makes Rewind start the audio timeline over. AAC frames carry
// no inter-frame state, so the decoder itself is kept; the resampler's held
// samples and the device's queued sound are from before the seek and go.
func (s *Stream) resetAudioClock() {
	s.audioMu.Lock()
	defer s.audioMu.Unlock()
	a := s.audio
	if a == nil {
		return
	}
	a.baseSet, a.end, a.basePts = false, 0, 0
	if a.swr != nil {
		a.swr.Free()
		a.swr = nil
	}
	if f, ok := a.sink.(interface{ Flush() }); ok {
		f.Flush()
	}
}
