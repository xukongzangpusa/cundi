// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package record

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/asticode/go-astiav"

	"github.com/xukongzangpusa/cundi/internal/player"
)

// keyPacket builds a video packet flagged as a keyframe; vidPacket in
// record_test.go produces the non-key counterpart.
func keyPacket(data []byte, dts int64) *astiav.Packet {
	p := vidPacket(data, dts)
	p.SetFlags(astiav.NewPacketFlags(astiav.PacketFlagKey))
	return p
}

// TestDropIndexPriorities proves the sacrifice order under backpressure: the
// oldest non-key video frame first, then audio, then a key video frame, and a
// parameter report only when nothing else is available.
func TestDropIndexPriorities(t *testing.T) {
	cases := []struct {
		name string
		q    []recEvent
		want int
	}{
		{"non-key before key and audio", []recEvent{
			{kind: evVideo, pkt: keyPacket([]byte{1}, 0)},
			{kind: evVideo, pkt: vidPacket([]byte{2}, 1)},
			{kind: evAudio, pkt: audPacket([]byte{3}, 2)},
			{kind: evParams},
		}, 1},
		{"oldest non-key wins", []recEvent{
			{kind: evVideo, pkt: vidPacket([]byte{1}, 0)},
			{kind: evVideo, pkt: vidPacket([]byte{2}, 1)},
			{kind: evVideo, pkt: keyPacket([]byte{3}, 2)},
		}, 0},
		{"audio before keyframe", []recEvent{
			{kind: evVideo, pkt: keyPacket([]byte{1}, 0)},
			{kind: evAudio, pkt: audPacket([]byte{2}, 1)},
			{kind: evParams},
		}, 1},
		{"keyframe last resort", []recEvent{
			{kind: evVideo, pkt: keyPacket([]byte{1}, 0)},
			{kind: evParams},
		}, 0},
		{"reports only", []recEvent{
			{kind: evParams, params: player.CodecParams{Video: 1}},
			{kind: evParams, params: player.CodecParams{Video: 2}},
		}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, ev := range tc.q {
				if ev.pkt != nil {
					defer ev.pkt.Free()
				}
			}
			if got := dropIndex(tc.q); got != tc.want {
				t.Fatalf("dropIndex = %d, want %d", got, tc.want)
			}
		})
	}
}

// TestEnqueueUnderPressureCutsAtGap drives the real enqueue with a saturated
// queue and proves three things: the parameter report at the head survives,
// the packet after the gap carries the cut marker, and the queue stays bounded.
// No writer goroutine runs, so the queue state is exact.
func TestEnqueueUnderPressureCutsAtGap(t *testing.T) {
	r := &Recorder{
		queue:  make([]recEvent, 0, queueSize),
		notify: make(chan struct{}, 1),
		done:   make(chan struct{}),
	}
	for i := 0; i < queueSize; i++ {
		r.queue = append(r.queue, recEvent{kind: evVideo, pkt: vidPacket([]byte{byte(i)}, int64(i))})
	}
	// The report sits at index 1, just before the oldest non-key packet at
	// index 2. dropIndex picks index 0 (the oldest non-key) instead, so the
	// report shifts to index 0 — a blind oldest-drop would have removed it.
	r.queue[1] = recEvent{kind: evParams, params: player.CodecParams{Video: 7}}

	r.enqueue(recEvent{kind: evVideo, pkt: vidPacket([]byte{99}, 99)})

	if len(r.queue) != queueSize {
		t.Fatalf("queue length = %d, want %d", len(r.queue), queueSize)
	}
	if r.queue[0].kind != evParams {
		t.Fatalf("head kind = %v, want evParams (report was dropped)", r.queue[0].kind)
	}
	// dropIndex picked index 0; its successor (now index 0) must carry cut.
	// The report inherits the cut, which handleEvent honours before applying
	// the new parameters — so no packet is written with mismatched params.
	if !r.queue[0].cut {
		t.Fatal("event after the gap does not carry the cut marker")
	}
	if r.dropped.Load() != 1 {
		t.Fatalf("dropped = %d, want 1", r.dropped.Load())
	}
}

// TestEnqueueCutsNewArrivalWhenGapAtTail covers the other branch: when the
// sacrificed packet was the last queued item, the incoming event inherits the
// cut so the boundary is not lost.
func TestEnqueueCutsNewArrivalWhenGapAtTail(t *testing.T) {
	r := &Recorder{
		queue:  make([]recEvent, 0, queueSize),
		notify: make(chan struct{}, 1),
		done:   make(chan struct{}),
	}
	for i := 0; i < queueSize; i++ {
		r.queue = append(r.queue, recEvent{kind: evVideo, pkt: vidPacket([]byte{byte(i)}, int64(i))})
	}
	// Make the last item the only non-key frame so dropIndex picks the tail.
	for i := 0; i < queueSize-1; i++ {
		r.queue[i].pkt.SetFlags(astiav.NewPacketFlags(astiav.PacketFlagKey))
	}

	incoming := recEvent{kind: evVideo, pkt: vidPacket([]byte{99}, 99)}
	r.enqueue(incoming)

	if len(r.queue) != queueSize {
		t.Fatalf("queue length = %d, want %d", len(r.queue), queueSize)
	}
	if !r.queue[len(r.queue)-1].cut {
		t.Fatal("new arrival does not carry the cut when the gap was at the tail")
	}
}

// TestCutClosesFile proves a cut marker closes the open file at the writer, so
// a backpressure gap becomes a clean file boundary rather than a stretched
// sample inside one file. Renaming the file on Windows fails while it is open,
// which makes the check decisive.
func TestCutClosesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cut.mp4")
	vt, err := (trackParams{
		kind: trackVideo, codecID: astiav.CodecIDH264,
		extra: avcCOf(spsOf(0x1f), ppsOf()),
	}).initTrack(1, nil)
	if err != nil {
		t.Fatalf("initTrack: %v", err)
	}
	sw, err := openSegment(path, vt, nil)
	if err != nil {
		t.Fatalf("openSegment: %v", err)
	}
	r := &Recorder{w: sw}
	r.handleRotate()
	if r.w != nil {
		t.Fatal("cut left the writer holding an open file")
	}
	renamed := filepath.Join(dir, "renamed.mp4")
	if err := os.Rename(path, renamed); err != nil {
		t.Fatalf("file still open after cut: %v", err)
	}
}

// TestCloseIsIdempotentAndWaits proves every Close call waits for the writer
// to finish flushing, rather than returning nil while the first is still
// draining. It also checks a second Close returns the same error.
func TestCloseIsIdempotentAndWaits(t *testing.T) {
	r := NewRecorder(t.TempDir(), "close")
	// Feed enough work that the writer has something to flush.
	r.ParamsChanged(player.CodecParams{Video: 1})
	var wg sync.WaitGroup
	errs := make([]error, 3)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = r.Close()
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("Close[%d] = %v", i, err)
		}
	}
	select {
	case <-r.done:
	default:
		t.Fatal("writer done channel not closed after Close")
	}
}

// TestEnqueueAfterCloseFreesPacket proves a packet fed after Close is released
// at the gate and never left stranded in the queue — the CGO memory leak the
// stop/drain race could cause.
func TestEnqueueAfterCloseFreesPacket(t *testing.T) {
	r := NewRecorder(t.TempDir(), "afterclose")
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	pkt := vidPacket([]byte{1, 2, 3}, 0)
	r.WriteVideo(pkt)
	r.qMu.Lock()
	left := len(r.queue)
	r.qMu.Unlock()
	if left != 0 {
		t.Fatalf("queue holds %d events after Close, want 0", left)
	}
}

// TestExpiredUsesBothTracks proves an audio-only file still rotates after an
// hour of audio even when a video track is declared but never receives a
// sample. The old expired() looked only at the video track and grew forever.
func TestExpiredUsesBothTracks(t *testing.T) {
	v := &fmp4InitTrack{ID: 1, TimeScale: 90000}
	a := &fmp4InitTrack{ID: 2, TimeScale: 48000}
	sw := &segmentWriter{video: &trackState{initTrack: v}, audio: &trackState{initTrack: a}}
	aLimit := int64(segmentDuration) * int64(a.TimeScale) / int64(1e9)
	sw.audio.written = aLimit // one hour of audio, video still at zero
	if !sw.expired() {
		t.Fatal("file with an hour of audio did not expire")
	}
	sw.audio.written = 0
	if sw.expired() {
		t.Fatal("file with no media expired")
	}
}
