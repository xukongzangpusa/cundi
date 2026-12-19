// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) toggleTreeVisible() {
	a.treeVisible = !a.treeVisible
	a.animateTree(a.treeVisible)
	a.savePrefs()
	a.refreshMenu()
	a.invalidate()
}

// treeAnimFor is how long the play list takes to grow out of the frame or fold
// back into it. IINA's sidebar takes 0.24s and eases in, so the panel leaves
// slowly and lands with the pictures already settled.
const treeAnimFor = 240 * time.Millisecond

// animateTree starts the play list's slide. The window and the panel travel
// together, so the pictures keep the size they had: the list grows out of the
// frame as PotPlayer's does, only smoothly. The OS owns the bounds while the
// window is maximized or full screen, and tests run without one, so both take
// the change at once instead.
func (a *App) animateTree(show bool) {
	w := a.win
	if w == nil || w.IsMaximized() || w.IsFullScreen() {
		return
	}
	delta := int(math.Round(float64(clampPanelWidth(a.lib.width)+panelGripWidth) * float64(a.zoomFactor())))
	if delta <= 0 {
		return
	}
	b := w.Bounds()
	// wall is the width the window has with the panel folded away: today's width
	// when showing, the target when hiding, and the running slide's own frame if
	// the operator toggles again before it lands.
	wall := b.Width
	switch {
	case a.treeAnimOn:
		wall = a.treeAnimWall
	case !show:
		wall = foldWall(b.Width, delta)
	}
	to := wall + delta
	if !show {
		to = wall
	}
	a.treeAnimOn = true
	a.treeAnimFrom, a.treeAnimTo, a.treeAnimWall = b.Width, to, wall
	a.treeAnimAt = time.Now()
	a.treeAnimWidth = a.treePanelWidth(b.Width)
	a.invalidate()
}

// foldWall is the width the window has once the play list folds away: the
// panel's pixels come off the current width. A window already narrowed past
// the panel, or one widened by a show the OS refused to resize, would fold
// below the floor, so the folded width stops at the window's minimum instead —
// skipping the slide would leave the window open at the panel's size.
func foldWall(current, delta int) int {
	if w := current - delta; w > minWindowWidth {
		return w
	}
	return minWindowWidth
}

// treePanelWidth is the whole region the play list takes while the window is at
// width, grip included: exactly the pixels the window has over the folded wall,
// in content units, so the wall never changes size during the slide.
func (a *App) treePanelWidth(width int) float32 {
	total := float32(width-a.treeAnimWall) / a.zoomFactor()
	if total < 0 {
		return 0
	}
	if max := clampPanelWidth(a.lib.width) + panelGripWidth; total > max {
		return max
	}
	return total
}

// tickTreeAnim moves the slide one frame: the window width eases toward its
// target and the panel takes exactly the pixels it grew by, so the pictures
// never change size. It asks for frames until the slide lands.
func (a *App) tickTreeAnim() {
	c := ui.Current()
	if !a.treeAnimOn {
		return
	}
	w := a.win
	if w == nil || w.IsMaximized() || w.IsFullScreen() {
		a.treeAnimOn = false
		return
	}
	p := float32(time.Since(a.treeAnimAt)) / float32(treeAnimFor)
	if p > 1 {
		p = 1
	}
	// Ease in, as the sidebar does: a slow start that gathers pace into the
	// final width.
	e := p * p
	width := int(math.Round(float64(a.treeAnimFrom) + float64(a.treeAnimTo-a.treeAnimFrom)*float64(e)))
	b := w.Bounds()
	if width != b.Width {
		w.SetBounds(mygo.Rectangle{X: b.X, Y: b.Y, Width: width, Height: b.Height})
	}
	a.treeAnimWidth = a.treePanelWidth(width)
	if p >= 1 {
		a.treeAnimOn = false
		a.treeAnimWidth = 0
		a.savePrefs()
		return
	}
	// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
	c.After(16 * time.Millisecond)
	a.invalidate()
}

// panelGripWidth is the resize grip between the play list and the wall.
const panelGripWidth = 6

// minWindowWidth is the floor the window folds back to when the play list
// hides. It matches NewWindow's MinWidth: the wall may be as narrow as the
// operator made the window, but the fold must not push below what can still be
// grabbed.
const minWindowWidth = 320
