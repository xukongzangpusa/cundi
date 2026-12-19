// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/audio"
	"github.com/xukongzangpusa/cundi/internal/crash"
)

// dockShell is the capsule every kind of window floats: two quiet rows on the
// look's own glass, lifted off the picture by a hairline and a soft shadow.
// Row one carries the buttons, row two the clock and the track.
func (a *App) dockShell(rows func()) {
	// TODO(mygo 1.0): .Background(colors().glass) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(6), style.Padding(8, 12), style.Radius(12), style.Background(colors().glass), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 30, Spread: 0, Color: style.RGBA(0, 0, 0, 0.4)})).Children(rows)
}

// dockButton is one control on the capsule: a square well that only shows its
// wash under the pointer. size 0 is a tiny corner switch, 1 a step button,
// 2 the play key.
func (a *App) dockButton(name, tip string, size int, ink style.Color, disabled bool, fn func()) ui.Element {
	side, iconSize := float32(22), float32(12)
	switch size {
	case 1:
		side, iconSize = 26, 14
	case 2:
		side, iconSize = 30, 17
	}
	btn := ui.ButtonBase().Style(style.Width(side), style.Height(side), style.Align(style.Center), style.Justify(style.Center), style.Radius(6), style.Cursor(style.CursorPointer)).Tooltip(tip)
	if disabled {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		btn = btn.Disabled(true).Style(ui.LiveOpacity(0.35))
	} else {
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if btn.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			btn = btn.Background(colors().wash)
		}
		if fn != nil {
			btn = btn.OnClick(fn)
		}
	}
	btn.Children(func() { icon(name, iconSize, ink) })
	return btn
}

// dockCompact reports whether the capsule is too narrow for its side clusters:
// the level slider and the ± step buttons step aside first, while the seek line
// and its clocks always stay. Only a genuinely narrow capsule drops them; a
// player window's own bar keeps the whole dock the proposal drew.
func (a *App) dockCompact() bool {
	return a.transportWidth > 0 && a.transportWidth < 360
}

// transportInToolbar reports whether the wall is dense enough that the picked
// window's transport leaves the picture and docks above the toolbar. Up to nine
// windows keep the floating capsule; a 16-way wall and beyond would otherwise
// sit on the windows below it.
func (a *App) transportInToolbar() bool {
	return a.playerPage.split > 9
}

// dockVolume is the capsule's left cluster: the window's sound switch and, when
// there is room, its level inline beside it — one bar at rest, as the reference
// player keeps it. The cell keeps its own choice even while stopped; the global
// switch only makes the control inert.
func (a *App) dockVolume(i int, cell *playerCell, compact bool) {
	p := colors()
	name, tip := "volume", T("wall.muteThis")
	ink := p.stageInk
	if !cell.audio {
		name, tip, ink = "mute", T("wall.unmuteThis"), p.stageMuted
	}
	ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
		mb := a.dockButton(name, tip, 0, ink, !a.playerPage.audioOn, func() { a.togglePlayerCellAudio(i) })
		mb.Label(fmt.Sprintf(T("player.windowAudio"), i+1))
		if !compact {
			a.volumeSlider(i, cell)
		}
	})
}

// dockStop is the capsule's right-hand stop: live while a stream pulls or a
// file holds a picture, inert on an empty slot.
func (a *App) dockStop(i int, cell *playerCell) {
	on := cell.state == cellPlaying || cell.state == cellLoading ||
		cell.state == cellReconnecting || (cell.local && cell.video != nil)
	a.dockButton("stop", T("wall.stopThisCell"), 0, colors().stageMuted, !on, func() {
		a.stopPlayerCell(i)
		a.invalidate()
	})
}

// toolbarTransport docks the picked window's controls above the strip on a
// dense wall instead of floating them over the pictures. The timeline sits on
// the left and the sound cluster on the right, so the two never trade places
// and the bar covers no window.
func (a *App) toolbarTransport() {
	c := ui.Current()
	i := a.transportTarget()
	if i < 0 {
		return
	}
	cell := &a.playerPage.cells[i]
	p := colors()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	a.transportWidth = w
	compact := w < 820
	ui.Row().Style(style.Height(34), style.Width(style.Fill), style.Padding(0, 10), style.Gap(6), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case cell.local && cell.video != nil && cell.stream != nil:
			vp := cell.video
			pos, total := a.localPosition(cell), vp.Duration()
			step, stepSec := a.seekStep(), a.seekStepSeconds()
			if !compact {
				a.dockButton("skipback", fmt.Sprintf(T("player.rewindSecs"), stepSec), 1,
					p.stageInk, false, func() { a.seekLocalCell(i, a.localSeekBase(cell)-step) })
			}
			name, tip := "play", T("common.play")
			if vp.Playing() {
				name, tip = "pause", T("player.pause")
			}
			a.dockButton(name, tip, 2, p.stageInk, false, func() { a.toggleLocalPause(cell) })
			if !compact {
				a.dockButton("skipfwd", fmt.Sprintf(T("player.forwardSecs"), stepSec), 1,
					p.stageInk, false, func() { a.seekLocalCell(i, a.localSeekBase(cell)+step) })
			}
			// TODO(mygo 1.0): .TextColor(p.stageInk) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(mediaClock(pos)).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(p.stageInk), style.SingleLine(true))
			if total.Seconds() > 1 {
				a.localSeekBar(i, cell, total, pos)
			} else {
				// TODO(mygo 1.0): .Background(p.track) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Grow(1), style.Height(3), style.Radius(2), style.Background(p.track))
			}
			// TODO(mygo 1.0): .TextColor(p.stageMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(mediaClock(total)).Style(style.FontSize(11), style.TextColor(p.stageMuted), style.SingleLine(true))
			loopInk := p.stageMuted
			if cell.loop {
				loopInk = style.Palette.Accent
			}
			a.dockButton("refresh", T("player.loop"), 0, loopInk, false, func() {
				cell.loop = !cell.loop
				a.invalidate()
			})
			a.dockStop(i, cell)
		case !cell.local && cell.video != nil && cell.state == cellPlaying:
			vp := cell.video
			// TODO(mygo 1.0): .TextColor(p.stageInk) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(mediaClock(vp.Position())).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(p.stageInk), style.SingleLine(true))
			// TODO(mygo 1.0): .Background(p.track) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Grow(1), style.Height(3), style.Radius(2), style.Background(p.track)).Children(func() {
				// TODO(mygo 1.0): .Background(p.success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(3), style.Radius(2), style.Background(p.success))
			})
			ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
				dot(p.success, 5)
				if !compact {
					// TODO(mygo 1.0): .TextColor(p.stageMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(T("wall.live")).Style(style.FontSize(11), style.TextColor(p.stageMuted), style.SingleLine(true))
				}
			})
			a.dockButton("camera", T("wall.snapshotHint"), 0, p.stageMuted, cell.stream == nil,
				func() { a.captureCell(i) })
			a.dockStop(i, cell)
		default:
			status := T("state.notPlaying")
			switch cell.state {
			case cellLoading:
				status = T("state.pulling")
			case cellReconnecting:
				status = T("state.reconnecting")
			case cellError:
				status = T("state.playFailed")
			}
			a.dockButton("play", T("wall.start"), 2, p.stageInk,
				strings.TrimSpace(cell.addr) == "", func() { a.playPlayerCell(i) })
			if !compact {
				// TODO(mygo 1.0): .TextColor(p.stageMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(status).Style(style.FontSize(11), style.TextColor(p.stageMuted), style.SingleLine(true))
			}
			// TODO(mygo 1.0): .Background(p.track) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Grow(1), style.Height(3), style.Radius(2), style.Background(p.track))
			a.dockStop(i, cell)
		}
		// The sound always closes the row: the timeline owns the left.
		a.dockVolume(i, cell, compact)
	})
}

// liveTransport is the live window's dock: a live stream has no end to reach,
// so its track stays full and the clock counts how long it has played.
func (a *App) liveTransport(i int) {
	cell := &a.playerPage.cells[i]
	vp := cell.video
	if vp == nil {
		return
	}
	p := colors()
	compact := a.dockCompact()
	a.dockShell(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
			a.dockVolume(i, cell, compact)
			ui.Spacer()
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				a.dockButton("camera", T("wall.snapshotHint"), 0, p.stageMuted, cell.stream == nil,
					func() { a.captureCell(i) })
				a.dockStop(i, cell)
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.stageInk) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(mediaClock(vp.Position())).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(p.stageInk), style.SingleLine(true))
			// TODO(mygo 1.0): .Background(p.track) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Grow(1), style.Height(3), style.Radius(2), style.Background(p.track)).Children(func() {
				// TODO(mygo 1.0): .Background(p.success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(3), style.Radius(2), style.Background(p.success))
			})
			ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
				dot(p.success, 5)
				// TODO(mygo 1.0): .TextColor(p.stageMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(T("wall.live")).Style(style.FontSize(11), style.TextColor(p.stageMuted), style.SingleLine(true))
			})
		})
	})
}

// idleTransport is the dock for a window that is stopped, empty, pulling or
// failed. It has no timeline to scrub, but it still carries the window's sound
// switch and the key that starts it, so the selected window can be prepared
// before it plays.
func (a *App) idleTransport(i int) {
	cell := &a.playerPage.cells[i]
	p := colors()
	status, ink := T("state.notPlaying"), p.stageMuted
	switch cell.state {
	case cellLoading:
		status, ink = T("state.pulling"), p.stageWarning
	case cellReconnecting:
		status, ink = T("state.reconnecting"), p.stageWarning
	case cellError:
		status, ink = T("state.playFailed"), p.stageDanger
	}
	compact := a.dockCompact()
	tip := T("wall.start")
	if cell.state == cellError {
		tip = T("wall.repull")
	}
	a.dockShell(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
			a.dockVolume(i, cell, compact)
			ui.Spacer()
			a.dockButton("play", tip, 2, p.stageInk, strings.TrimSpace(cell.addr) == "",
				func() { a.playPlayerCell(i) })
			ui.Spacer()
			a.dockStop(i, cell)
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				dot(ink, 6)
				// TODO(mygo 1.0): .TextColor(p.stageMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(status).Style(style.FontSize(11), style.TextColor(p.stageMuted), style.SingleLine(true))
			})
			// TODO(mygo 1.0): .Background(p.track) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Grow(1), style.Height(3), style.Radius(2), style.Background(p.track))
			// TODO(mygo 1.0): .TextColor(p.stageMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(mediaClock(0)).Style(style.FontSize(11), style.TextColor(p.stageMuted), style.SingleLine(true))
		})
	})
}

// localTransport is the local file's dock: the sound and level on the left,
// ±N s around the play key in the middle, loop and stop on the right; the
// second row carries the clock, the seek line and the film's length.
func (a *App) localTransport(i int) {
	cell := &a.playerPage.cells[i]
	vp := cell.video
	if vp == nil {
		return
	}
	p := colors()
	pos := a.localPosition(cell)
	total := vp.Duration()
	playing := vp.Playing()
	step := a.seekStep()
	stepSec := a.seekStepSeconds()
	compact := a.dockCompact()
	a.dockShell(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
			a.dockVolume(i, cell, compact)
			ui.Spacer()
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				if !compact {
					a.dockButton("skipback", fmt.Sprintf(T("player.rewindSecs"), stepSec), 1, p.stageInk, false,
						func() { a.seekLocalCell(i, a.localSeekBase(cell)-step) })
				}
				name, tip := "play", T("common.play")
				if playing {
					name, tip = "pause", T("player.pause")
				}
				a.dockButton(name, tip, 2, p.stageInk, false, func() { a.toggleLocalPause(cell) })
				if !compact {
					a.dockButton("skipfwd", fmt.Sprintf(T("player.forwardSecs"), stepSec), 1, p.stageInk, false,
						func() { a.seekLocalCell(i, a.localSeekBase(cell)+step) })
				}
			})
			ui.Spacer()
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				loopInk := p.stageMuted
				if cell.loop {
					loopInk = style.Palette.Accent
				}
				a.dockButton("refresh", T("player.loop"), 0, loopInk, false, func() {
					cell.loop = !cell.loop
					a.invalidate()
				})
				a.dockStop(i, cell)
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.stageInk) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(mediaClock(pos)).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(p.stageInk), style.SingleLine(true)).Tooltip(T("player.timeHint"))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if total.Seconds() > 1 {
				a.localSeekBar(i, cell, total, pos)
			} else {
				// A container without a length has no bar to drag: show the track.
				// TODO(mygo 1.0): .Background(p.track) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Grow(1), style.Height(3), style.Radius(2), style.Background(p.track))
			}
			// TODO(mygo 1.0): .TextColor(p.stageMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(mediaClock(total)).Style(style.FontSize(11), style.TextColor(p.stageMuted), style.SingleLine(true))
		})
	})
}

// volumeKeyStep is what one Up or Down press moves the wall's level by.
const volumeKeyStep = 5

// volHUDFor is how long the level stays named on the window after a key press,
// and volHUDFadeFor how long it then takes to go: the reference player shows an
// OSD the instant the key lands (no fade-in, or the feedback feels late) and
// fades it out over half a second, twice the control bar's pace.
const (
	volHUDFor     = 1200 * time.Millisecond
	volHUDFadeFor = 500 * time.Millisecond
)

// volumePill draws the Up/Down feedback on the window that owns the sound: the
// speaker and its level in the picture's top-left corner, where the sound badge
// already lives. It reports whether it drew, so the plain badge steps aside for
// that moment. No window number rides along — the picture is its own label.
func (a *App) volumePill(i int) bool {
	c := ui.Current()
	if a.volHUDAt.IsZero() || a.volHUDCell != i {
		return false
	}
	elapsed := time.Since(a.volHUDAt)
	alpha := float32(1)
	switch {
	case elapsed >= volHUDFor+volHUDFadeFor:
		return false
	case elapsed > volHUDFor:
		alpha = 1 - float32(elapsed-volHUDFor)/float32(volHUDFadeFor)
		// Keep the frames coming while the pill is on its way out.
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(16 * time.Millisecond)
	default:
		// The fade must start on time even if the picture stops repainting.
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(volHUDFor - elapsed)
	}
	p := colors()
	// TODO(mygo 1.0): .Background(p.glass) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Position(style.Absolute), style.Left(8), style.Top(8), style.Height(22), style.Padding(0, 9), style.Align(style.Center), style.Justify(style.Center), style.Radius(11), style.Background(p.glass), style.Opacity(alpha)).IgnoreInput(true).Children(func() {
		ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
			icon("volume", 12, p.stageSuccess)
			// TODO(mygo 1.0): .TextColor(p.stageInk) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d%%", a.volHUDLevel).Style(style.FontSize(11), style.TextColor(p.stageInk), style.SingleLine(true))
		})
	})
	return true
}

// stepVolume moves the selected window's level by delta percent and shows it on
// that window, which is the feedback even when the transport is not on screen.
func (a *App) stepVolume(delta int) {
	st := &a.playerPage
	i := st.audioFocus
	if i < 0 || i >= st.split {
		i = st.active
	}
	if i < 0 || i >= st.split {
		return
	}
	cur := a.cellVolume(&st.cells[i])
	next := cur + delta
	if next < 0 {
		next = 0
	}
	if next > 100 {
		next = 100
	}
	if next == cur {
		return
	}
	a.setCellVolume(i, next)
	a.volHUDAt, a.volHUDCell, a.volHUDLevel = time.Now(), i, next
	a.invalidate()
}

// volumeKeysActive reports whether Up and Down drive the selected window's level
// instead of the grid selection: whenever the one outlet is really sounding, so
// the keys behave like a player's volume keys. A silent wall keeps them for
// navigation.
func (a *App) volumeKeysActive() bool {
	st := &a.playerPage
	if !st.audioOn || st.audioFocus < 0 || st.audioFocus >= st.split {
		return false
	}
	return st.cells[st.audioFocus].sink != nil
}

// cellVolume is the level this window remembers. A window that never had one
// starts at the wall's saved default, so upgrading keeps the old behaviour until
// the operator sets a per-window level.
func (a *App) cellVolume(cell *playerCell) int {
	if !cell.volumeSet {
		return a.playerPage.volume
	}
	if cell.volume < 0 {
		return 0
	}
	if cell.volume > 100 {
		return 100
	}
	return cell.volume
}

// setCellVolume stores the level on the window and, if it is the one sounding,
// applies it to its sink. Selecting another window later opens that window's
// sink at this remembered level.
func (a *App) setCellVolume(i, percent int) {
	if i < 0 || i >= len(a.playerPage.cells) {
		return
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	cell := &a.playerPage.cells[i]
	if cell.volumeSet && cell.volume == percent {
		return
	}
	cell.volume, cell.volumeSet = percent, true
	if cell.sink != nil {
		cell.sink.SetVolume(percent)
	}
	a.invalidate()
}

// volumeSlider is the transport's level control for the selected window: press
// or drag anywhere on the track to set it, as VLC and PotPlayer put one next to
// the clock.
func (a *App) volumeSlider(i int, cell *playerCell) {
	const (
		width    = float32(90)
		height   = float32(14)
		trackH   = float32(3)
		knobSize = float32(7)
	)
	p := colors()
	bar := ui.Box().Style(style.Width(width), style.Height(height), style.Cursor(style.CursorPointer)).
		Tooltip(fmt.Sprintf(T("player.windowVolume"), i+1))
	// TODO(mygo 1.0): PressedButton is gone: read Button of .OnPointer's ui.PointerEvent
	btn, down := bar.PressedButton()
	if down && btn == 0 {
		if w := bar.Bounds().W; w > 0 {
			// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
			px, _, _ := bar.PointerPosition()
			frac := float64(px / w)
			if frac < 0 {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			a.setCellVolume(i, int(math.Round(frac*100)))
		}
	}
	level := float32(a.cellVolume(cell)) / 100
	bar.Draw(func(pt *ui.Painter, r ui.Rect) {
		cy := r.Y + r.H/2
		pt.Fill(ui.Rect{X: r.X, Y: cy - trackH/2, W: r.W, H: trackH}, p.track, trackH/2)
		if level > 0 {
			pt.Fill(ui.Rect{X: r.X, Y: cy - trackH/2, W: r.W * level, H: trackH}, p.ink, trackH/2)
		}
		kx := r.X + r.W*level
		pt.Fill(ui.Rect{X: kx - knobSize/2, Y: cy - knobSize/2, W: knobSize, H: knobSize}, p.ink, knobSize/2)
	})
}

// localSeekBar is the dock's progress bar: a thin track and fill with a tick of
// the look's own pigment always standing at the playing position, taller under
// the pointer. A press previews the time under the pointer, the file is
// reopened when the press ends, and the bar keeps showing the target until the
// new position plays, so the tick never springs back to where it was.
func (a *App) localSeekBar(i int, cell *playerCell, total, pos time.Duration) {
	c := ui.Current()
	const (
		inset  = float32(5)
		trackH = float32(3)
	)
	p := colors()
	t := c.Theme()
	bar := ui.Box().Style(style.Grow(1), style.Height(18), style.Cursor(style.CursorPointer))

	width := bar.Bounds().W
	// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
	px, _, over := bar.PointerPosition()
	// TODO(mygo 1.0): PressedButton is gone: read Button of .OnPointer's ui.PointerEvent
	btn, down := bar.PressedButton()
	held := down && btn == 0
	dragging := cell.seekDrag
	active := over || dragging

	fracAt := func(x float32) float64 {
		inner := width - inset*2
		if inner <= 0 {
			return 0
		}
		f := float64((x - inset) / inner)
		if f < 0 {
			return 0
		}
		if f > 1 {
			return 1
		}
		return f
	}
	var probe time.Duration
	if active && width > inset*2 {
		probe = time.Duration(fracAt(px) * float64(total))
	}
	switch {
	case held && (over || dragging) && width > inset*2:
		// A press only previews; the file is reopened once it ends.
		cell.seekDrag = true
		cell.seekTo, cell.seekSet = probe, true
		dragging, active = true, true
	case dragging && width > inset*2:
		// The press ended, on the bar or past an end: move there now.
		cell.seekDrag = false
		cell.seekTo, cell.seekSet = probe, true
		a.seekLocalCell(i, probe)
		dragging, active = false, over
	}

	shown := pos
	if cell.seekSet {
		shown = cell.seekTo
	}
	frac := 0.0
	if total > 0 {
		frac = float64(shown) / float64(total)
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
	}
	// While the pointer is on the bar the tick sits under it, which is what the
	// operator aims with; the fill keeps showing the position that is playing.
	knobFrac := frac
	if active && total > 0 {
		knobFrac = float64(probe) / float64(total)
		if knobFrac < 0 {
			knobFrac = 0
		}
		if knobFrac > 1 {
			knobFrac = 1
		}
	}

	look := lookFor(a.effectiveMode())
	halo := style.RGBA(0, 0, 0, 0.5)
	if look.light {
		halo = style.RGBA(255, 255, 255, 0.55)
	}
	bar.Draw(func(pt *ui.Painter, r ui.Rect) {
		w := r.W - inset*2
		if w <= 0 {
			return
		}
		cy := r.Y + r.H/2
		pt.Fill(ui.Rect{X: r.X + inset, Y: cy - trackH/2, W: w, H: trackH}, p.track, trackH/2)
		filled := w * float32(frac)
		if filled > 0 {
			pt.Fill(ui.Rect{X: r.X + inset, Y: cy - trackH/2, W: filled, H: trackH}, p.ink.Alpha(0.9), trackH/2)
		}
		th := float32(12)
		if active {
			th = 14
		}
		kx := r.X + inset + w*float32(knobFrac)
		kr := ui.Rect{X: kx - 1.25, Y: cy - th/2, W: 2.5, H: th}
		pt.Shadow(kr, 1, 0, 0, 4, 0, halo)
		pt.Fill(kr, look.tick, 1)
	})

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if active && width > inset*2 {
		label := mediaClock(probe)
		// IINA paints the scrub position on a solid pill lifted off the picture:
		// near-white figures on a dark disc with a hairline and a soft shadow.
		// A black disc on a black frame used to swallow the label, so the pill
		// takes the lifted surface tone instead; the light look flips to a white
		// disc with dark figures.
		bg, ink, hair := style.Palette.Surface, p.stageInk, style.RGBA(255, 255, 255, 0.12)
		if !t.Dark {
			bg, ink, hair = style.Hex("#ffffff"), style.Hex("#1c1c1e"), style.RGBA(0, 0, 0, 0.14)
		}
		lw := float32(56)
		// Anchored to the bar and nudged to the knob, so it sits directly above
		// the knob instead of above the row's left edge, and it keeps the horizontal
		// clamp inside the bar.
		knobX := inset + (width-inset*2)*float32(knobFrac)
		lx := knobX - lw/2
		if lx < 0 {
			lx = 0
		}
		if lx > width-lw {
			lx = width - lw
		}
		// TODO(mygo 1.0): .Left(lx) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		ui.Box().Style(style.Width(lw), style.Height(20), style.Align(style.Center), style.Justify(style.Center), style.Radius(6), style.Background(bg), style.BorderWidth(1), style.BorderColor(hair), style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: style.RGBA(0, 0, 0, 0.45)}), style.Left(lx), style.Margin(0, 0, 6, 0)).AttachTo(bar, style.AnchorTopStart, style.AnchorBottomStart).
			Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(style.FontSize(11), style.TextColor(ink))
			})
	}
}

// mediaClock formats a position as mm:ss, or h:mm:ss for a long film.
func mediaClock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int64(d / time.Second)
	h, m, s := total/3600, total%3600/60, total%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// ---- audio scheduling ----

// selectPlayerCell moves the focus and the sound to the clicked cell, so the
// wall keeps exactly one sound outlet. Clicking a muted cell gives it sound.
func (a *App) selectPlayerCell(i int) {
	st := &a.playerPage
	if i < 0 || i >= st.split {
		return
	}
	if st.active == i && st.audioFocus == i {
		a.syncPlaylistSelection(i)
		a.invalidate()
		return
	}
	st.active = i
	st.audioFocus = i
	a.syncPlaylistSelection(i)
	a.playerFocusAudio()
	a.invalidate()
}

// syncPlaylistSelection mirrors the selected window onto the media panel, so
// clicking a picture highlights the row it came from without moving the list. A
// manual window has no row, so the list is cleared.
func (a *App) syncPlaylistSelection(i int) {
	if i < 0 || i >= a.playerPage.split {
		return
	}
	id := a.playerPage.cells[i].sourceID
	a.lib.selected = id
	if id == "" {
		return
	}
	a.markLibrarySource(id)
}

// playerFocusAudio gives the focus cell sound and takes it away from every other
// visible cell. It never rebuilds a video chain, only the audio one.
func (a *App) playerFocusAudio() {
	st := &a.playerPage
	for i := 0; i < st.split; i++ {
		cell := &st.cells[i]
		want := i == st.audioFocus
		if cell.audio == want {
			continue
		}
		cell.audio = want
		if cell.stream != nil {
			a.syncPlayerCellAudio(cell)
		}
	}
	for i := st.split; i < len(st.cells); i++ {
		cell := &st.cells[i]
		if cell.audio {
			cell.audio = false
			if cell.stream != nil {
				a.syncPlayerCellAudio(cell)
			}
		}
	}
}

// togglePlayerCellAudio solos a cell or mutes the wall. The wall never has two
// sound outlets, so unmuting one cell silences the other.
func (a *App) togglePlayerCellAudio(i int) {
	st := &a.playerPage
	if !st.audioOn {
		return
	}
	if st.audioFocus == i {
		st.audioFocus = -1
	} else {
		st.audioFocus = i
	}
	a.playerFocusAudio()
	a.invalidate()
	a.refreshMenu()
}

// applyPlayerAudio reacts to the global switch. Turning it off releases every
// audio decoder, resampler and waveOut handle; turning it on rebuilds the chain
// only for the focus cell.
func (a *App) applyPlayerAudio() {
	st := &a.playerPage
	for i := range st.cells {
		if st.cells[i].stream != nil {
			a.syncPlayerCellAudio(&st.cells[i])
		}
	}
	if st.audioOn {
		a.toast(T("msg.audioOutOn"))
	} else {
		a.toast(T("msg.audioOutOff"))
	}
	a.refreshMenu()
	a.invalidate()
}

// syncPlayerCellAudio brings one cell's audio chain in line with what it should
// be doing. With the global switch off there is no chain at all.
func (a *App) syncPlayerCellAudio(cell *playerCell) {
	st := &a.playerPage
	s := cell.stream
	if s == nil {
		return
	}
	want := st.audioOn && cell.audio
	if !want {
		if s.AudioEnabled() {
			s.DisableAudio()
		}
		if cell.sink != nil {
			_ = cell.sink.Close()
			cell.sink = nil
		}
		return
	}
	if s.AudioEnabled() {
		return
	}
	if cell.sink == nil {
		if cell.audioOpening {
			return
		}
		// Opening the waveOut device loads the driver inside waveOutOpen, and on
		// the first press of a speaker that is what made the picture wait — the
		// press looked stuck and only later presses felt normal. The open now runs
		// off the UI thread; the chain is still built here, on the main thread,
		// once the handle exists.
		cell.audioOpening = true
		latency := audioLatency(cell, a.lowLatency)
		drop := !cell.local && a.lowLatency
		vol := a.cellVolume(cell)
		seq := cell.seq
		go func() {
			defer crash.Recover("gui.openAudio")
			d, err := audio.OpenWithLatency(latency)
			a.post(func() {
				cell.audioOpening = false
				if cell.seq != seq {
					// The cell stopped or reopened while the device was opening.
					if d != nil {
						_ = d.Close()
					}
					return
				}
				if err != nil {
					cell.audio = false
					a.toast(T("err.audioDeviceOpen") + message(err))
					a.invalidate()
					a.refreshMenu()
					return
				}
				if !cell.audio || !a.playerPage.audioOn {
					// Muted again before the handle was ready.
					_ = d.Close()
					return
				}
				d.SetVolume(vol)
				d.SetDropWhenFull(drop)
				if a.minimizePaused {
					d.SetMuted(true)
				}
				cell.sink = d
				if err := s.EnableAudio(d); err != nil {
					_ = d.Close()
					cell.sink = nil
					cell.audio = false
					a.toast(T("msg.noAudioPictureOnly"))
				}
				a.invalidate()
				a.refreshMenu()
			})
		}()
		return
	}
	if err := s.EnableAudio(cell.sink); err != nil {
		if cell.sink != nil {
			_ = cell.sink.Close()
			cell.sink = nil
		}
		cell.audio = false
		a.toast(T("msg.noAudioPictureOnly"))
	}
}
