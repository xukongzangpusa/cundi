// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package player

import (
	"context"
	"errors"
	"github.com/xukongzangpusa/cundi/pkg/record"
	"io"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/asticode/go-astiav"
)

// audioOnlyFixture opens the audio-only clip: one AAC track and no video.
func audioOnlyFixture(t *testing.T, opts ...Option) *Stream {
	t.Helper()
	path, err := filepath.Abs("testdata/audio-only.flv")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(context.Background(), path, opts...)
	if err != nil {
		t.Fatalf("open audio-only fixture: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// countingSink is a fake sink that only counts bytes, used where the test
// needs to prove PCM was produced but does not inspect its content.
type countingSink struct {
	mu sync.Mutex
	n  int
}

func (c *countingSink) SampleRate() int { return 48000 }
func (c *countingSink) WritePCM(p []byte) (int, error) {
	c.mu.Lock()
	c.n += len(p)
	c.mu.Unlock()
	return len(p), nil
}
func (c *countingSink) Buffered() time.Duration { return 0 }
func (c *countingSink) SetMuted(bool)           {}
func (c *countingSink) Muted() bool             { return false }
func (c *countingSink) Close() error            { return nil }
func (c *countingSink) bytes() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

// captureSink records every parameter report and packet the stream feeds it,
// so the test can prove an audio-only stream reaches a recorder at all.
type captureSink struct {
	mu     sync.Mutex
	params []record.CodecParams
	video  int
	audio  int
}

func (c *captureSink) WriteVideo(pkt *astiav.Packet) {
	c.mu.Lock()
	c.video++
	c.mu.Unlock()
}
func (c *captureSink) WriteAudio(pkt *astiav.Packet) {
	c.mu.Lock()
	c.audio++
	c.mu.Unlock()
}
func (c *captureSink) ParamsChanged(p record.CodecParams) {
	c.mu.Lock()
	c.params = append(c.params, p)
	c.mu.Unlock()
}
func (c *captureSink) Close() error { return nil }
func (c *captureSink) counts() (int, int, []record.CodecParams) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.audio, c.video, append([]record.CodecParams(nil), c.params...)
}

// TestAudioOnlyOpensAndShowsPlaceholder is the regression for the old probe,
// which refused any stream without a video track. An audio-only source must
// open, report no video and a real audio track, and hand the view a picture
// so it can occupy a cell.
func TestAudioOnlyOpensAndShowsPlaceholder(t *testing.T) {
	s := audioOnlyFixture(t)
	if !s.audioOnly {
		t.Fatal("audio-only clip was not opened in audio-only mode")
	}
	if s.video != nil {
		t.Fatal("audio-only clip has a video stream")
	}
	if s.audioStream == nil {
		t.Fatal("audio-only clip has no audio stream")
	}
	info := s.Info()
	if info.HasAudio == false || info.Audio.Codec == "" {
		t.Fatalf("Info() lost the audio track: %+v", info)
	}
	frame, err := s.Next()
	if err != nil {
		t.Fatalf("first Next: %v", err)
	}
	if frame.Image == nil {
		t.Fatal("first frame has no placeholder picture")
	}
	if w, h := s.Size(); w <= 0 || h <= 0 {
		t.Fatalf("Size() = %dx%d, want a nonempty placeholder", w, h)
	}
	if shot := s.Snapshot(); shot == nil {
		t.Fatal("Snapshot() of the placeholder is nil")
	}
}

// TestAudioOnlyDrainsAndPlaysPCM proves the demuxer advances without a video
// decoder: reading placeholder frames decodes the audio track into the sink,
// then ends cleanly at EOF.
func TestAudioOnlyDrainsAndPlaysPCM(t *testing.T) {
	sink := &countingSink{}
	s := audioOnlyFixture(t, WithAudio(sink))
	if !s.AudioEnabled() {
		t.Fatal("AudioEnabled() = false for an audio-only stream with a sink")
	}
	frames := 0
	for {
		if _, err := s.Next(); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Fatalf("frame %d: %v", frames, err)
		}
		frames++
		if frames > 200 {
			t.Fatal("audio-only frame loop did not reach EOF")
		}
	}
	if frames < 2 {
		t.Fatalf("only %d placeholder frames before EOF", frames)
	}
	if got := sink.bytes(); got == 0 {
		t.Fatal("audio-only stream wrote no PCM to the sink")
	}
}

// TestAudioOnlyFeedsRecorder proves the previously-unreachable audio-only
// recording path now runs: parameters with Video==0 reach the sink and every
// demuxed audio packet is handed to it, while no video packet is invented.
func TestAudioOnlyFeedsRecorder(t *testing.T) {
	cap := &captureSink{}
	s := audioOnlyFixture(t)
	s.SetRecorder(cap)
	for i := 0; i < 20; i++ {
		if _, err := s.Next(); err != nil && !errors.Is(err, io.EOF) {
			t.Fatalf("frame %d: %v", i, err)
		}
	}
	audio, video, params := cap.counts()
	if audio == 0 {
		t.Fatal("recorder got no audio packets from an audio-only stream")
	}
	if video != 0 {
		t.Fatalf("recorder got %d video packets from an audio-only stream", video)
	}
	if len(params) == 0 {
		t.Fatal("recorder got no parameter report")
	}
	last := params[len(params)-1]
	if last.Video != 0 {
		t.Fatalf("reported video codec %s, want zero for audio-only", last.Video)
	}
	if last.Audio == 0 {
		t.Fatal("parameter report has no audio codec")
	}
}

// TestAudioOnlyRewind replays an audio-only clip: Rewind must not try to reopen
// a video decoder that never existed, and the clip must play again to EOF.
func TestAudioOnlyRewind(t *testing.T) {
	s := audioOnlyFixture(t)
	for i := 0; i < 5; i++ {
		if _, err := s.Next(); err != nil {
			t.Fatalf("first pass frame %d: %v", i, err)
		}
	}
	if err := s.Rewind(); err != nil {
		t.Fatalf("Rewind on an audio-only stream: %v", err)
	}
	frame, err := s.Next()
	if err != nil {
		t.Fatalf("first frame after Rewind: %v", err)
	}
	if frame.Image == nil {
		t.Fatal("no placeholder after Rewind")
	}
}
