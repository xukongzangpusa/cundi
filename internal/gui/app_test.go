// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/pkg/conf"
)

// TestCancelTimerDropsPendingEntry: cancelling a named timer removes it from
// the table and calls the MyGo cancel, so a cleared deadline (a dismissed
// toast) does not leave a wake-up behind.
func TestCancelTimerDropsPendingEntry(t *testing.T) {
	a := &App{timers: map[string]pendingTimer{}}
	cancelled := false
	a.timers["toast"] = pendingTimer{at: time.Now(), cancel: func() { cancelled = true }}
	a.cancelTimer("toast")
	if !cancelled {
		t.Fatal("cancelTimer did not cancel the MyGo timer")
	}
	if _, ok := a.timers["toast"]; ok {
		t.Fatal("cancelTimer left the entry in the table")
	}
	// Cancelling a key that is not pending is a no-op.
	a.cancelTimer("toast")
}

// TestFadeTakesAQuarterSecond: the control bar's fade is measured on the clock,
// so it lasts the reference player's 250 ms at any refresh rate, and reversing
// midway starts from the opacity already reached instead of jumping.
func TestFadeTakesAQuarterSecond(t *testing.T) {
	var f fade
	start := time.Unix(0, 0)
	if !f.step(start, 1) {
		t.Fatal("a fade to 1 asked for no frames")
	}
	if f.alpha != 0 {
		t.Fatalf("alpha after the first frame = %v, want 0", f.alpha)
	}
	mid := start.Add(chromeFadeFor / 2)
	if !f.step(mid, 1) {
		t.Fatal("a half-done fade asked for no frames")
	}
	if math.Abs(float64(f.alpha)-0.5) > 0.01 {
		t.Fatalf("alpha half way = %v, want 0.5", f.alpha)
	}
	if f.step(start.Add(chromeFadeFor), 1) {
		t.Fatal("a landed fade still asked for frames")
	}
	if f.alpha != 1 {
		t.Fatalf("alpha at the end = %v, want 1", f.alpha)
	}
	// Retarget mid-fade: the ease restarts from the opacity it had, so the first
	// frame of the way back is still opaque, then it eases to half.
	back := start.Add(chromeFadeFor + chromeFadeFor/2)
	if !f.step(back, 0) {
		t.Fatal("a fade back asked for no frames")
	}
	if f.alpha != 1 {
		t.Fatalf("alpha when reversing = %v, want 1", f.alpha)
	}
	if !f.step(back.Add(chromeFadeFor/2), 0) {
		t.Fatal("a half-done fade back asked for no frames")
	}
	if got := f.alpha; math.Abs(float64(got)-0.5) > 0.01 {
		t.Fatalf("alpha half way back = %v, want 0.5", got)
	}
}

// pt makes a window point for the tester's pointer helpers.
func pt(x, y float32) ui.Point { return ui.Point{X: x, Y: y} }

// Pin asserted UI wording instead of inheriting the host OS language.
func newTestPlayer(cfg conf.PlayerFile, libs ...Library) *App {
	a := New(cfg, nil, libs...)
	a.langPref = string(langZh)
	applyLang(a.langPref)
	return a
}

// newTestApp builds the player with no window, so a test drives the view by
// setting state directly, as a background result would.
func newTestApp() *App {
	return newTestPlayer(conf.DefaultPlayer())
}

// observe drives headless state on the test goroutine: it first runs every
// callback background work has posted, then fn, all under the lock post
// enqueues through. Callbacks only ever run here, so a test's own reads and
// calls never race the goroutines finishing an attempt.
func (a *App) observe(fn func()) {
	a.headlessMu.Lock()
	defer a.headlessMu.Unlock()
	for len(a.headlessQ) > 0 {
		q := a.headlessQ
		a.headlessQ = nil
		for _, f := range q {
			f()
		}
	}
	fn()
}

// shot writes the rendered frame to the local verify dir, but only when asked:
// CUNDI_SHOT=1 go test ./internal/gui. Evidence stays out of the repository.
func shot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if os.Getenv("CUNDI_SHOT") == "" {
		return
	}
	dir := filepath.Join(os.TempDir(), "cundi-verify")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
