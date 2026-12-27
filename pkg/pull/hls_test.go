// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package pull

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xukongzangpusa/cundi/pkg/crash"
	"github.com/xukongzangpusa/cundi/pkg/player"
)

// hlsWindowServer serves a live playlist whose window slides forward one
// segment per request. The last response is an ENDLIST so the follower stops
// and the test can compare the whole output.
type hlsWindowServer struct {
	mu       sync.Mutex
	requests int
	start    int
	ended    int
	payload  func(seq int) string
	reset    bool
	failOnce bool
}

func (h *hlsWindowServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/seg/") {
		var seq int
		_, _ = fmt.Sscanf(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/seg/"), ".ts"), "%d", &seq)
		fmt.Fprint(w, h.payload(seq))
		return
	}
	h.mu.Lock()
	n := h.requests
	h.requests++
	h.mu.Unlock()
	if h.failOnce && n == 1 {
		http.Error(w, "try again", http.StatusServiceUnavailable)
		return
	}
	// The reset case starts at a high sequence and then goes back to zero, the
	// way a restarted m3u8 does when the source restarts.
	first := h.start + n
	if h.reset && n > 0 {
		first = 0
	}
	last := first + 1
	var b strings.Builder
	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:1\n#EXT-X-MEDIA-SEQUENCE:%d\n", first)
	fmt.Fprintf(&b, "#EXTINF:1.0,\n/seg/%d.ts\n#EXTINF:1.0,\n/seg/%d.ts\n", first, last)
	if n >= h.ended {
		b.WriteString("#EXT-X-ENDLIST\n")
	}
	fmt.Fprint(w, b.String())
}

// TestHLSFollowsSlidingWindow: a live playlist repeats the window around the
// live edge and its MEDIA-SEQUENCE grows; each new segment must be delivered
// exactly once and in order.
func TestHLSFollowsSlidingWindow(t *testing.T) {
	srv := httptest.NewServer(&hlsWindowServer{
		ended:   3,
		payload: func(seq int) string { return fmt.Sprintf("[s%d]", seq) },
	})
	defer srv.Close()

	st, err := Open(context.Background(), srv.URL+"/live.m3u8", WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	got, err := io.ReadAll(st)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	// Windows are [0,1], [1,2], [2,3], [3,4]+ENDLIST; the follower joins at the
	// live edge, so it plays 1 through 4.
	if want := "[s1][s2][s3][s4]"; string(got) != want {
		t.Fatalf("stream = %q, want %q", got, want)
	}
}

// TestHLSResumesAfterMediaSequenceReset: the source restarted and the playlist went
// back to #EXT-X-MEDIA-SEQUENCE:0. Old code waited forever for numbers that no
// longer exist, which is a frozen picture; the new window must play.
func TestHLSResumesAfterMediaSequenceReset(t *testing.T) {
	srv := httptest.NewServer(&hlsWindowServer{
		start: 5,
		ended: 1,
		reset: true,
		payload: func(seq int) string {
			if seq >= 5 {
				return fmt.Sprintf("[old%d]", seq)
			}
			return fmt.Sprintf("[new%d]", seq)
		},
	})
	defer srv.Close()

	st, err := Open(context.Background(), srv.URL+"/live.m3u8", WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	got, err := io.ReadAll(st)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	// The first playlist joins at segment 6; the refreshed window restarts at 0
	// and must be played instead of waited on.
	if want := "[old6][new0][new1]"; string(got) != want {
		t.Fatalf("stream = %q, want %q", got, want)
	}
}

// TestHLSRetriesTransientPlaylistError keeps one 503 from ending a live stream.
func TestHLSRetriesTransientPlaylistError(t *testing.T) {
	srv := httptest.NewServer(&hlsWindowServer{
		ended:    2,
		failOnce: true,
		payload:  func(seq int) string { return fmt.Sprintf("[s%d]", seq) },
	})
	defer srv.Close()

	st, err := Open(context.Background(), srv.URL+"/live.m3u8", WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	got, err := io.ReadAll(st)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(got), "[s1]") || !strings.Contains(string(got), "[s2]") {
		t.Fatalf("stream %q stopped after the transient error", got)
	}
}

// TestHLSSkipsStaleBacklog: a follower that fell behind a whole playlist window
// must resume near the live edge. Playing every missed segment would hold the
// picture that far behind until something else reconnects the stream.
func TestHLSSkipsStaleBacklog(t *testing.T) {
	var mu sync.Mutex
	reqs := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/seg/") {
			fmt.Fprintf(w, "[%s]", strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/seg/"), ".ts"))
			return
		}
		mu.Lock()
		n := reqs
		reqs++
		mu.Unlock()
		var b strings.Builder
		b.WriteString("#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:1\n")
		first, count := 0, 2
		if n > 0 {
			// The second playlist reports a ten second window the follower never
			// downloaded: the live edge moved while it was busy.
			first, count = 5, 10
		}
		fmt.Fprintf(&b, "#EXT-X-MEDIA-SEQUENCE:%d\n", first)
		for i := 0; i < count; i++ {
			fmt.Fprintf(&b, "#EXTINF:1.0,\n/seg/%d.ts\n", first+i)
		}
		if n > 1 {
			b.WriteString("#EXT-X-ENDLIST\n")
		}
		fmt.Fprint(w, b.String())
	}))
	defer srv.Close()

	st, err := Open(context.Background(), srv.URL+"/live.m3u8", WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	got, err := io.ReadAll(st)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	// The follower joins at segment 1, then the window jumps to 5..14. Six
	// segments fit the backlog cap, so it resumes at 9 instead of 5.
	if want := "[1][9][10][11][12][13][14]"; string(got) != want {
		t.Fatalf("stream = %q, want %q", got, want)
	}
}

// TestHLSLiveStartKeepsTheNewestSegments checks the backlog cap itself: it must
// answer the sequence the follower may resume at and never split a segment.
func TestHLSLiveStartKeepsTheNewestSegments(t *testing.T) {
	segments := make([]hlsSegment, 8)
	for i := range segments {
		segments[i] = hlsSegment{seq: i, dur: time.Second}
	}
	if got := hlsLiveStart(segments, 0, 6*time.Second); got != 2 {
		t.Fatalf("live start = %d, want 2", got)
	}
	if got := hlsLiveStart(segments, 6, 6*time.Second); got != 6 {
		t.Fatalf("live start with a small backlog = %d, want 6", got)
	}
	// A segment longer than the cap still has to play, so the follower stays.
	if got := hlsLiveStart(segments[:1], 0, time.Second); got != 0 {
		t.Fatalf("live start with one long segment = %d, want 0", got)
	}
}

// TestHLSRejectsEncryptedPlaylist: AES-128 segments are ciphertext the player
// cannot decode, so the playlist must fail as unsupported instead of being fed
// through as if it were plain TS.
func TestHLSRejectsEncryptedPlaylist(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:1\n#EXT-X-MEDIA-SEQUENCE:0\n"+
			"#EXT-X-KEY:METHOD=AES-128,URI=\"key.bin\"\n#EXTINF:1.0,\n/seg/0.ts\n#EXT-X-ENDLIST\n")
	}))
	defer srv.Close()
	_, err := Open(context.Background(), srv.URL+"/live.m3u8", WithTimeout(5*time.Second))
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Open err = %v, want ErrUnsupported", err)
	}
}

// TestHLSAcceptsKeyMethodNone: METHOD=NONE means the segments stay in the clear.
func TestHLSAcceptsKeyMethodNone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/seg/") {
			fmt.Fprint(w, "[clear]")
			return
		}
		fmt.Fprint(w, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:1\n#EXT-X-MEDIA-SEQUENCE:0\n"+
			"#EXT-X-KEY:METHOD=NONE\n#EXTINF:1.0,\n/seg/0.ts\n#EXT-X-ENDLIST\n")
	}))
	defer srv.Close()
	st, err := Open(context.Background(), srv.URL+"/live.m3u8", WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	got, err := io.ReadAll(st)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != "[clear]" {
		t.Fatalf("stream = %q, want [clear]", got)
	}
}

// TestHLSDiscDoesNotCrossDiscontinuity: a discontinuity starts a new timeline,
// so the live-edge resume must stop at its first segment instead of summing
// durations or skipping across the seam.
func TestHLSDiscDoesNotCrossDiscontinuity(t *testing.T) {
	pl, err := parsePlaylist("http://example.com/live.m3u8", []byte(
		"#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXT-X-MEDIA-SEQUENCE:0\n"+
			"#EXTINF:1.0,\n/a.ts\n#EXTINF:1.0,\n/b.ts\n"+
			"#EXT-X-DISCONTINUITY\n#EXTINF:1.0,\n/c.ts\n#EXTINF:1.0,\n/d.ts\n"))
	if err != nil {
		t.Fatalf("parsePlaylist: %v", err)
	}
	if len(pl.segments) != 4 || pl.segments[2].disc != true || pl.segments[3].disc != false {
		t.Fatalf("disc flags = %+v, want only segment 2 marked", pl.segments)
	}
	if got := hlsLiveStart(pl.segments, 0, 6*time.Second); got != 2 {
		t.Fatalf("live start = %d, want 2 (first segment of the new epoch)", got)
	}
	// A discontinuity tag with a suffix (DISCONTINUITY-SEQUENCE) is a different
	// tag and must not mark the next segment.
	pl, err = parsePlaylist("http://example.com/live.m3u8", []byte(
		"#EXTM3U\n#EXT-X-DISCONTINUITY-SEQUENCE:3\n#EXTINF:1.0,\n/a.ts\n"))
	if err != nil {
		t.Fatalf("parsePlaylist: %v", err)
	}
	if len(pl.segments) != 1 || pl.segments[0].disc {
		t.Fatalf("disc flags = %+v, want none marked", pl.segments)
	}
}

// TestPlayerContinuesAcrossPTSReset feeds the player two copies of the same TS
// segment, so every timestamp restarts at its beginning. That is what a
// restarting HLS source looks like, and the decoder must keep producing frames
// instead of stalling at the seam.
func TestPlayerContinuesAcrossPTSReset(t *testing.T) {
	seg := readFixture(t, "av.ts")
	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write(seg)
		_, _ = pw.Write(seg)
		_ = pw.Close()
	}()
	ps, err := player.OpenSource(context.Background(), pr, "mpegts", player.WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("OpenSource: %v", err)
	}
	defer func() { _ = ps.Close() }()

	frames := 0
	for {
		if _, err := ps.Next(); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Fatalf("frame %d: %v", frames, err)
		}
		frames++
		if frames > 300 {
			t.Fatal("decode ran past 300 frames")
		}
	}
	single := 0
	probe, err := player.OpenSource(context.Background(), io.NopCloser(bytes.NewReader(seg)), "mpegts")
	if err != nil {
		t.Fatalf("OpenSource single: %v", err)
	}
	for {
		if _, err := probe.Next(); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Fatalf("single frame %d: %v", single, err)
		}
		single++
		if single > 300 {
			t.Fatal("single decode ran past 300 frames")
		}
	}
	_ = probe.Close()
	if frames < single*2 {
		t.Fatalf("decoded %d frames across the PTS reset, want %d (two copies)", frames, single*2)
	}
}

// TestFollowHLSRecoversPanic proves a panic inside the follower goroutine is
// contained by crash.Recover and closes the pipe, rather than taking down the
// whole player process.
func TestFollowHLSRecoversPanic(t *testing.T) {
	crash.SetLogger(slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer crash.SetLogger(nil)
	pr, pw := io.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		followHLS(context.Background(), nil, nil, pw, "", nil, 0)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("followHLS did not return after a panic")
	}
	if _, err := io.ReadAll(pr); err != nil {
		t.Fatalf("pipe read after panic = %v, want EOF", err)
	}
	_ = pr.Close()
}
