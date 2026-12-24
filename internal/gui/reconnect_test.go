// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/pkg/conf"
	"github.com/xukongzangpusa/cundi/pkg/pull"
)

// reconnectApp is the player page with a short backoff, so a test that waits for
// the second attempt does not wait a second for it.
func reconnectApp() *App {
	a := playerPage()
	a.cfg.Player.Timeout = conf.Duration(5 * time.Second)
	a.cfg.Player.ReconnectMin = conf.Duration(5 * time.Millisecond)
	a.cfg.Player.ReconnectMax = conf.Duration(20 * time.Millisecond)
	// No output device in a test: the cell's audio preference stays what it is,
	// nothing opens waveOut.
	a.playerPage.audioOn = false
	return a
}

// flvServer answers http-flv from the repository's sample stream. The first
// refuse answers are status, every later one streams the sample and keeps the
// connection open until cleanup, so a reconnect that succeeded is the only one
// that can be left holding a connection.
type flvServer struct {
	*httptest.Server
	hits   atomic.Int32 // requests seen, refusals included
	live   atomic.Int32 // streams open right now
	hitsCh chan time.Time
	close  chan struct{}
	once   sync.Once
}

func newFLVServer(t *testing.T, refuse int, status int) *flvServer {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "pkg", "player", "testdata", "av.flv"))
	if err != nil {
		t.Fatal(err)
	}
	s := &flvServer{close: make(chan struct{})}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if int(s.hits.Add(1)) <= refuse {
			w.WriteHeader(status)
			return
		}
		s.live.Add(1)
		defer s.live.Add(-1)
		w.Header().Set("Content-Type", "video/x-flv")
		_, _ = w.Write(body)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-s.close:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() {
		s.once.Do(func() { close(s.close) })
		s.Close()
	})
	return s
}

// waitCellState polls until the cell reaches want. Posted callbacks run inside
// observe headless, so each poll both runs the finished attempts and reads the
// state they published.
func waitCellState(t *testing.T, a *App, cell *playerCell, want cellState) {
	t.Helper()
	var got cellState
	var err error
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		a.observe(func() { got, err = cell.state, cell.err })
		if got == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("cell state = %v (%v), want %v", got, err, want)
}

// TestPlayerCellReconnectsAfterTransientFailure: refusals the node answers with
// 503 must not end a window. The cell waits, tries again, and ends up playing
// exactly one stream — the refused attempts left no decoder or connection behind.
func TestPlayerCellReconnectsAfterTransientFailure(t *testing.T) {
	srv := newFLVServer(t, 2, http.StatusServiceUnavailable)
	a := reconnectApp()
	cell := &a.playerPage.cells[0]
	cell.addr = srv.URL + "/live.flv"
	a.playPlayerCell(0)

	// The retry state is visible while the cell waits, with its attempt count.
	deadline := time.Now().Add(10 * time.Second)
	var state cellState
	var attempt int
	for time.Now().Before(deadline) {
		a.observe(func() { state, attempt = cell.state, cell.attempt })
		if state == cellReconnecting {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if state != cellReconnecting || attempt < 1 {
		t.Fatalf("while retrying: state %v attempt %d, want cellReconnecting with a positive attempt", state, attempt)
	}
	waitCellState(t, a, cell, cellPlaying)

	// The count survives the recovery: it is cleared only after a session
	// played steadily, and the refused attempts never played at all.
	a.observe(func() {
		if cell.attempt != 2 {
			t.Errorf("attempt after recovery = %d, want 2 (the two refusals)", cell.attempt)
		}
		if cell.stream == nil || cell.video == nil {
			t.Fatalf("recovered cell holds stream %v video %v, want both", cell.stream, cell.video)
		}
	})
	if got := srv.hits.Load(); got != 3 {
		t.Errorf("requests = %d, want 3 (2 refusals + 1 stream)", got)
	}
	if got := srv.live.Load(); got != 1 {
		t.Errorf("open streams = %d, want exactly 1", got)
	}
	a.observe(func() {
		if got := a.playerDecoding(-1); got != 1 {
			t.Errorf("decoding cells = %d, want 1", got)
		}
		a.stopPlayerCell(0)
		if cell.state != cellEmpty || cell.stream != nil || cell.video != nil || cell.retry != nil {
			t.Fatalf("after stop: state %v stream %v video %v retry %v, want an empty cell",
				cell.state, cell.stream, cell.video, cell.retry)
		}
	})
}

// TestPlayerCellStopEndsReconnecting: once the operator stops the cell, the
// pending attempt and its timer are gone. A refusal keeps repeating, so any
// attempt left running would show up as another request.
func TestPlayerCellStopEndsReconnecting(t *testing.T) {
	srv := newFLVServer(t, 1<<30, http.StatusServiceUnavailable)
	a := reconnectApp()
	// A slow backoff keeps the stop inside the waiting period, so the only
	// request an unfixed stop could add is one the timer starts later.
	a.cfg.Player.ReconnectMin = conf.Duration(150 * time.Millisecond)
	a.cfg.Player.ReconnectMax = conf.Duration(150 * time.Millisecond)
	cell := &a.playerPage.cells[0]
	cell.addr = srv.URL + "/live.flv"
	a.playPlayerCell(0)
	waitCellState(t, a, cell, cellReconnecting)

	var attempt int
	a.observe(func() {
		a.stopPlayerCell(0)
		if cell.retry != nil {
			t.Fatal("stop left a retry timer behind")
		}
		attempt = cell.attempt
	})
	hits := srv.hits.Load()
	// Keep running posted callbacks while waiting: a retry the stop failed to
	// cancel would fire its timer and land another request in this window.
	for end := time.Now().Add(500 * time.Millisecond); time.Now().Before(end); {
		a.observe(func() {})
		time.Sleep(10 * time.Millisecond)
	}
	a.observe(func() {
		if cell.state != cellEmpty {
			t.Fatalf("state = %v after stop, want cellEmpty", cell.state)
		}
		if cell.attempt != 0 {
			t.Fatalf("attempt = %d after stop (was %d), want 0", cell.attempt, attempt)
		}
	})
	if got := srv.hits.Load(); got != hits {
		t.Fatalf("requests went from %d to %d after stop, want no reconnect", hits, got)
	}
}

// TestPlayerCellsStopAllEndsReconnecting: stopping the whole wall (window close,
// reset) stops every cell, retries included.
func TestPlayerCellsStopAllEndsReconnecting(t *testing.T) {
	srv := newFLVServer(t, 1<<30, http.StatusServiceUnavailable)
	a := reconnectApp()
	a.cfg.Player.ReconnectMin = conf.Duration(150 * time.Millisecond)
	a.cfg.Player.ReconnectMax = conf.Duration(150 * time.Millisecond)
	cell := &a.playerPage.cells[0]
	cell.addr = srv.URL + "/live.flv"
	a.playPlayerCell(0)
	waitCellState(t, a, cell, cellReconnecting)

	a.observe(func() { a.stopPlayerCells() })
	hits := srv.hits.Load()
	for end := time.Now().Add(500 * time.Millisecond); time.Now().Before(end); {
		a.observe(func() {})
		time.Sleep(10 * time.Millisecond)
	}
	if got := srv.hits.Load(); got != hits {
		t.Fatalf("requests went from %d to %d after stopping the wall, want no reconnect", hits, got)
	}
	a.observe(func() {
		if cell.state != cellEmpty || cell.retry != nil {
			t.Fatalf("after stopping: state %v retry %v, want cellEmpty and no timer", cell.state, cell.retry)
		}
	})
}

// TestPlayerCellRefusalReconnects: a 401 used to end the window, but the token
// or address may be fixed on the server side at any time, so a supported
// protocol keeps retrying at the capped backoff whatever the server answers.
func TestPlayerCellRefusalReconnects(t *testing.T) {
	srv := newFLVServer(t, 1<<30, http.StatusUnauthorized)
	a := reconnectApp()
	cell := &a.playerPage.cells[0]
	cell.addr = srv.URL + "/live.flv"
	a.playPlayerCell(0)
	waitCellState(t, a, cell, cellReconnecting)

	a.observe(func() {
		if cell.attempt < 1 {
			t.Errorf("attempt = %d after a refusal, want a counted reconnect", cell.attempt)
		}
		var se *pull.StatusError
		if !errors.As(cell.err, &se) || se.Code != http.StatusUnauthorized {
			t.Errorf("cell error = %v, want a 401 StatusError", cell.err)
		}
	})
	deadline := time.Now().Add(5 * time.Second)
	for srv.hits.Load() < 3 && time.Now().Before(deadline) {
		a.observe(func() {})
		time.Sleep(10 * time.Millisecond)
	}
	if got := srv.hits.Load(); got < 3 {
		t.Fatalf("requests = %d after a refusal, want the retries to keep coming", got)
	}
	a.observe(func() { a.stopPlayerCell(0) })
}

// TestLocalCellFailureDoesNotReconnect: a local file that cannot be opened stays
// failed. Nothing about waiting can restore a file that is gone, so the cell must
// not count reconnects or schedule another attempt.
func TestLocalCellFailureDoesNotReconnect(t *testing.T) {
	a := reconnectApp()
	cell := &a.playerPage.cells[0]
	cell.addr = filepath.Join(t.TempDir(), "missing.mp4")
	a.playPlayerCell(0)
	waitCellState(t, a, cell, cellError)

	a.observe(func() {
		if !strings.Contains(cell.err.Error(), "本地文件不可用") {
			t.Errorf("cell error = %v, want a missing local file", cell.err)
		}
		if cell.local != true {
			t.Error("cell.local is false, want the file to be marked local")
		}
		if cell.attempt != 0 {
			t.Errorf("attempt = %d after a local failure, want 0", cell.attempt)
		}
		if cell.retry != nil {
			t.Error("a local failure scheduled a retry, want none")
		}
	})
}

// TestReconnectDelayBacksOff: the wait starts at reconnect_min, doubles, and
// stops growing at reconnect_max.
func TestReconnectDelayBacksOff(t *testing.T) {
	a := reconnectApp()
	a.cfg.Player.ReconnectMin = conf.Duration(time.Second)
	a.cfg.Player.ReconnectMax = conf.Duration(8 * time.Second)
	want := []time.Duration{
		time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 8 * time.Second,
	}
	for i, w := range want {
		if got := a.reconnectDelay(i + 1); got != w {
			t.Errorf("delay(%d) = %s, want %s", i+1, got, w)
		}
	}
}

// TestRetryableRetriesEveryServerState pins the floor: once the protocol is
// supported, whatever the server answers — a 4xx, a body that is not a stream,
// a dropped connection — the cell retries. Only the operator's switch and a
// cancelled attempt end the retries.
func TestRetryableRetriesEveryServerState(t *testing.T) {
	a := reconnectApp()
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"dropped connection", fmt.Errorf("pull: 拉取 FLV 失败: %w", errors.New("connection reset by peer")), true},
		{"timeout", fmt.Errorf("pull: 拉取 FLV 失败: %w", context.DeadlineExceeded), true},
		{"server error", &pull.StatusError{Code: 503, Status: "503 Service Unavailable"}, true},
		{"unauthorized", &pull.StatusError{Code: 401, Status: "401 Unauthorized"}, true},
		{"expired address", &pull.StatusError{Code: 403, Status: "403 Forbidden"}, true},
		{"not a stream", fmt.Errorf("%w（HTTP-FLV 地址返回了 \"<!d\"）", pull.ErrBadStream), true},
		{"stream ended", errStreamEnded, true},
		{"cancelled", context.Canceled, false},
	}
	for _, c := range cases {
		if got := a.retryable(c.err); got != c.want {
			t.Errorf("%s: retryable = %v, want %v", c.name, got, c.want)
		}
	}
	a.cfg.Player.Reconnect = false
	if a.retryable(errors.New("connection reset by peer")) {
		t.Error("retryable with reconnect off = true, want false")
	}
}

// flapServer accepts every request, writes the whole sample and closes at once:
// the stream opens, plays its two seconds of file and ends. It stands in for a
// live source that connects but never keeps streaming. hitsCh records when each
// request arrived, so a test can read the retry pace from the server side
// without touching the cell the retry goroutines are writing.
func flapServer(t *testing.T) *flvServer {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "pkg", "player", "testdata", "av.flv"))
	if err != nil {
		t.Fatal(err)
	}
	s := &flvServer{close: make(chan struct{}), hitsCh: make(chan time.Time, 64)}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.hits.Add(1)
		select {
		case s.hitsCh <- time.Now():
		default:
		}
		w.Header().Set("Content-Type", "video/x-flv")
		_, _ = w.Write(body)
	}))
	t.Cleanup(func() { s.Close() })
	return s
}

// TestFlappingSourceKeepsBackoff: a source that opens and ends at once must not
// reset the backoff on every successful open, or the cell re-pulls at
// reconnect_min forever. The pace is read from the request gaps: with the count
// growing they reach well past the minimum, while a reset would keep every gap
// at it.
func TestFlappingSourceKeepsBackoff(t *testing.T) {
	srv := flapServer(t)
	a := reconnectApp()
	a.cfg.Player.ReconnectMin = conf.Duration(30 * time.Millisecond)
	a.cfg.Player.ReconnectMax = conf.Duration(120 * time.Millisecond)
	tt := ui.NewTester(a.View, 1280, 800)
	cell := &a.playerPage.cells[0]
	cell.addr = srv.URL + "/live.flv"
	a.playPlayerCell(0)

	// The video moves only while the view builds it, on the tester's clock,
	// and the wall checks Ended on that same paint path. The paint runs under
	// the state lock because it can end a stream and start a retry itself.
	var stamps []time.Time
	deadline := time.Now().Add(60 * time.Second)
	for len(stamps) < 4 && time.Now().Before(deadline) {
		a.observe(func() {
			tt.Advance(100 * time.Millisecond)
			tt.Frame()
		})
		select {
		case ts := <-srv.hitsCh:
			stamps = append(stamps, ts)
		default:
		}
		time.Sleep(5 * time.Millisecond)
	}
	if len(stamps) < 4 {
		t.Fatalf("only %d opens in 60 s, want the retries to keep coming", len(stamps))
	}
	// The third wait is attempt 3's: 4× the minimum when the count grew, the
	// minimum itself when every open reset it. The decode between the requests
	// adds a few milliseconds, so the bar sits well above the minimum and well
	// below the grown delay.
	if gap := stamps[3].Sub(stamps[2]); gap < 60*time.Millisecond {
		t.Fatalf("third retry gap = %s, want the backoff grown past the 30ms minimum", gap)
	}
	a.observe(func() { a.stopPlayerCell(0) })
}
