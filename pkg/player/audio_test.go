// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package player

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// fakeSink records the PCM it is given so the tests can prove audio was decoded
// without touching a sound card.
type fakeSink struct {
	mu     sync.Mutex
	rate   int
	pcm    []byte
	closed bool
	muted  bool
}

func newFakeSink() *fakeSink { return &fakeSink{rate: 48000} }

func (f *fakeSink) SampleRate() int { return f.rate }

func (f *fakeSink) WritePCM(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return 0, errors.New("fake sink closed")
	}
	f.pcm = append(f.pcm, p...)
	return len(p), nil
}

func (f *fakeSink) Buffered() time.Duration { return 0 }

func (f *fakeSink) SetMuted(m bool) {
	f.mu.Lock()
	f.muted = m
	f.mu.Unlock()
}

func (f *fakeSink) Muted() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.muted
}

func (f *fakeSink) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

func (f *fakeSink) snapshot() (int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.pcm), f.closed
}

func avFixture(t *testing.T, opts ...Option) *Stream {
	t.Helper()
	path, err := filepath.Abs("testdata/av.flv")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(context.Background(), path, opts...)
	if err != nil {
		t.Fatalf("open av fixture: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// drainFrames reads until EOF, bounded so a broken decoder cannot hang the test.
func drainFrames(t *testing.T, s *Stream) int {
	t.Helper()
	n := 0
	for {
		if _, err := s.Next(); err != nil {
			if errors.Is(err, io.EOF) {
				return n
			}
			t.Fatalf("frame %d: %v", n, err)
		}
		n++
		if n > 300 {
			t.Fatal("decode ran past 300 frames")
		}
	}
}

// TestWithAudioPlaysDecodedPCM proves the audio track reaches the sink: the clip
// is two seconds of 48 kHz stereo, so the PCM is roughly 2*48000*4 bytes with a
// 16-bit stereo sample every four bytes.
func TestWithAudioPlaysDecodedPCM(t *testing.T) {
	sink := newFakeSink()
	s := avFixture(t, WithAudio(sink))
	if !s.AudioEnabled() {
		t.Fatal("AudioEnabled() = false with a sink and an audio track")
	}
	frames := drainFrames(t, s)
	got, closed := sink.snapshot()
	if got == 0 {
		t.Fatalf("decoded %d frames but wrote no PCM", frames)
	}
	samples := got / 4
	if samples < 48000 || samples > 48000*3 {
		t.Fatalf("wrote %d stereo samples, want about 96000 for a 2 s clip", samples)
	}
	if closed {
		t.Fatal("sink was closed while the stream was still open")
	}
}

// TestAudioDisabledSkipsDecoder: opening the same clip without WithAudio must not
// create the chain, and the sink passed to WithAudio must be closed when the
// track has no audio.
func TestAudioDisabledSkipsDecoder(t *testing.T) {
	s := avFixture(t)
	if s.AudioEnabled() {
		t.Fatal("audio chain exists without WithAudio")
	}
	drainFrames(t, s)

	noAudio := newFakeSink()
	path, err := filepath.Abs("testdata/sample.flv")
	if err != nil {
		t.Fatal(err)
	}
	v, err := Open(context.Background(), path, WithAudio(noAudio))
	if err != nil {
		t.Fatalf("open silent fixture: %v", err)
	}
	defer func() { _ = v.Close() }()
	if _, closed := noAudio.snapshot(); !closed {
		t.Fatal("sink was not closed for a stream without an audio track")
	}
	if v.AudioEnabled() {
		t.Fatal("audio chain was created for a stream without audio")
	}
}

// TestEnableDisableAudio covers the player page's global switch: the chain is
// created on demand, plays, and is fully released again.
func TestEnableDisableAudio(t *testing.T) {
	s := avFixture(t)
	for i := 0; i < 5; i++ {
		if _, err := s.Next(); err != nil {
			t.Fatal(err)
		}
	}
	if s.AudioEnabled() {
		t.Fatal("audio started without being enabled")
	}
	sink := newFakeSink()
	if err := s.EnableAudio(sink); err != nil {
		t.Fatalf("EnableAudio: %v", err)
	}
	drainFrames(t, s)
	if n, _ := sink.snapshot(); n == 0 {
		t.Fatal("EnableAudio wrote no PCM")
	}
	s.DisableAudio()
	if s.AudioEnabled() {
		t.Fatal("audio still enabled after DisableAudio")
	}
	if _, closed := sink.snapshot(); !closed {
		t.Fatal("DisableAudio left the sink open")
	}
}

// TestEnableAudioWithoutTrack reports the failure instead of silently doing
// nothing, and closes the sink the caller handed over.
func TestEnableAudioWithoutTrack(t *testing.T) {
	path, err := filepath.Abs("testdata/sample.flv")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	sink := newFakeSink()
	if err := s.EnableAudio(sink); err == nil {
		t.Fatal("EnableAudio succeeded on a stream without audio")
	}
	if _, closed := sink.snapshot(); !closed {
		t.Fatal("failed EnableAudio left the sink open")
	}
}
