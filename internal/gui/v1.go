// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"runtime"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// This file holds the bridge between the app's plain model state and the
// signal-bound view:
//
//   - interactive view state is a signal the widgets read and write;
//   - plain model state is published through a revision signal, and bindings
//     that render it read the revision first (live);
//   - timers are named so scheduling the same one twice keeps only the latest.

// initReactive creates the signals the view binds to. It runs once when the
// app is built.
func (a *App) initReactive() {
	a.page = ui.NewSignal(0)
	a.theme = ui.NewSignal(a.effectiveMode())
	a.zoom = ui.NewSignal(a.zoomFactor())
	a.onTop = ui.NewSignal(false)
	a.menuOpen = ui.NewSignal(-1)
	a.subMenuOpen = ui.NewSignal(false)
	a.subMenuFor = ui.NewSignal("")
	a.splitOpen = ui.NewSignal(false)
	a.treeVisible = ui.NewSignal(false)
	a.libWidth = ui.NewSignal(float32(defaultTreeWidth))
	a.panelW = ui.NewSignal(float32(0))
	a.wallLock = ui.NewSignal(float32(0))
	a.libSel = ui.NewSignal("")
	a.toastText = ui.NewSignal("")
	a.chrome = ui.NewSignal(float32(0))
	a.clock = ui.NewSignal(time.Now().Format("15:04:05"))
	a.seek = ui.NewSignal(0)
	a.cellMenuPos = ui.NewSignal(ui.Point{})
	a.flashUntilSig = ui.NewSignal(int64(0))
	a.listedSig = ui.NewSignal(int64(0))
	a.dropOver = ui.NewSignal(-1)
	a.patrolLeftSig = ui.NewSignal(0)
	a.volHUD = ui.NewSignal(volHUDState{cell: -1})
	a.wallHover = ui.NewSignal(wallHoverState{})
	a.cellHover = ui.NewSignal(-1)
	a.focusHover = ui.NewSignal(0)
	a.enterProg = ui.NewSignal(float32(1))
	a.areaW = ui.NewSignal(float32(0))
	a.rev.menu = ui.NewSignal(0)
	a.rev.lib = ui.NewSignal(0)
	a.rev.player = ui.NewSignal(0)
	a.rev.wall = ui.NewSignal(0)
	a.rev.transport = ui.NewSignal(0)
	a.rev.dialog = ui.NewSignal(0)
	a.rev.events = ui.NewSignal(0)
	a.timers = map[string]pendingTimer{}
	a.binds = map[any]any{}
	a.scrolls = map[string]*ui.ScrollState{}
	a.dialogSigs = map[string]*ui.Signal[bool]{}
	a.keyBools = map[string]*ui.Signal[bool]{}
	a.menuSigs = map[int]*ui.Signal[bool]{}
	a.volSigs = map[*playerCell]*ui.Signal[int]{}
	a.cellMenuSigs = map[int]*ui.Signal[bool]{}
}

// currentCtx returns the current window context, or nil outside one: state
// changes made by tests or background posts call the same actions as the
// controls, and those must not panic when no window is driving them.
func currentCtx() (c *ui.Context) {
	defer func() {
		if recover() != nil {
			c = nil
		}
	}()
	return ui.Current()
}

// touch bumps a revision signal, waking what reads it.
func touch(sig *ui.Signal[int]) {
	if sig != nil {
		sig.Set(sig.Peek() + 1)
	}
}

// live returns a binding function that follows sig and then computes fn.
// Bindings for plain model state read the region's revision through it.
func live[T any](sig *ui.Signal[int], fn func() T) func() T {
	return func() T {
		if sig != nil {
			sig.Get()
		}
		return fn()
	}
}

// touchMenu tells the menu bar and its drop-downs to rebuild.
func (a *App) touchMenu() { touch(a.rev.menu) }

// touchLib tells the play list to rebuild.
func (a *App) touchLib() { touch(a.rev.lib) }

// touchPlayer tells the wall's controls that follow the player state to
// refresh.
func (a *App) touchPlayer() { touch(a.rev.player) }

// touchWall tells the wall's layout and toolbar to rebuild.
func (a *App) touchWall() { touch(a.rev.wall) }

// touchTransport tells the floating transport to rebuild.
func (a *App) touchTransport() { touch(a.rev.transport) }

// touchDialogs tells the dialog region to refresh.
func (a *App) touchDialogs() { touch(a.rev.dialog) }

// touchEvents tells the event panel to rebuild.
func (a *App) touchEvents() { touch(a.rev.events) }

// refreshAll bumps every region: tests and rare state changes that touch
// several regions at once use it.
func (a *App) refreshAll() {
	a.touchMenu()
	a.touchLib()
	a.touchPlayer()
	a.touchWall()
	a.touchTransport()
	a.touchDialogs()
	a.touchEvents()
	a.syncPage()
}

// syncPage updates the page signal from the mode fields: 1 focus, 2 多画面
// 全屏, 3 播放模式, else the wall.
func (a *App) syncPage() {
	if a.page == nil {
		return
	}
	p := 0
	switch {
	case a.focusCell >= 0:
		p = 1
	case a.gridFullScreen:
		p = 2
	case a.bareMode:
		p = 3
	}
	a.page.Set(p)
}

// syncTheme updates the appearance signals and the window's theme and zoom.
func (a *App) syncTheme() {
	if a.theme == nil {
		return
	}
	mode := a.effectiveMode()
	a.theme.Set(mode)
	a.zoom.Set(a.zoomFactor())
	if c := currentCtx(); c != nil {
		c.SetTheme(themeFor(mode))
		c.SetZoom(a.zoomFactor())
	} else if a.mainCtx != nil {
		a.mainCtx.SetTheme(themeFor(mode))
		a.mainCtx.SetZoom(a.zoomFactor())
	}
}

// after schedules fn on the main thread after d under key: scheduling the same
// key again keeps the earliest deadline, so a repeated request never piles
// timers up. Use afterLatest when the deadline itself can move later.
func (a *App) after(key string, d time.Duration, fn func()) {
	a.scheduleAfter(key, d, false, fn)
}

// afterLatest schedules fn on the main thread after d under key, always moving
// to the new deadline when the same key is scheduled again. This is for a
// one-shot whose expiry is refreshed before it fires, such as a toast.
func (a *App) afterLatest(key string, d time.Duration, fn func()) {
	a.scheduleAfter(key, d, true, fn)
}

// pendingTimer is one named timer scheduled through after/afterLatest: its
// deadline and the MyGo function that removes it from the engine.
type pendingTimer struct {
	at     time.Time
	cancel func()
}

// cancelTimer drops the named timer and cancels it in the engine, so a cleared
// deadline (a dismissed toast) does not leave a wake-up behind.
func (a *App) cancelTimer(key string) {
	if t, ok := a.timers[key]; ok {
		if t.cancel != nil {
			t.cancel()
		}
		delete(a.timers, key)
	}
}

func (a *App) scheduleAfter(key string, d time.Duration, latest bool, fn func()) {
	if d < 0 {
		d = 0
	}
	c := currentCtx()
	if c == nil {
		c = a.mainCtx
	}
	if c == nil {
		// No window is driving a loop (headless tests): there is nothing to
		// wake later, and running fn now would undo what it was scheduled for.
		return
	}
	if a.timers == nil {
		a.timers = map[string]pendingTimer{}
	}
	at := c.Now().Add(d)
	if prev, ok := a.timers[key]; ok {
		if at.Equal(prev.at) {
			return
		}
		if !latest && at.After(prev.at) {
			return
		}
		// The deadline moved earlier (or later with afterLatest): cancel the
		// timer already registered with MyGo so repeated 16ms requests never
		// accumulate stale timers that fire only to do nothing.
		if prev.cancel != nil {
			prev.cancel()
		}
	}
	cancel := c.After(d, func() {
		if cur, ok := a.timers[key]; !ok || !cur.at.Equal(at) {
			return
		}
		delete(a.timers, key)
		fn()
	})
	a.timers[key] = pendingTimer{at: at, cancel: cancel}
}

// textInput is ui.TextInputBase bound to a plain string field: the input is
// seeded from the field when it is made, and user edits write the field back at
// once. A view that shows the field again remakes the input from its new value.
func (a *App) textInput(p *string) *ui.TextInputElement {
	sig := ui.NewSignal(*p)
	return ui.TextInputBase(sig).OnChange(func() { *p = sig.Peek() })
}

// textArea is ui.TextAreaBase bound to a plain string field.
func (a *App) textArea(p *string) *ui.TextAreaElement {
	sig := ui.NewSignal(*p)
	return ui.TextAreaBase(sig).OnChange(func() { *p = sig.Peek() })
}

// checkbox is ui.Checkbox bound to a plain bool field.
func (a *App) checkbox(p *bool, label string) ui.Element {
	sig := ui.NewSignal(*p)
	return ui.Checkbox(sig, label).OnChange(func() { *p = sig.Peek() })
}

// callerKey names the call site that asked for a persistent widget state, so
// each scroll view and dialog keeps its own.
func callerKey() string {
	_, file, line, ok := runtime.Caller(2)
	if !ok {
		return "?"
	}
	return file + ":" + itoa(line)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// scrollState returns the persistent scroll state of the named scroll view.
func (a *App) scrollState(key string) *ui.ScrollState {
	if a.scrolls == nil {
		a.scrolls = map[string]*ui.ScrollState{}
	}
	st, ok := a.scrolls[key]
	if !ok {
		st = ui.NewScrollState()
		a.scrolls[key] = st
	}
	return st
}

// scrollView is a vertical scroll view whose offset survives rebuilds. Its key
// is the call site, so every scroll view keeps its own offset.
func (a *App) scrollView() ui.Element {
	return ui.ScrollView().TrackScroll(a.scrollState(callerKey()))
}

// doubleClickWindow is how close two releases on the same list row must be to
// count as a double click.
const doubleClickWindow = 400 * time.Millisecond

// rowPointer wires a list row's single click, double click and right click
// through one pointer handler. key names the row so a repeat release on the
// same row is recognised as a double click even when the first click rebuilt
// the view: mygo counts a double click by the pressed node, and a rebuild
// replaces that node, so the second release would arrive with Clicks 1 and
// only select the row again.
func (a *App) rowPointer(el ui.Element, key string, single, double, right func()) ui.Element {
	return el.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 1 && right != nil {
				right()
			}
		case ui.PointerRelease:
			if ev.Button != 0 {
				return
			}
			if ev.Clicks >= 2 {
				a.rowClickKey, a.rowClickAt = "", time.Time{}
				if double != nil {
					double()
				}
				return
			}
			now := time.Now()
			if key != "" && double != nil && a.rowClickKey == key && now.Sub(a.rowClickAt) <= doubleClickWindow {
				a.rowClickKey, a.rowClickAt = "", time.Time{}
				double()
				return
			}
			a.rowClickKey, a.rowClickAt = key, now
			if single != nil {
				single()
			}
		}
	})
}

// keyedBool returns a persistent bool signal for a row keyed by k, starting at
// v when it is first made.
func (a *App) keyedBool(k string, v bool) *ui.Signal[bool] {
	if a.keyBools == nil {
		a.keyBools = map[string]*ui.Signal[bool]{}
	}
	if s, ok := a.keyBools[k]; ok {
		return s
	}
	s := ui.NewSignal(v)
	a.keyBools[k] = s
	return s
}

// menuPopSig returns the popover open signal of the menu at index i.
func (a *App) menuPopSig(i int) *ui.Signal[bool] {
	if a.menuSigs == nil {
		a.menuSigs = map[int]*ui.Signal[bool]{}
	}
	sig, ok := a.menuSigs[i]
	if !ok {
		sig = ui.NewSignal(a.menuOpen.Peek() == i)
		a.menuSigs[i] = sig
	}
	return sig
}

// dialogSig returns the persistent open signal of the dialog at the call site.
func (a *App) dialogSig(key string) *ui.Signal[bool] {
	if a.dialogSigs == nil {
		a.dialogSigs = map[string]*ui.Signal[bool]{}
	}
	sig, ok := a.dialogSigs[key]
	if !ok {
		sig = ui.NewSignal(true)
		a.dialogSigs[key] = sig
	}
	return sig
}

// cellMenuSig returns the context menu's open signal for cell i.
func (a *App) cellMenuSig(i int) *ui.Signal[bool] {
	if a.cellMenuSigs == nil {
		a.cellMenuSigs = map[int]*ui.Signal[bool]{}
	}
	sig, ok := a.cellMenuSigs[i]
	if !ok {
		sig = ui.NewSignal(false)
		a.cellMenuSigs[i] = sig
	}
	return sig
}

// openCellMenu opens the context menu on cell i at p, closing any other.
func (a *App) openCellMenu(i int, p ui.Point) {
	st := &a.playerPage
	// The 字幕 sub-menu lists the candidates beside the cell's video: make sure
	// they belong to the file the cell holds before the rows are built.
	if i >= 0 && i < st.split && st.cells[i].local {
		if a.subtitlePrepare(&st.cells[i]) {
			a.updateCellSubtitle(&st.cells[i])
		}
	}
	st.cellMenuFor = i
	st.cellMenuX, st.cellMenuY = p.X, p.Y
	a.cellMenuPos.Set(p)
	a.closeSubMenuFlyout()
	for j, sig := range a.cellMenuSigs {
		if j != i {
			sig.Set(false)
		}
	}
	a.cellMenuSig(i).Set(true)
}

// closeCellMenu closes any open cell context menu.
func (a *App) closeCellMenu() {
	for _, sig := range a.cellMenuSigs {
		sig.Set(false)
	}
	a.playerPage.cellMenuFor = -1
	a.closeSubMenuFlyout()
}

// armClock ticks the toolbar clock signal once a second without rebuilding the
// view: the signal updates only the text bound to it.
func (a *App) armClock(c *ui.Context) {
	now := c.Now()
	wait := time.Second - now.Sub(now.Truncate(time.Second))
	if wait <= 0 {
		wait = time.Second
	}
	var tick func()
	tick = func() {
		if a.clock != nil {
			a.clock.Set(time.Now().Format("15:04:05"))
		}
		c.After(time.Second, tick)
	}
	c.After(wait, tick)
}

// cellVolSig returns the volume signal behind cell, making it on first use.
// The level slider draws from it so a drag repaints without a tree rebuild.
func (a *App) cellVolSig(cell *playerCell) *ui.Signal[int] {
	if a.volSigs == nil {
		a.volSigs = map[*playerCell]*ui.Signal[int]{}
	}
	sig, ok := a.volSigs[cell]
	if !ok {
		sig = ui.NewSignal(a.cellVolume(cell))
		a.volSigs[cell] = sig
	}
	return sig
}

// seekSignal ticks when the seek bar's pointer or preview state changes; the
// bar's drawing and its time pill follow it without rebuilding the tree.
func (a *App) seekSignal() *ui.Signal[int] {
	if a.seek == nil {
		a.seek = ui.NewSignal(0)
	}
	return a.seek
}

// bumpSeek tells the seek bar's bindings that its state changed.
func (a *App) bumpSeek() {
	sig := a.seekSignal()
	sig.Set(sig.Peek() + 1)
}

// wallPointerMoved restarts the wall's idle clock when the pointer moves.
func (a *App) wallPointerMoved(x, y float32) {
	st := a.wallHover.Peek()
	now := time.Now().UnixNano()
	if c := currentCtx(); c != nil {
		now = c.Now().UnixNano()
	} else if a.mainCtx != nil {
		now = a.mainCtx.Now().UnixNano()
	}
	changed := !st.on || x != st.x || y != st.y
	if changed {
		st.at = now
	}
	st.on, st.x, st.y = true, x, y
	if a.wallHover.Peek() != st {
		a.wallHover.Set(st)
	}
}

// wallPointerHover records the pointer entering or leaving the picture area.
// Entering does not restart the idle clock: only a real move wakes it.
func (a *App) wallPointerHover(in bool) {
	st := a.wallHover.Peek()
	if st.on == in {
		return
	}
	st.on = in
	a.wallHover.Set(st)
}

// playerChanged tells the wall and its transport that player state changed.
func (a *App) playerChanged() {
	a.touchPlayer()
	a.touchTransport()
	a.updateChrome()
}

// revThemeKey combines a region's revision with the appearance, for a region
// whose build snapshots derived colours.
func (a *App) revThemeKey(sig *ui.Signal[int]) func() string {
	return func() string {
		return strconv.Itoa(sig.Get()) + "|" + a.theme.Get()
	}
}

// stageFillLive is stageFill bound to the appearance signal.
func (a *App) stageFillLive() s.Color {
	if a.theme != nil {
		a.theme.Get()
	}
	return a.stageFill()
}

// titleFillLive is titleFill bound to the appearance signal.
func (a *App) titleFillLive() s.Color {
	if a.theme != nil {
		a.theme.Get()
	}
	return a.titleFill()
}

// setCellHover records the wall cell under the pointer.
func (a *App) setCellHover(i int, in bool) {
	if a.cellHover == nil {
		return
	}
	if in {
		if a.cellHover.Peek() != i {
			a.cellHover.Set(i)
		}
		return
	}
	if a.cellHover.Peek() == i {
		a.cellHover.Set(-1)
	}
}

// setFocusHover records whether one of the focus layer's edge bands holds the
// pointer. bit 1 is the top band, bit 2 the bottom.
func (a *App) setFocusHover(bit int, in bool) {
	if a.focusHover == nil {
		return
	}
	cur := a.focusHover.Peek()
	if in {
		cur |= bit
	} else {
		cur &^= bit
	}
	if a.focusHover.Peek() != cur {
		a.focusHover.Set(cur)
	}
	a.updateChrome()
}

// startGridEnter slides a new split's slots up into place once.
func (a *App) startGridEnter() {
	if a.enterProg == nil {
		return
	}
	a.gridEnterAt = time.Now()
	a.enterProg.Set(0)
	a.after("gridenter", 16*time.Millisecond, a.tickGridEnter)
}

func (a *App) tickGridEnter() {
	elapsed := time.Since(a.gridEnterAt)
	const dur = 250 * time.Millisecond
	if elapsed >= dur {
		a.enterProg.Set(1)
		a.gridEnterAt = time.Time{}
		return
	}
	a.enterProg.Set(float32(elapsed) / float32(dur))
	a.after("gridenter", 16*time.Millisecond, a.tickGridEnter)
}

// transportKeyHoldAt reports whether a key seek's wake-up is still fresh.
func (a *App) transportKeyHoldAt(now time.Time) bool {
	if a.chromeShownAt.IsZero() {
		return false
	}
	return now.Sub(a.chromeShownAt) < wallIdle
}

// chromeTarget computes the overlay layer's want for the current page: near
// brings it up (pointer or entry), hold keeps it up (paused picture or key
// seek), linger is the grace after the pointer leaves.
func (a *App) chromeTarget(now time.Time) (near, hold bool, linger time.Duration) {
	h := a.wallHover.Peek()
	if a.focusCell >= 0 {
		near = a.focusHover.Peek() != 0
		hold = a.transportKeyHoldAt(now)
		if i := a.focusCell; i >= 0 && i < a.playerPage.split {
			if cell := &a.playerPage.cells[i]; cell.local && cell.paused {
				hold = true
			}
		}
		return near, hold, 1500 * time.Millisecond
	}
	if a.bareMode {
		moved := h.on && now.Sub(time.Unix(0, h.at)) < wallIdle
		entry := !a.bareChromeAt.IsZero() && now.Sub(a.bareChromeAt) < wallIdle
		height := float32(800)
		if c := currentCtx(); c != nil {
			height = c.Size().Peek().Height
		} else if a.mainCtx != nil {
			height = a.mainCtx.Size().Peek().Height
		}
		near = entry || moved || (h.on && (h.y < 26 || h.y > height-80)) || a.transportKeyHoldAt(now)
		if target := a.transportTarget(); target >= 0 {
			if v := a.playerPage.cells[target].video; v != nil && !v.Playing() {
				hold = true
			}
		}
		return near, hold, 1500 * time.Millisecond
	}
	near = h.on && now.Sub(time.Unix(0, h.at)) < wallIdle
	hold = a.transportKeyHoldAt(now)
	return near, hold, 0
}

// updateChrome eases the shared overlay opacity toward what the current page
// wants and publishes it on the chrome signal. Timers keep the fade moving and
// wake it when the idle period is up, so a still picture never leaves the layer
// up forever.
func (a *App) updateChrome() {
	if a.chrome == nil {
		return
	}
	now := time.Now()
	var c *ui.Context
	if cur := currentCtx(); cur != nil {
		c = cur
		now = c.Now()
	} else if a.mainCtx != nil {
		c = a.mainCtx
		now = c.Now()
	}
	near, hold, linger := a.chromeTarget(now)
	if near {
		a.transportShown = true
		a.transportHideAt = now.Add(linger)
	}
	target := float32(0)
	if near || hold || (a.transportShown && now.Before(a.transportHideAt)) {
		target = 1
	}
	needFrame := a.transportFade.step(now, target)
	a.chrome.Set(a.transportFade.alpha)
	if c == nil {
		return
	}
	if a.transportShown && now.Before(a.transportHideAt) {
		a.after("chrome-deadline", a.transportHideAt.Sub(now), a.updateChrome)
	} else if hold {
		if left := wallIdle - now.Sub(a.chromeShownAt); left > 0 {
			a.after("chrome-deadline", left, a.updateChrome)
		}
	}
	if needFrame {
		a.after("chrome-frame", 16*time.Millisecond, a.updateChrome)
	}
}

// flashCellFor highlights cell for d so an event jump is easy to find. A later
// jump moves the deadline, so the timer follows the latest one.
func (a *App) flashCellFor(cell int, d time.Duration) {
	a.flashCell = cell
	a.flashUntil = a.uiClock().Add(d)
	until := a.flashUntil
	if a.flashUntilSig != nil {
		a.flashUntilSig.Set(until.UnixNano())
	}
	a.afterLatest("flash", until.Sub(a.uiClock()), func() {
		if a.flashUntil.Equal(until) {
			a.flashCell = -1
			a.flashUntil = time.Time{}
			if a.flashUntilSig != nil {
				a.flashUntilSig.Set(0)
			}
		}
	})
}

// holdListedMark raises the play list's transient mark on the windows showing
// the selected row for d.
func (a *App) holdListedMark(d time.Duration) {
	a.listedUntil = a.uiClock().Add(d)
	until := a.listedUntil
	if a.listedSig != nil {
		a.listedSig.Set(until.UnixNano())
	}
	a.afterLatest("listed", until.Sub(a.uiClock()), func() {
		if a.listedUntil.Equal(until) {
			a.listedUntil = time.Time{}
			if a.listedSig != nil {
				a.listedSig.Set(0)
			}
		}
	})
}

// volumePillActive reports whether the Up/Down level chip is showing on cell.
func (a *App) volumePillActive(i int) bool {
	if a.volHUD == nil {
		return false
	}
	h := a.volHUD.Peek()
	return h.cell == i && h.alpha > 0.01
}

// tickVolHUD eases the level chip out after its hold and clears it when gone.
func (a *App) tickVolHUD() {
	h := a.volHUD.Peek()
	if h.cell < 0 {
		return
	}
	elapsed := time.Since(time.Unix(0, h.at))
	switch {
	case elapsed >= volHUDFor+volHUDFadeFor:
		a.volHUD.Set(volHUDState{cell: -1})
	case elapsed > volHUDFor:
		h.alpha = 1 - float32(elapsed-volHUDFor)/float32(volHUDFadeFor)
		if h.alpha < 0 {
			h.alpha = 0
		}
		a.volHUD.Set(h)
		a.after("volhud", 16*time.Millisecond, a.tickVolHUD)
	default:
		a.after("volhud", volHUDFor-elapsed, a.tickVolHUD)
	}
}

// floatSig binds a slider to a plain float32 field: the signal is seeded from
// the field and every change writes the field back.
func (a *App) floatSig(p *float32) *ui.Signal[float64] {
	sig := ui.NewSignal(float64(*p))
	ui.Watch(sig.Get, func(v float64, _ float64) {
		*p = float32(v)
	})
	return sig
}

// float32Sig returns the persistent float32 signal behind p, as a split's size
// signal must survive the component being remade. Callers keep the field in
// step with a Watch where the field is saved.
func (a *App) float32Sig(p *float32) *ui.Signal[float32] {
	if a.binds == nil {
		a.binds = map[any]any{}
	}
	if sig, ok := a.binds[p].(*ui.Signal[float32]); ok {
		return sig
	}
	sig := ui.NewSignal(*p)
	a.binds[p] = sig
	return sig
}
