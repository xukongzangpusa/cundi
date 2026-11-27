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
	"testing"
	"time"

	"github.com/asticode/go-astiav"
)

// TestLowLatencyDemuxSkipsFPSProbe checks the live path asks the demuxer to skip
// the frame-rate estimate, and that a file keeps FFmpeg's defaults.
func TestLowLatencyDemuxSkipsFPSProbe(t *testing.T) {
	live, err := newStream(WithLowLatency())
	if err != nil {
		t.Fatal(err)
	}
	liveDict := astiav.NewDictionary()
	defer liveDict.Free()
	live.applyLowLatencyDemux(liveDict)
	if e := liveDict.Get("fpsprobesize", nil, 0); e == nil || e.Value() != "0" {
		t.Fatalf("live fpsprobesize = %v, want 0", e)
	}

	file, err := newStream()
	if err != nil {
		t.Fatal(err)
	}
	fileDict := astiav.NewDictionary()
	defer fileDict.Free()
	file.applyLowLatencyDemux(fileDict)
	if e := fileDict.Get("fpsprobesize", nil, 0); e != nil {
		t.Fatalf("file fpsprobesize = %q, want no option", e.Value())
	}
}

// TestOpenSourceLowLatencyDecodes proves the low-latency demuxer and decoder
// flags still open the same clip: a live pull must not trade its picture for
// the shorter path.
func TestOpenSourceLowLatencyDecodes(t *testing.T) {
	s, err := OpenSource(context.Background(), pipeFixture(t), "flv", WithLowLatency())
	if err != nil {
		t.Fatalf("OpenSource: %v", err)
	}
	defer func() { _ = s.Close() }()
	if w, h := s.Size(); w != 320 || h != 240 {
		t.Fatalf("Size = %dx%d, want 320x240", w, h)
	}
	if _, err := s.Next(); err != nil && err != io.EOF {
		t.Fatalf("next frame: %v", err)
	}
}

// countAfterPause opens a stream, takes its first picture, and counts what Next
// still delivers after the cell sat unshown for pause.
func countAfterPause(t *testing.T, open func() (*Stream, error), pause time.Duration) int {
	t.Helper()
	s, err := open()
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = s.Close() }()
	if _, err := s.Next(); err != nil && !errors.Is(err, io.EOF) {
		t.Fatalf("first frame: %v", err)
	}
	if pause > 0 {
		time.Sleep(pause)
	}
	n := 0
	for {
		if _, err := s.Next(); err != nil {
			if errors.Is(err, io.EOF) {
				return n
			}
			t.Fatalf("frame %d: %v", n, err)
		}
		n++
		if n > 10000 {
			t.Fatal("decode ran past 10000 frames")
		}
	}
}

// TestLiveStreamSkipsBacklogAfterPause covers the accumulated delay of a live
// cell: while its window does not draw it the puller keeps filling the socket,
// and the pictures waiting there must be dropped rather than played in real
// time, which would keep the cell behind the live edge for good.
func TestLiveStreamSkipsBacklogAfterPause(t *testing.T) {
	t.Parallel()
	live := func() (*Stream, error) {
		return OpenSource(context.Background(), pipeFixture(t), "flv", WithLowLatency())
	}
	full := countAfterPause(t, live, 0)
	paused := countAfterPause(t, live, liveResumeGap+200*time.Millisecond)
	if paused >= full {
		t.Fatalf("a paused live cell kept %d of %d pictures, want the buffered ones dropped", paused, full)
	}
}

// TestLocalFileKeepsItsFramesAfterPause is the other half of the rule: a file
// resumed after a pause keeps playing from its own place, so the catch-up must
// never touch it.
func TestLocalFileKeepsItsFramesAfterPause(t *testing.T) {
	t.Parallel()
	path, err := filepath.Abs("testdata/sample.flv")
	if err != nil {
		t.Fatal(err)
	}
	open := func() (*Stream, error) { return Open(context.Background(), path) }
	full := countAfterPause(t, open, 0)
	paused := countAfterPause(t, open, liveResumeGap+200*time.Millisecond)
	if paused != full {
		t.Fatalf("a paused file kept %d of %d pictures, want every one", paused, full)
	}
}
