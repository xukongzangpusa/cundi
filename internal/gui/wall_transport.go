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

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/audio"
	"github.com/xukongzangpusa/cundi/internal/crash"
)

// dockShell is the capsule every kind of window floats: two quiet rows on the
// look's own glass, lifted off the picture by a hairline and a soft shadow.
// Row one carries the buttons, row two the clock and the track.
func (a *App) dockShell(c *ui.Context, rows func()) {
	ui.Column(c).FillWidth().Gap(6).Padding(8, 12).Radius(12).
		Background(colors(c).glass).Border(1, c.Theme().Border).
		Shadow(0, 10, 30, 0, ui.RGBA(0, 0, 0, 0.4)).Children(rows)
}

// dockButton is one control on the capsule: a square well that only shows its
// wash under the pointer. size 0 is a tiny corner switch, 1 a step button,
// 2 the play key.
func (a *App) dockButton(c *ui.Context, name, tip string, size int, ink ui.Color, disabled bool, fn func()) ui.Element {
	side, iconSize := float32(22), float32(12)
	switch size {
	case 1:
		side, iconSize = 26, 14
	case 2:
		side, iconSize = 30, 17
	}
	btn := ui.ButtonBase(c).Size(side, side).Center().Radius(6).
		Cursor(ui.CursorPointer).Tooltip(tip)
	if disabled {
		btn = btn.Disabled(true).Opacity(0.35)
	} else {
		if btn.Hovered() {
			btn = btn.Background(colors(c).wash)
		}
		if fn != nil {
			btn = btn.OnClick(fn)
		}
	}
	btn.Children(func() { icon(c, name, iconSize, ink) })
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
func (a *App) dockVolume(c *ui.Context, i int, cell *playerCell, compact bool) {
	p := colors(c)
	name, tip := "volume", T("wall.muteThis")
	ink := p.stageInk
	if !cell.audio {
		name, tip, ink = "mute", T("wall.unmuteThis"), p.stageMuted
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		mb := a.dockButton(c, name, tip, 0, ink, !a.playerPage.audioOn, func() { a.togglePlayerCellAudio(i) })
		mb.Label(fmt.Sprintf(T("player.windowAudio"), i+1))
		if !compact {
			a.volumeSlider(c, i, cell)
		}
	})
}

// dockStop is the capsule's right-hand stop: live while a stream pulls or a
// file holds a picture, inert on an empty slot.
func (a *App) dockStop(c *ui.Context, i int, cell *playerCell) {
	on := cell.state == cellPlaying || cell.state == cellLoading ||
		cell.state == cellReconnecting || (cell.local && cell.video != nil)
	a.dockButton(c, "stop", T("wall.stopThisCell"), 0, colors(c).stageMuted, !on, func() {
		a.stopPlayerCell(i)
		a.invalidate()
	})
}

// toolbarTransport docks the picked window's controls above the strip on a
// dense wall instead of floating them over the pictures. The timeline sits on
// the left and the sound cluster on the right, so the two never trade places
// and the bar covers no window.
func (a *App) toolbarTransport(c *ui.Context) {
	i := a.transportTarget()
	if i < 0 {
		return
	}
	cell := &a.playerPage.cells[i]
	p := colors(c)
	w, _ := c.Size()
	a.transportWidth = w
	compact := w < 820
	ui.Row(c).Height(34).FillWidth().Padding(0, 10).Gap(6).
		AlignItems(ui.Center).Children(func() {
		switch {
		case cell.local && cell.video != nil && cell.stream != nil:
			vp := cell.video
			pos, total := a.localPosition(cell), vp.Duration()
			step, stepSec := a.seekStep(), a.seekStepSeconds()
			if !compact {
				a.dockButton(c, "skipback", fmt.Sprintf(T("player.rewindSecs"), stepSec), 1,
					p.stageInk, false, func() { a.seekLocalCell(i, a.localSeekBase(cell)-step) })
			}
			name, tip := "play", T("common.play")
			if vp.Playing() {
				name, tip = "pause", T("player.pause")
			}
			a.dockButton(c, name, tip, 2, p.stageInk, false, func() { a.toggleLocalPause(cell) })
			if !compact {
				a.dockButton(c, "skipfwd", fmt.Sprintf(T("player.forwardSecs"), stepSec), 1,
					p.stageInk, false, func() { a.seekLocalCell(i, a.localSeekBase(cell)+step) })
			}
			ui.Text(c, mediaClock(pos)).FontSize(11).FontWeight(600).
				TextColor(p.stageInk).SingleLine()
			if total.Seconds() > 1 {
				a.localSeekBar(c, i, cell, total, pos)
			} else {
				ui.Box(c).Grow(1).Height(3).Radius(2).Background(p.track)
			}
			ui.Text(c, mediaClock(total)).FontSize(11).TextColor(p.stageMuted).SingleLine()
			loopInk := p.stageMuted
			if cell.loop {
				loopInk = c.Theme().Accent
			}
			a.dockButton(c, "refresh", T("player.loop"), 0, loopInk, false, func() {
				cell.loop = !cell.loop
				a.invalidate()
			})
			a.dockStop(c, i, cell)
		case !cell.local && cell.video != nil && cell.state == cellPlaying:
			vp := cell.video
			ui.Text(c, mediaClock(vp.Position())).FontSize(11).FontWeight(600).
				TextColor(p.stageInk).SingleLine()
			ui.Box(c).Grow(1).Height(3).Radius(2).Background(p.track).Children(func() {
				ui.Box(c).FillWidth().Height(3).Radius(2).Background(p.success)
			})
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				dot(c, p.success, 5)
				if !compact {
					ui.Text(c, T("wall.live")).FontSize(11).TextColor(p.stageMuted).SingleLine()
				}
			})
			a.dockButton(c, "camera", T("wall.snapshotHint"), 0, p.stageMuted, cell.stream == nil,
				func() { a.captureCell(i) })
			a.dockStop(c, i, cell)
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
			a.dockButton(c, "play", T("wall.start"), 2, p.stageInk,
				strings.TrimSpace(cell.addr) == "", func() { a.playPlayerCell(i) })
			if !compact {
				ui.Text(c, status).FontSize(11).TextColor(p.stageMuted).SingleLine()
			}
			ui.Box(c).Grow(1).Height(3).Radius(2).Background(p.track)
			a.dockStop(c, i, cell)
		}
		// The sound always closes the row: the timeline owns the left.
		a.dockVolume(c, i, cell, compact)
	})
}

// liveTransport is the live window's dock: a live stream has no end to reach,
// so its track stays full and the clock counts how long it has played.
func (a *App) liveTransport(c *ui.Context, i int) {
	cell := &a.playerPage.cells[i]
	vp := cell.video
	if vp == nil {
		return
	}
	p := colors(c)
	compact := a.dockCompact()
	a.dockShell(c, func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			a.dockVolume(c, i, cell, compact)
			ui.Spacer(c)
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				a.dockButton(c, "camera", T("wall.snapshotHint"), 0, p.stageMuted, cell.stream == nil,
					func() { a.captureCell(i) })
				a.dockStop(c, i, cell)
			})
		})
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, mediaClock(vp.Position())).FontSize(11).FontWeight(600).
				TextColor(p.stageInk).SingleLine()
			ui.Box(c).Grow(1).Height(3).Radius(2).Background(p.track).Children(func() {
				ui.Box(c).FillWidth().Height(3).Radius(2).Background(p.success)
			})
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				dot(c, p.success, 5)
				ui.Text(c, T("wall.live")).FontSize(11).TextColor(p.stageMuted).SingleLine()
			})
		})
	})
}

// idleTransport is the dock for a window that is stopped, empty, pulling or
// failed. It has no timeline to scrub, but it still carries the window's sound
// switch and the key that starts it, so the selected window can be prepared
// before it plays.
func (a *App) idleTransport(c *ui.Context, i int) {
	cell := &a.playerPage.cells[i]
	p := colors(c)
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
	a.dockShell(c, func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			a.dockVolume(c, i, cell, compact)
			ui.Spacer(c)
			a.dockButton(c, "play", tip, 2, p.stageInk, strings.TrimSpace(cell.addr) == "",
				func() { a.playPlayerCell(i) })
			ui.Spacer(c)
			a.dockStop(c, i, cell)
		})
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				dot(c, ink, 6)
				ui.Text(c, status).FontSize(11).TextColor(p.stageMuted).SingleLine()
			})
			ui.Box(c).Grow(1).Height(3).Radius(2).Background(p.track)
			ui.Text(c, mediaClock(0)).FontSize(11).TextColor(p.stageMuted).SingleLine()
		})
	})
}

// localTransport is the local file's dock: the sound and level on the left,
// ±N s around the play key in the middle, loop and stop on the right; the
// second row carries the clock, the seek line and the film's length.
func (a *App) localTransport(c *ui.Context, i int) {
	cell := &a.playerPage.cells[i]
	vp := cell.video
	if vp == nil {
		return
	}
	p := colors(c)
	pos := a.localPosition(cell)
	total := vp.Duration()
	playing := vp.Playing()
	step := a.seekStep()
	stepSec := a.seekStepSeconds()
	compact := a.dockCompact()
	a.dockShell(c, func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			a.dockVolume(c, i, cell, compact)
			ui.Spacer(c)
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				if !compact {
					a.dockButton(c, "skipback", fmt.Sprintf(T("player.rewindSecs"), stepSec), 1, p.stageInk, false,
						func() { a.seekLocalCell(i, a.localSeekBase(cell)-step) })
				}
				name, tip := "play", T("common.play")
				if playing {
					name, tip = "pause", T("player.pause")
				}
				a.dockButton(c, name, tip, 2, p.stageInk, false, func() { a.toggleLocalPause(cell) })
				if !compact {
					a.dockButton(c, "skipfwd", fmt.Sprintf(T("player.forwardSecs"), stepSec), 1, p.stageInk, false,
						func() { a.seekLocalCell(i, a.localSeekBase(cell)+step) })
				}
			})
			ui.Spacer(c)
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				loopInk := p.stageMuted
				if cell.loop {
					loopInk = c.Theme().Accent
				}
				a.dockButton(c, "refresh", T("player.loop"), 0, loopInk, false, func() {
					cell.loop = !cell.loop
					a.invalidate()
				})
				a.dockStop(c, i, cell)
			})
		})
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, mediaClock(pos)).FontSize(11).FontWeight(600).TextColor(p.stageInk).
				SingleLine().Tooltip(T("player.timeHint"))
			if total.Seconds() > 1 {
				a.localSeekBar(c, i, cell, total, pos)
			} else {
				// A container without a length has no bar to drag: show the track.
				ui.Box(c).Grow(1).Height(3).Radius(2).Background(p.track)
			}
			ui.Text(c, mediaClock(total)).FontSize(11).TextColor(p.stageMuted).SingleLine()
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
func (a *App) volumePill(c *ui.Context, i int) bool {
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
		c.After(16 * time.Millisecond)
	default:
		// The fade must start on time even if the picture stops repainting.
		c.After(volHUDFor - elapsed)
	}
	p := colors(c)
	ui.Box(c).Absolute().Left(8).Top(8).Height(22).Padding(0, 9).Center().Radius(11).
		Background(p.glass).IgnoreInput(true).Opacity(alpha).Children(func() {
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			icon(c, "volume", 12, p.stageSuccess)
			ui.Textf(c, "%d%%", a.volHUDLevel).FontSize(11).
				TextColor(p.stageInk).SingleLine()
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
func (a *App) volumeSlider(c *ui.Context, i int, cell *playerCell) {
	const (
		width    = float32(90)
		height   = float32(14)
		trackH   = float32(3)
		knobSize = float32(7)
	)
	p := colors(c)
	bar := ui.Box(c).Width(width).Height(height).Cursor(ui.CursorPointer).
		Tooltip(fmt.Sprintf(T("player.windowVolume"), i+1))
	btn, down := bar.PressedButton()
	if down && btn == 0 {
		if w := bar.Bounds().W; w > 0 {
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
func (a *App) localSeekBar(c *ui.Context, i int, cell *playerCell, total, pos time.Duration) {
	const (
		inset  = float32(5)
		trackH = float32(3)
	)
	p := colors(c)
	t := c.Theme()
	bar := ui.Box(c).Grow(1).Height(18).Cursor(ui.CursorPointer)

	width := bar.Bounds().W
	px, _, over := bar.PointerPosition()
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
	halo := ui.RGBA(0, 0, 0, 0.5)
	if look.light {
		halo = ui.RGBA(255, 255, 255, 0.55)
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

	if active && width > inset*2 {
		label := mediaClock(probe)
		// IINA paints the scrub position on a solid pill lifted off the picture:
		// near-white figures on a dark disc with a hairline and a soft shadow.
		// A black disc on a black frame used to swallow the label, so the pill
		// takes the lifted surface tone instead; the light look flips to a white
		// disc with dark figures.
		bg, ink, hair := c.Theme().Surface, p.stageInk, ui.RGBA(255, 255, 255, 0.12)
		if !t.Dark {
			bg, ink, hair = ui.Hex("#ffffff"), ui.Hex("#1c1c1e"), ui.RGBA(0, 0, 0, 0.14)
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
		ui.Box(c).Width(lw).Height(20).Center().Radius(6).Background(bg).
			Border(1, hair).Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.45)).
			AttachTo(bar, ui.AnchorTopStart, ui.AnchorBottomStart).Left(lx).Margin(0, 0, 6, 0).
			Children(func() {
				ui.Text(c, label).FontSize(11).TextColor(ink)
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
