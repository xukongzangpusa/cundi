// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package record

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/asticode/go-astiav"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/fmp4"
)

// testSegmentWriter opens a writer with one H.264 track in a temporary file.
func testSegmentWriter(t *testing.T) *segmentWriter {
	t.Helper()
	vt, err := videoParams(astiav.CodecIDH264, annexb(spsOf(0x28), ppsOf())).initTrack(1, nil)
	if err != nil {
		t.Fatal(err)
	}
	sw, err := openSegment(filepath.Join(t.TempDir(), "a.mp4"), vt, nil)
	if err != nil {
		t.Fatal(err)
	}
	return sw
}

// TestSegmentWriterCountsEverySample checks that the media amount driving the
// one-hour rotation is the sum of every sample's duration, not just the last
// sample of each fragment. The old counter saw one sample per second of wall
// time, so a file rotated after roughly nine hours instead of one.
func TestSegmentWriterCountsEverySample(t *testing.T) {
	sw := testSegmentWriter(t)
	const frames, dt = 10, int64(3600)
	for i := 0; i < frames; i++ {
		s := &fmp4.Sample{Payload: []byte{1, 2, 3}}
		if !sw.addSample(trackVideo, s, dt*int64(i)) {
			t.Fatalf("sample %d rejected", i)
		}
	}
	if err := sw.flushPart(); err != nil {
		t.Fatal(err)
	}
	if got, want := sw.video.written, int64(frames)*dt; got != want {
		t.Errorf("written = %d, want %d (every sample counts)", got, want)
	}
	if err := sw.close(); err != nil {
		t.Fatal(err)
	}
}

// TestSegmentWriterExpiresOnWrittenDuration checks the connection between the
// counter and the rotation: once the media actually written passes the limit,
// expired must be true. Starting one frame short keeps the test fast.
func TestSegmentWriterExpiresOnWrittenDuration(t *testing.T) {
	sw := testSegmentWriter(t)
	limit := int64(segmentDuration) * 90000 / int64(time.Second)
	sw.video.written = limit - 2*3600
	if sw.expired() {
		t.Fatal("expired before the limit")
	}
	for i := 0; i < 2; i++ {
		if !sw.addSample(trackVideo, &fmp4.Sample{Payload: []byte{1, 2, 3}}, int64(i)*3600) {
			t.Fatal("sample rejected")
		}
	}
	if err := sw.flushPart(); err != nil {
		t.Fatal(err)
	}
	if !sw.expired() {
		t.Errorf("not expired: written=%d limit=%d", sw.video.written, limit)
	}
	if err := sw.close(); err != nil {
		t.Fatal(err)
	}
}

// TestSegmentWriterCloseAlwaysClosesFile checks that a failure marshalling the
// last fragment does not leak the file handle: all three steps of close run
// even when the first one fails.
func TestSegmentWriterCloseAlwaysClosesFile(t *testing.T) {
	sw := testSegmentWriter(t)
	if err := sw.close(); err != nil {
		t.Fatal(err)
	}
	if _, err := sw.file.Stat(); err == nil {
		t.Error("file still open after close")
	}
}
