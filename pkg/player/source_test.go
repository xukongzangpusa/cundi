// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package player

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/asticode/go-astiav"
)

// pipeFixture streams the committed clip through an io.Pipe, the way a puller
// fills a source: FFmpeg sees bytes only and never opens a path or a URL.
func pipeFixture(t *testing.T) io.ReadCloser {
	t.Helper()
	path, err := filepath.Abs("testdata/sample.flv")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pr, pw := io.Pipe()
	go func() {
		if _, err := pw.Write(data); err != nil {
			return
		}
		_ = pw.Close()
	}()
	return pr
}

// TestOpenSourceDecodesFlvPipe is the spike the plan called for: a custom AVIO
// fed by our own bytes decodes the same clip the URL path decodes, and Close
// releases the AVIO context after the input.
func TestOpenSourceDecodesFlvPipe(t *testing.T) {
	s, err := OpenSource(context.Background(), pipeFixture(t), "flv")
	if err != nil {
		t.Fatalf("OpenSource: %v", err)
	}
	defer func() { _ = s.Close() }()

	if w, h := s.Size(); w != 320 || h != 240 {
		t.Fatalf("Size = %dx%d, want 320x240", w, h)
	}
	count := 0
	for {
		f, err := s.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("frame %d: %v", count, err)
		}
		if f.Image == nil || f.Duration <= 0 {
			t.Fatalf("frame %d is incomplete: image=%v duration=%s", count, f.Image != nil, f.Duration)
		}
		count++
		if count > 1000 {
			t.Fatal("decode ran away past 1000 frames")
		}
	}
	if count < 20 {
		t.Fatalf("decoded only %d frames through the custom AVIO, want at least 20", count)
	}
	t.Logf("decoded %d frames through a custom AVIO", count)
}

// TestOpenSourceSmallChunksDecode feeds the clip a few bytes at a time, the way
// a puller's pipe hands over one tag at a time. With a seek callback registered,
// the FLV demuxer believes the input is seekable, jumps ahead to guess a
// duration, and cannot rewind; the open then dies with "Stream not found".
func TestOpenSourceSmallChunksDecode(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "sample.flv"))
	if err != nil {
		t.Fatal(err)
	}
	src := &chunkReader{r: bytes.NewReader(data), max: 3}
	s, err := OpenSource(context.Background(), src, "flv")
	if err != nil {
		t.Fatalf("OpenSource: %v", err)
	}
	defer func() { _ = s.Close() }()
	if w, h := s.Size(); w != 320 || h != 240 {
		t.Fatalf("Size = %dx%d, want 320x240", w, h)
	}
	if _, err := s.Next(); err != nil {
		t.Fatalf("Next: %v", err)
	}
}

type chunkReader struct {
	r   *bytes.Reader
	max int
}

func (c *chunkReader) Read(p []byte) (int, error) {
	if len(p) > c.max {
		p = p[:c.max]
	}
	return c.r.Read(p)
}

func (c *chunkReader) Close() error { return nil }

// TestOpenSourceTimeout: a source that never delivers media must fail on the
// watchdog instead of hanging the caller, even though no FFmpeg callback can
// reach a Go read.
func TestOpenSourceTimeout(t *testing.T) {
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()

	start := time.Now()
	s, err := OpenSource(context.Background(), pr, "flv", WithTimeout(300*time.Millisecond))
	elapsed := time.Since(start)
	if err == nil {
		_ = s.Close()
		t.Fatal("want an error from a source that never delivers")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("watchdog did not fire in time: %s (err=%v)", elapsed, err)
	}
}

// TestOpenSourceContextCancelled: closing the source on cancel is what unblocks
// an open parked in the puller.
func TestOpenSourceContextCancelled(t *testing.T) {
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		s, err := OpenSource(ctx, pr, "flv", WithTimeout(10*time.Second))
		if err == nil {
			_ = s.Close()
		}
		done <- err
	}()
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("OpenSource error = %v, want context.Canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancelling the context did not interrupt the open")
	}
}

// TestOpenSourceRejectsUnknownFormat checks a bad demuxer name fails before any
// read and still closes the caller's source.
func TestOpenSourceRejectsUnknownFormat(t *testing.T) {
	src := &closeCounter{Reader: eofReader{}}
	if _, err := OpenSource(context.Background(), src, "no-such-format"); err == nil {
		t.Fatal("want an error for an unknown input format")
	}
	if !src.closed {
		t.Fatal("rejecting the format left the source open")
	}
}

// TestOpenSourceRequiresSource keeps the nil case from panicking.
func TestOpenSourceRequiresSource(t *testing.T) {
	if _, err := OpenSource(context.Background(), nil, "flv"); err == nil {
		t.Fatal("want an error for a nil source")
	}
}

// TestOpenSurvivesResolutionAndAudioRateChange mirrors the HLS discontinuity
// that froze playback: the ad is 320x240 with 44.1 kHz stereo audio and the
// channel that follows is 160x120 with 8 kHz mono. The reused scale and resample
// contexts must be rebuilt for the new stream instead of failing on it.
func TestOpenSurvivesResolutionAndAudioRateChange(t *testing.T) {
	sink := newFakeSink()
	s, err := Open(context.Background(), "testdata/switch.ts", WithAudio(sink))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = s.Close() }()
	if w, h := s.Size(); w != 320 || h != 240 {
		t.Fatalf("initial size = %dx%d, want 320x240", w, h)
	}

	frames, switched := 0, false
	var pcmAtSwitch int
	for {
		if _, err := s.Next(); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Fatalf("frame %d: %v", frames, err)
		}
		frames++
		if !switched {
			if w, h := s.Size(); w == 160 && h == 120 {
				switched = true
				pcmAtSwitch, _ = sink.snapshot()
			}
		}
		if frames > 200 {
			t.Fatal("decode ran past 200 frames")
		}
	}
	if !switched {
		t.Fatal("the source never switched to the second resolution")
	}
	if frames < 40 {
		t.Fatalf("decoded %d frames, want both halves of the fixture", frames)
	}
	if n, _ := sink.snapshot(); n <= pcmAtSwitch {
		t.Fatalf("audio stopped at the track change: %d bytes before, %d after", pcmAtSwitch, n)
	}
}

// TestWrapSourceErrRestoresPullReason: AVIO maps any non-EOF Go error to
// AVERROR_UNKNOWN and drops its text. The player keeps the puller's error so
// the log names the reason instead of only "Unknown error occurred".
func TestWrapSourceErrRestoresPullReason(t *testing.T) {
	cause := errors.New("pull: RTSP connection ended: EOF")
	s := &Stream{sourceErr: cause}
	got := s.wrapSourceErr(astiav.ErrUnknown)
	if !errors.Is(got, astiav.ErrUnknown) || !errors.Is(got, cause) {
		t.Fatalf("wrapSourceErr = %v, want both AVERROR_UNKNOWN and %v", got, cause)
	}
	if s.wrapSourceErr(astiav.ErrEof) != astiav.ErrEof {
		t.Fatal("wrapSourceErr should leave EOF alone")
	}
}

// TestReadSourceKeepsErrorAfterData: a reader may return bytes and an error in
// the same call. The AVIO callback drops the bytes when the Go read reports an
// error, so readSource must hand over the bytes first and surface the error on
// the next call instead of swallowing it.
func TestReadSourceKeepsErrorAfterData(t *testing.T) {
	boom := errors.New("boom")
	s := &Stream{input: &dataErrReader{data: []byte("abc"), err: boom}}
	buf := make([]byte, 8)
	n, err := s.readSource(buf)
	if n != 3 || err != nil || string(buf[:n]) != "abc" {
		t.Fatalf("first read = %d, %v, %q; want 3, nil, abc", n, err, buf[:n])
	}
	n, err = s.readSource(buf)
	if n != 0 || !errors.Is(err, boom) {
		t.Fatalf("second read = %d, %v; want 0, boom", n, err)
	}
	// The held error is delivered once; a later read asks the reader again.
	if _, err = s.readSource(buf); !errors.Is(err, io.EOF) {
		t.Fatalf("third read err = %v, want EOF", err)
	}
}

type dataErrReader struct {
	data []byte
	err  error
	done bool
}

func (r *dataErrReader) Read(b []byte) (int, error) {
	if r.done {
		return 0, io.EOF
	}
	r.done = true
	return copy(b, r.data), r.err
}

func (r *dataErrReader) Close() error { return nil }

type eofReader struct{}

func (eofReader) Read([]byte) (int, error) { return 0, io.EOF }

type closeCounter struct {
	io.Reader
	closed bool
}

func (c *closeCounter) Close() error {
	c.closed = true
	return nil
}

// TestSnapshotCopiesCurrentPicture proves a still can be taken while the decoder
// runs: Snapshot hands out a private copy of the latest picture, and painting
// over that copy does not touch the buffer the decoder reuses.
func TestSnapshotCopiesCurrentPicture(t *testing.T) {
	s, err := OpenSource(context.Background(), pipeFixture(t), "flv")
	if err != nil {
		t.Fatalf("OpenSource: %v", err)
	}
	defer func() { _ = s.Close() }()
	snap := s.Snapshot()
	if snap == nil {
		t.Fatal("Snapshot = nil after a successful open")
	}
	if w, h := snap.Rect.Dx(), snap.Rect.Dy(); w != 320 || h != 240 {
		t.Fatalf("snapshot = %dx%d, want 320x240", w, h)
	}
	snap.Pix[0] ^= 0xff
	if again := s.Snapshot(); again.Pix[0] == snap.Pix[0] {
		t.Fatal("Snapshot aliases the decoder's picture buffer")
	}
	if _, err := s.Next(); err != nil && !errors.Is(err, io.EOF) {
		t.Fatalf("next frame: %v", err)
	}
	if s.Snapshot() == nil {
		t.Fatal("Snapshot = nil after the decoder produced another frame")
	}
}
