// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// toggleTreeVisible opens or folds the play list. The panel slides out of the
// window's right edge and back into it, while the wall gives up or takes back
// the room frame by frame, so the two never overlap and a toggle mid-slide
// turns around from where the panel is.
func (a *App) toggleTreeVisible() {
	a.treeVisible.Set(!a.treeVisible.Peek())
	a.savePrefs()
	a.touchMenu()
	a.touchWall()
}

// panelSlide is the play list's show/hide motion: the width alone, over a
// quick ease-out. The ease-out answers the click at once and lands softly; the
// content keeps its open width and is clipped by the travelling shell, so the
// rows inside never reflow while the panel slides.
var panelSlide = &ui.Transition{
	Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut},
	Width: true,
}

// panelGripWidth is the resize grip between the play list and the wall.
const panelGripWidth = 6

// panelWallFloor is the narrowest the wall may be left by dragging the grip.
const panelWallFloor = 120

// playListShell is the play list's column: the grip and the list inside a shell
// whose width slides between nothing and the remembered panel width. It stays
// in the layout while it folds, so the wall widens with it frame by frame; it
// is hidden only once its width has reached zero, so a closed list is neither
// seen nor read out nor reachable by the pointer.
func (a *App) playListShell(row ui.Element) {
	width := func() float32 {
		if !a.treeVisible.Get() {
			return 0
		}
		return a.libWidth.Get() + panelGripWidth
	}
	var shell ui.Element
	shell = ui.Row().Style(
		s.Height(s.Fill),
		s.NoShrink(true),
		s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr {
			return s.Of(s.Width(width()), ui.Animate(panelSlide))
		}),
	)
	moving := shell.Transitioning()
	size := shell.Size()
	shell.Hidden(func() bool {
		return !a.treeVisible.Get() && !moving.Get() && size.Get().Width <= 0.5
	})
	shell.Children(func() {
		a.playListGrip(row)
		// The list keeps its open width while the shell clips it, so the slide
		// reveals the list from the window's edge instead of reflowing it.
		ui.Box().Style(
			s.Width(func() float32 { return a.libWidth.Get() }),
			s.Height(s.Fill),
			s.NoShrink(true),
		).Children(func() {
			a.libraryPanel()
		})
	})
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
// it. The change skips the slide so the grip follows the pointer 1:1 and the
// panel does not lag behind a drag.
func (a *App) setPanelWidth(w float32) {
	w = clampPanelWidth(w)
	if c := currentCtx(); c != nil {
		c.DisableAnimations()
	}
	if a.libWidth != nil {
		a.libWidth.Set(w)
	}
	a.lib.width = w
	a.savePrefs()
}
