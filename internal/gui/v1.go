// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"
)

// The helpers here bridge the app's plain pointer-bound fields to mygo 1.0's
// signal-bound widgets. The view is rebuilt from a revision signal whenever the
// app invalidates it, so a binding only has to keep the signal and the field in
// step.

type strBind struct {
	sig  *ui.Signal[string]
	last string
}

type boolBind struct {
	sig  *ui.Signal[bool]
	last bool
}

type floatBind struct {
	sig  *ui.Signal[float64]
	last float32
}

type f32Bind struct {
	sig  *ui.Signal[float32]
	last float32
}

// strSig returns the signal behind p, making it on first use.
func (a *App) strSig(p *string) *ui.Signal[string] {
	if a.binds == nil {
		a.binds = map[any]any{}
	}
	if b, ok := a.binds[p].(*strBind); ok {
		return b.sig
	}
	b := &strBind{sig: ui.NewSignal(*p), last: *p}
	a.binds[p] = b
	return b.sig
}

// boolSig returns the signal behind p, making it on first use.
func (a *App) boolSig(p *bool) *ui.Signal[bool] {
	if a.binds == nil {
		a.binds = map[any]any{}
	}
	if b, ok := a.binds[p].(*boolBind); ok {
		return b.sig
	}
	b := &boolBind{sig: ui.NewSignal(*p), last: *p}
	a.binds[p] = b
	return b.sig
}

// floatSig returns the float64 signal behind a float32 field, as Slider edits.
func (a *App) floatSig(p *float32) *ui.Signal[float64] {
	if a.binds == nil {
		a.binds = map[any]any{}
	}
	if b, ok := a.binds[p].(*floatBind); ok {
		return b.sig
	}
	b := &floatBind{sig: ui.NewSignal(float64(*p)), last: *p}
	a.binds[p] = b
	return b.sig
}

// float32Sig returns the float32 signal behind p, as Split edits.
func (a *App) float32Sig(p *float32) *ui.Signal[float32] {
	if a.binds == nil {
		a.binds = map[any]any{}
	}
	if b, ok := a.binds[p].(*f32Bind); ok {
		return b.sig
	}
	b := &f32Bind{sig: ui.NewSignal(*p), last: *p}
	a.binds[p] = b
	return b.sig
}

// syncBinds copies values between the App fields and the signals of their
// widgets: a value the app wrote itself reaches the control, and a value the
// user changed in a widget (a popover dismissed by a press outside) reaches
// the field.
//
// Setting a signal runs its effects at once, and an effect may call back into
// invalidate (a dialog watch closing its flag). That nested call must not
// rebuild or touch the bind map while it is being ranged over, so it only
// marks another pass, which runs here before the caller bumps the revision.
func (a *App) syncBinds() {
	if a.syncing {
		a.syncAgain = true
		return
	}
	a.syncing = true
	defer func() { a.syncing = false }()
	for {
		a.syncAgain = false
		for k, v := range a.binds {
			switch b := v.(type) {
			case *strBind:
				p := k.(*string)
				if *p != b.last {
					b.last = *p
					b.sig.Set(*p)
				} else if b.sig.Peek() != *p {
					*p = b.sig.Peek()
					b.last = *p
				}
			case *boolBind:
				p := k.(*bool)
				if *p != b.last {
					b.last = *p
					b.sig.Set(*p)
				} else if b.sig.Peek() != *p {
					*p = b.sig.Peek()
					b.last = *p
				}
			case *f32Bind:
				p := k.(*float32)
				if *p != b.last {
					b.last = *p
					b.sig.Set(*p)
				} else if b.sig.Peek() != *p {
					*p = b.sig.Peek()
					b.last = *p
				}
			case *floatBind:
				p := k.(*float32)
				if *p != b.last {
					b.last = *p
					b.sig.Set(float64(*p))
				} else if float32(b.sig.Peek()) != *p {
					*p = float32(b.sig.Peek())
					b.last = *p
				}
			}
		}
		if !a.syncAgain {
			return
		}
	}
}

// textInput is ui.TextInputBase bound to a plain string field: user edits
// write the field back at once.
func (a *App) textInput(p *string) *ui.TextInputElement {
	sig := a.strSig(p)
	return ui.TextInputBase(sig).OnChange(func() { *p = sig.Peek() })
}

// textArea is ui.TextAreaBase bound to a plain string field.
func (a *App) textArea(p *string) *ui.TextAreaElement {
	sig := a.strSig(p)
	return ui.TextAreaBase(sig).OnChange(func() { *p = sig.Peek() })
}

// checkbox is ui.Checkbox bound to a plain bool field.
func (a *App) checkbox(p *bool, label string) ui.Element {
	sig := a.boolSig(p)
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
		// A menu opened by state before its first frame starts open; the
		// popover's own dismiss closes it back to a.menuOpen.
		sig = ui.NewSignal(a.menuOpen == i)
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

// wakeAfter asks for a frame after d, keeping at most one wake timer pending:
// an earlier wake already asked for covers a later one.
func (a *App) wakeAfter(d time.Duration) {
	if d < 0 {
		d = 0
	}
	c := ui.Current()
	at := c.Now().Add(d)
	if !a.wakeAt.IsZero() && !at.Before(a.wakeAt) {
		return
	}
	a.wakeAt = at
	c.After(d, func() {
		a.wakeAt = time.Time{}
		a.invalidate()
	})
}

// invalidateSoon is for state a hover or pointer-move callback changed. mygo 1.0
// runs each node's callback of one event in its own batch, and rebuilding
// inside the first replaces the elements the rest of the chain still names; the
// rebuild is queued to the end of the event instead.
func (a *App) invalidateSoon() {
	if a.invSoon {
		return
	}
	a.invSoon = true
	ui.Current().After(0, func() {
		a.invSoon = false
		a.invalidate()
	})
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
		if a.clockSig != nil {
			a.clockSig.Set(time.Now().Format("15:04:05"))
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
	if a.seekSig == nil {
		a.seekSig = ui.NewSignal(0)
	}
	return a.seekSig
}

// bumpSeek tells the seek bar's bindings that its state changed.
func (a *App) bumpSeek() {
	sig := a.seekSignal()
	sig.Set(sig.Peek() + 1)
}

// setPop sets a popover's open field and its bound signal without rebuilding
// the tree: a rebuild would replace the anchor element, and the layer anchored
// to the old node would dismiss the popover it was just asked to open.
func (a *App) setPop(p *bool, on bool) {
	*p = on
	a.boolSig(p).Set(on)
}

// wallPointerMoved restarts the wall's idle clock when the pointer moves.
func (a *App) wallPointerMoved(x, y float32) {
	now := ui.Current().Now()
	changed := !a.wallPointerOn || x != a.wallPointerX || y != a.wallPointerY
	if changed {
		a.wallPointerAt = now
	}
	a.wallPointerOn = true
	a.wallPointerX, a.wallPointerY = x, y
	if changed {
		a.invalidateSoon()
	}
}

// wallPointerHover records the pointer entering or leaving the picture area.
// Entering does not restart the idle clock: a rebuilt tree re-enters the same
// element, and only a real move (wallPointerMoved) wakes it.
func (a *App) wallPointerHover(in bool) {
	if a.wallPointerOn == in {
		return
	}
	a.wallPointerOn = in
	a.invalidateSoon()
}
