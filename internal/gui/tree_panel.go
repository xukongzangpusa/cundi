// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// toggleTreeVisible opens or folds the play list. With a normal window the
// window itself grows or shrinks by the panel's pixels while the wall keeps its
// width, so the pictures never change size as the list comes out of or goes
// back into the frame; maximized, full screen, a window at its floor, and
// windows without bounds (tests) fold the list inside the frame instead.
func (a *App) toggleTreeVisible() {
	show := !a.treeVisible.Peek()
	from := a.panelShownWidthNow()
	a.startPanelSlide(show, from)
	a.treeVisible.Set(show)
	a.savePrefs()
	a.touchMenu()
}

// panelSlideFor is how long the play list takes to come out or fold back. The
// ease-out answers the click at once and lands softly.
const panelSlideFor = 200 * time.Millisecond

// panelGripWidth is the resize grip between the play list and the wall.
const panelGripWidth = 6

// panelWallFloor is the narrowest the wall may be left by dragging the grip.
const panelWallFloor = 120

// minWindowWidth is the floor the window folds back to when the play list
// hides. It matches NewWindow's MinWidth: the wall may be as narrow as the
// operator made the window, but the fold must not push below what can still be
// grabbed.
const minWindowWidth = 320

// playListShell is the play list's column: the grip and the list inside a shell
// whose width travels between nothing and the remembered panel width. The list
// keeps its open width while the shell clips it, so the slide reveals it from
// the window's edge instead of reflowing every row on the way. A closed list is
// hidden, so it is neither seen nor read out nor reachable by the pointer.
func (a *App) playListShell(row ui.Element) {
	// The loop that drives the slide belongs to this window and goes with the
	// page; the view is built once per page, so the old one is already gone.
	a.panelLoop = ui.OnFrame(a.stepPanelSlide)
	var shell ui.Element
	shell = ui.Row().Style(
		s.Height(s.Fill),
		s.NoShrink(true),
		s.Overflow(s.Clip),
		s.Width(func() float32 { return a.panelShellWidth() }),
	)
	shell.Hidden(func() bool {
		return !a.treeVisible.Get() && a.panelShellWidth() <= 0.5
	})
	shell.Children(func() {
		a.playListGrip(row)
		ui.Box().Style(
			s.Width(a.libWidth),
			s.Height(s.Fill),
			s.NoShrink(true),
		).Children(func() {
			a.libraryPanel()
		})
	})
}

// panelShellWidth is the width the shell is laid out at: the full open width
// while the list is shown, and while a window-resizing slide travels (the
// window's own edge reveals and covers the list, so its content is painted
// from the first frame instead of waiting for the slide to land); the slide's
// own width while the list folds inside a frame that cannot resize (maximized,
// full screen, tests); and nothing once folded. Every branch reads a signal
// (panelW or treeVisible/libWidth), so the binding that sizes the shell
// follows the slide and the list.
func (a *App) panelShellWidth() float32 {
	if a.panelAnimOn {
		return a.panelW.Get()
	}
	if a.treeVisible.Get() {
		return a.libWidth.Get() + panelGripWidth
	}
	return 0
}

// panelShownWidthNow is the width the shell shows before a toggle starts its
// slide: where the slide is if one runs, else the open or folded width. During
// a window-resizing slide it returns panelAnimNext — the exact width the
// window's outer size was last derived from — so a mid-slide reversal pairs the
// same (from, baseOuter) and lands on the exact canonical width again.
func (a *App) panelShownWidthNow() float32 {
	if a.panelAnimOn {
		if a.panelAnimResize {
			return a.panelAnimNext
		}
		return a.panelW.Peek()
	}
	if a.treeVisible.Peek() {
		return a.libWidth.Peek() + panelGripWidth
	}
	return 0
}

// startPanelSlide starts the slide from where the list shows toward where show
// asks it to go. It begins from the shown width, so a toggle mid-slide turns
// around from there; the width the wall keeps is taken once and held for the
// whole slide.
func (a *App) startPanelSlide(show bool, from float32) {
	target := float32(0)
	if show {
		target = a.libWidth.Peek() + panelGripWidth
	}
	if from == target {
		a.stopPanelSlide()
		a.panelW.Set(target)
		return
	}
	c := currentCtx()
	if c == nil {
		c = a.mainCtx
	}
	// No window, no wall page mounted (the panel is not on screen to travel):
	// take the width at once.
	if a.panelLoop == nil || c == nil || a.page == nil || a.page.Peek() != 0 {
		a.stopPanelSlide()
		a.panelW.Set(target)
		return
	}
	resize, wall := false, float32(0)
	baseOuter := 0
	if a.win != nil && !a.win.IsMaximized() && !a.win.IsFullScreen() && !a.win.IsMinimized() {
		room := c.Size().Peek().Width
		outerW := a.win.Bounds().Width
		switch {
		case a.panelAnimOn && a.panelAnimResize:
			// Mid-slide reversal: pair from with the exact outer width it
			// produced in the previous slide (not a possibly stale GetWindowRect).
			resize, wall = true, a.panelAnimWall
			baseOuter = panelTargetOuterWidth(a.panelAnimBaseOuter, a.panelAnimFrom, from, a.zoomFactor())
		case show:
			// Showing: the window grows and the wall keeps its width.
			resize, wall = true, room
			baseOuter = outerW
		default:
			// Hiding: the window gives back the panel's pixels, unless the
			// wall it would fold to is under the window's floor.
			wall = room - from
			if wall < 0 {
				wall = 0
			}
			width := float32(outerW) - float32(math.Round(float64(from*a.zoomFactor())))
			resize = width >= minWindowWidth
			if resize {
				baseOuter = outerW
			}
		}
	}
	a.panelAnimOn = true
	a.panelAnimResize = resize
	a.panelAnimBaseOuter = baseOuter
	a.panelAnimFrom, a.panelAnimTo = from, target
	a.panelAnimWall = wall
	// The slide starts its clock on its first frame, not at the click: the
	// click's own frame also rebuilds the wall and paints, and starting the
	// clock before that frame made the first step see tens of milliseconds
	// already elapsed, jumping most of the way at once and then crawling — the
	// one visible jitter of the toggle. Anchoring to the first step (also when
	// reversing mid-slide) keeps every frame's width on the ease-out curve.
	a.panelAnimAt = time.Time{}
	a.panelAnimNext = from
	if resize {
		// The window travels, the list does not: the shell holds the list at
		// its full open width for the whole slide and the window's own edge
		// reveals it as it grows or covers it as it folds. The list is then
		// drawn from the first frame — no strip of window background waiting
		// for the content to pop in once the slide lands.
		a.panelW.Set(a.libWidth.Peek() + panelGripWidth)
		a.wallLock.Set(wall)
	} else {
		a.panelW.Set(from)
	}
	if !a.panelLoop.Running() {
		a.panelLoop.Start()
	}
}

// stopPanelSlide ends the slide where it is and frees the wall, as a drag on
// the grip or a rebuilt page does.
func (a *App) stopPanelSlide() {
	a.panelAnimOn = false
	a.panelAnimResize = false
	if a.panelLoop != nil && a.panelLoop.Running() {
		a.panelLoop.Stop()
	}
	if a.wallLock != nil {
		a.wallLock.Set(0)
	}
}

// stepPanelSlide moves the slide one frame on the window's own clock. While
// the window resizes, the shell keeps the list at its open width and the wall
// keeps its own, so each frame paints the same content and the window's edge
// alone reveals or covers the list. The bounds are applied here, at the start
// of the frame: SetBounds' WM_SIZE asks the surface to draw at once, and that
// frame paints at the new size, after which this frame has nothing left to
// lay out or paint. Resizing after the frame had painted made every step paint
// twice — once at the old size and once more inside SetBounds — and a step
// that overran a refresh dropped a frame, which read as the window jittering.
func (a *App) stepPanelSlide(f ui.Frame) bool {
	if !a.panelAnimOn {
		return false
	}
	if a.panelStepping {
		// The frame SetBounds' WM_SIZE draws runs the loops again: let it lay
		// out and paint at the new size without stepping or resizing again.
		return true
	}
	a.panelStepping = true
	defer func() { a.panelStepping = false }()
	if a.panelAnimAt.IsZero() {
		a.panelAnimAt = f.Now
	}
	p := float32(f.Now.Sub(a.panelAnimAt)) / float32(panelSlideFor)
	if p < 0 {
		p = 0
	}
	if p > 1 {
		p = 1
	}
	w := a.panelAnimFrom + (a.panelAnimTo-a.panelAnimFrom)*ui.EaseOut(p)
	if p >= 1 {
		w = a.panelAnimTo
	}
	if a.panelAnimResize && a.win != nil {
		if a.win.IsMaximized() || a.win.IsFullScreen() || a.win.IsMinimized() {
			// The OS owns the bounds now: finish the slide inside the frame.
			a.panelAnimResize = false
			if a.wallLock != nil {
				a.wallLock.Set(0)
			}
		}
	}
	if a.panelAnimResize && a.win != nil {
		a.panelAnimNext = w
		if p >= 1 {
			// Land before the last bounds: the frame that size draws already
			// lays out with the wall released and the shell at its remembered
			// width, so landing needs no second paint.
			a.landPanelSlide()
			a.setPanelWindowWidth(a.panelAnimTo)
			return false
		}
		a.setPanelWindowWidth(w)
		return true
	}
	a.panelW.Set(w)
	if p >= 1 {
		a.panelAnimOn = false
		a.savePrefs()
		return false
	}
	return true
}

// landPanelSlide finishes a window-resizing slide once its final outer width
// is applied, releasing the wall and recording preferences.
func (a *App) landPanelSlide() {
	a.panelAnimOn = false
	a.panelAnimResize = false
	a.panelW.Set(a.panelAnimTo)
	if a.wallLock != nil {
		a.wallLock.Set(0)
	}
	a.savePrefs()
}

// panelShownInRoom is the list's layout width in a content room of room layout
// DIPs when the wall is held at wall layout DIPs.
func panelShownInRoom(room, wall float32) float32 {
	w := room - wall
	if w < 0 {
		return 0
	}
	return w
}

// setPanelWindowWidth sets the window's outer width for the next slide step,
// keeping its outer position and height exactly where they were. It uses
// SetBounds on Bounds (outer DIPs), never SetContentSize: MyGo's Windows
// SetContentBounds places the outer left/top at the client origin and sizes
// the frame via AdjustWindowRectEx while WM_NCCALCSIZE trims DefWindowProc's
// borders, so every animation frame shifts the window right and adds/subtracts
// border pixels (height grows, width drifts). Setting absolute outer width
// from the slide's starting outer width by delta is exact in both directions.
func (a *App) setPanelWindowWidth(shown float32) {
	w := a.win
	if w == nil || w.IsMaximized() || w.IsFullScreen() || w.IsMinimized() {
		return
	}
	b := w.Bounds()
	if b.Width <= 0 || b.Height <= 0 {
		return
	}
	width := panelTargetOuterWidth(a.panelAnimBaseOuter, a.panelAnimFrom, shown, a.zoomFactor())
	if width == b.Width {
		return
	}
	w.SetBounds(mygo.Rectangle{X: b.X, Y: b.Y, Width: width, Height: b.Height})
}

// panelTargetOuterWidth is the outer window width in window DIPs (for
// Window.SetBounds) for a shown list width of shown layout DIPs, relative to
// a slide that started with baseOuter outer DIPs and a shown panel of from
// layout DIPs. Deriving from the starting integer width by the delta (rather
// than converting wall+panel back and forth) makes a show and fold round-trip
// exact at fractional interface scales too: round(x*z) and round(-x*z)
// cancel instead of both rounding half away from zero. minWindowWidth matches
// WindowOptions.MinWidth, which (without ContentLimits) bounds the outer width.
func panelTargetOuterWidth(baseOuter int, from, shown, zoom float32) int {
	width := baseOuter + int(math.Round(float64((shown-from)*zoom)))
	if width < minWindowWidth {
		return minWindowWidth
	}
	return width
}

// playListGrip is the handle between the wall and the list: dragging it resizes
// the list within its limits and the wall's floor, a double click puts it back
// at the default width, and Left/Right do the same from the keyboard. It rides
// in the shell, so it travels with the slide.
func (a *App) playListGrip(row ui.Element) {
	hovered := ui.NewSignal(false)
	dragging := ui.NewSignal(false)
	var fromWidth, fromX float32
	grip := ui.Box().Style(
		s.Width(panelGripWidth),
		s.Height(s.Fill),
		s.NoShrink(true),
		s.Cursor(s.CursorResizeEW),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Focusable().Role(ui.RoleSplitter).Label("Divider")
	grip.OnHover(func(in bool) { hovered.Set(in) })
	grip.OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		switch k.Key {
		case ui.KeyLeft:
			a.setPanelWidth(a.libWidth.Peek() + 10)
		case ui.KeyRight:
			a.setPanelWidth(a.libWidth.Peek() - 10)
		default:
			return false
		}
		return true
	})
	grip.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			if ev.Clicks == 2 {
				a.setPanelWidth(defaultTreeWidth)
				return
			}
			fromWidth, fromX = a.libWidth.Peek(), ev.Window.X
			dragging.Set(true)
		case ui.PointerMove:
			if !dragging.Peek() {
				return
			}
			w := fromWidth - (ev.Window.X - fromX)
			maxW := float32(panelMaxWidth)
			if lim := row.LayoutBounds().W - panelGripWidth - panelWallFloor; lim < maxW {
				maxW = lim
			}
			if maxW < panelMinWidth {
				maxW = panelMinWidth
			}
			if w > maxW {
				w = maxW
			}
			a.setPanelWidth(w)
		case ui.PointerRelease, ui.PointerCancel:
			dragging.Set(false)
		}
	})
	grip.Children(func() {
		ui.Box().Style(
			s.Width(1),
			s.Height(s.Fill),
			s.Dynamic(func() s.Attr {
				if hovered.Get() || dragging.Get() {
					return s.Background(s.Palette.Accent)
				}
				return s.Background(s.Palette.Border)
			}),
		)
	})
}

// setPanelWidth moves the play list to w, clamped to its limits, and remembers
// it. The grip follows the pointer 1:1: any slide in flight stops and the
// panel lands on the pointer's width at once.
func (a *App) setPanelWidth(w float32) {
	w = clampPanelWidth(w)
	a.stopPanelSlide()
	if a.libWidth != nil {
		a.libWidth.Set(w)
	}
	if a.treeVisible.Peek() && a.panelW != nil {
		a.panelW.Set(w + panelGripWidth)
	}
	a.lib.width = w
	a.savePrefs()
}

// resetPanel closes the play list at once, without a slide, as restoring the
// default view does.
func (a *App) resetPanel() {
	a.stopPanelSlide()
	if a.panelW != nil {
		a.panelW.Set(0)
	}
}
