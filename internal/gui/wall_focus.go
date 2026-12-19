// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---- full screen and focus ----

// gridFullScreenView is the wall alone: no address bar, no toolbar, no panel.
// One small disc at the bottom right keeps the escape hatch visible for a
// mouse-only operator without covering the picture or sitting under the
// window's own close button.
func (a *App) gridFullScreenView() {
	// TODO(mygo 1.0): .Background(a.stageFill()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(a.stageFill())).Children(func() {
		// Full screen carries no transport, so the outline has nothing to ride
		// and stays clear instead of freezing at the wall's last opacity.
		a.chromeAlpha = 0
		a.playerGrid()
		ui.Box().Style(s.Position(s.Absolute), s.Right(12), s.Bottom(10)).Children(func() {
			a.overlayButton("shrink", T("win.exitFullScreenKey"), a.toggleGridFullScreen)
		})
	})
}

// bareView is 播放模式: the picture edge to edge with one row over its top — the
// product's mark and the window's own buttons, the row a player window has, which
// also drags the window — and the transport over its foot. The menu, the toolbar
// and the panels are gone; the row and the bar ride in on entering the mode or on
// a pointer move, and fade together when the pointer rests or leaves.
func (a *App) bareView() {
	c := ui.Current()
	// TODO(mygo 1.0): .Background(a.stageFill()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(a.stageFill()))
	root.Children(func() {
		rb := root.Bounds()
		// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
		x, y, over := root.PointerPosition()
		now := c.Now()
		if over {
			if !a.wallPointerOn || x != a.wallPointerX || y != a.wallPointerY {
				a.wallPointerAt = now
			}
			a.wallPointerOn = true
			a.wallPointerX, a.wallPointerY = x, y
		} else {
			a.wallPointerOn = false
		}
		moved := over && now.Sub(a.wallPointerAt) < wallIdle
		if moved {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(wallIdle - now.Sub(a.wallPointerAt))
		}
		entry := !a.bareChromeAt.IsZero() && now.Sub(a.bareChromeAt) < wallIdle
		if entry {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(wallIdle - now.Sub(a.bareChromeAt))
		}
		// The bands only wake the layers; they pass the pointer through so a
		// dense wall keeps its cells clickable under them.
		top := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Height(26)).PassThrough(true)
		bottom := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(80)).PassThrough(true)
		target := a.transportTarget()
		paused := false
		if target >= 0 {
			if v := a.playerPage.cells[target].video; v != nil && !v.Playing() {
				paused = true
			}
		}
		near := entry || moved || (over && (y < 26 || y > rb.H-80)) ||
			a.transportKeyHold()
		alpha := a.chromeOpacity(near, paused)
		// The picked window's outline rides this same opacity, so entering
		// 播放模式 names the selected picture along with the row and the bar.
		a.chromeAlpha = alpha
		a.playerGrid()
		top.Children(func() {
			if alpha <= 0.01 {
				return
			}

			// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
			bar := c.TitleBar()
			// TODO(mygo 1.0): .Padding(bar.Right + 8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Opacity(alpha) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(a.titleFill()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Height(26), s.Width(s.Fill), s.Align(s.Center), s.Padding(0, bar.Right+8, 0, bar.Left+10), s.Opacity(alpha), s.Background(a.titleFill())).DragWindow().Children(func() {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					ui.Icon(mark).Style(s.Width(10.5), s.Height(15.5), s.TextColor(s.Palette.Text), s.Opacity(0.9))
					ui.Text("CundiPlayer").Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(s.Palette.Text))
					// The way back to the wall rides right beside the name, where
					// a player puts it.
					back := ui.ButtonBase().Style(s.Width(20), s.Height(18), s.Align(s.Center), s.Justify(s.Center), s.Radius(4), s.Cursor(s.CursorPointer)).Label(T("common.back"))
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if back.Hovered() {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						back = back.Background(s.Palette.SurfaceHover)
					}
					back = back.OnClick(a.toggleBareMode).Children(func() {
						icon("return", 14, s.Palette.TextMuted)
					})
					tipChip(back, T("common.backEsc"))
				})
				// The row states the picture the way the focus layer does: one dot
				// of the state's own ink, the plain state word and the source name,
				// so 播放模式 names what it plays instead of only the product.
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if target >= 0 {
					cell := &a.playerPage.cells[target]
					p := colors()
					status, ink := T("state.notPlaying"), p.stageMuted
					switch cell.state {
					case cellPlaying:
						status, ink = T("state.playing"), p.stageSuccess
						if cell.paused {
							ink = p.stageMuted
						}
					case cellLoading:
						status, ink = T("state.pulling"), p.stageWarning
					case cellReconnecting:
						status, ink = T("state.reconnecting"), p.stageWarning
					case cellError:
						status, ink = T("state.playFailed"), p.stageDanger
					}
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).IgnoreInput(true).Children(func() {
						dot(ink, 6)
						// TODO(mygo 1.0): .TextColor(p.stageInk) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(status).Style(s.FontSize(11), s.TextColor(p.stageInk), s.SingleLine(true))
					})
					if cell.sourceName != "" {
						ui.Row().Style(s.Padding(0, 0, 0, 6)).Children(func() {
							// TODO(mygo 1.0): .TextColor(p.stageMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(cell.sourceName).Style(s.FontSize(11), s.TextColor(p.stageMuted), s.MaxWidth(240), s.SingleLine(true), s.Ellipsis("…"))
						})
					}
				}
				ui.Spacer().DragWindow()
			})
			// The row carries the window's own buttons, as the frame does, and
			// its empty space starts a window move.
			a.windowButtons()
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if target >= 0 {
			bottom.Children(func() {
				if alpha <= 0.01 {
					return
				}
				// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
				w, _ := c.Size()
				// A dense wall docks the transport along the foot instead of
				// floating it over the pictures. It keeps the same wink: the
				// bar rides in with the title row and fades on the same timer.
				if a.transportInToolbar() {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End)).Children(func() {
						// TODO(mygo 1.0): .Background(a.titleFill()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Opacity(alpha) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(s.Fill), s.Height(34), s.Background(a.titleFill()), s.Opacity(alpha)).Children(func() { a.toolbarTransport() })
					})
					return
				}
				a.floatingTransport(target, alpha, w)
			})
		}
	})
}

// chromeOpacity eases an overlay layer in at once and out after a short pause,
// so it leaves slowly enough to aim at while the pointer heads elsewhere. The
// focus layer's title band and OSC and 播放模式's transport all share it: only
// one of those layers exists at a time, so one pair of timers is enough. hold
// keeps the layer up while a picture is stopped or held on a frame, where the
// controls are the only thing to act on. It reads the context's clock, the same
// one that schedules the frames it asks for.
func (a *App) chromeOpacity(near, hold bool) float32 {
	return a.chromeOpacityAfter(near, hold, 1500*time.Millisecond)
}

// chromeOpacityAfter is chromeOpacity with the post-pointer grace period named:
// the wall uses zero so the transport starts fading as soon as the pointer
// leaves the file window, while the focus and 播放模式 layers keep the pause.
func (a *App) chromeOpacityAfter(near, hold bool, linger time.Duration) float32 {
	c := ui.Current()
	now := c.Now()
	if near {
		a.transportShown = true
		a.transportHideAt = now.Add(linger)
	}
	target := float32(0)
	if near || hold || (a.transportShown && now.Before(a.transportHideAt)) {
		target = 1
	}
	if a.transportShown && now.Before(a.transportHideAt) {
		// The fade must start on time even when nothing else is drawing — a
		// still picture would otherwise leave the layer up forever.
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(a.transportHideAt.Sub(now))
	}
	if a.transportFade.step(now, target) {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(16 * time.Millisecond)
	}
	return a.transportFade.alpha
}

// revealChrome shows the overlay layer now and keeps it up for d, which is how
// a layer that opens on a playing picture still introduces its controls. The
// reveal is instant on purpose — it is feedback for the action that opened the
// layer — while later pointer moves fade in and out at the bar's pace.
func (a *App) revealChrome(d time.Duration) {
	a.transportShown = true
	a.transportHideAt = time.Now().Add(d)
	a.transportFade.stop(1)
	a.invalidate()
}

// transportKeyHold reports whether a key seek's wake-up is still fresh: the
// arrows bring the transport up, then it fades just as it does after the pointer
// leaves. Every chrome layer shares the timestamp, so the wall, the focus layer
// and 播放模式 all answer the same keys the same way.
func (a *App) transportKeyHold() bool {
	c := ui.Current()
	if a.chromeShownAt.IsZero() {
		return false
	}
	left := wallIdle - c.Now().Sub(a.chromeShownAt)
	if left <= 0 {
		return false
	}
	// Wake once more when the period is up, so the bar fades with no other frame.
	// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
	c.After(left)
	return true
}

// revealTransport brings the bar up for the arrow keys and holds it for the same
// moment the pointer gets before the fade begins.
func (a *App) revealTransport() {
	a.revealChrome(1500 * time.Millisecond)
}

// floatingTransport centres the selected window's transport as the glass
// capsule IINA floats over the picture, inset from the window edges instead of
// spanning the whole width as the docked bar on the wall does. It speaks for a
// file, a live stream or an idle window, as the wall's bar does. avail is the
// width of the layer it floats in, taken once by the caller: measuring again
// inside the capsule's own box would shrink it a second time and strip the
// level and the step keys off the dock.
func (a *App) floatingTransport(i int, alpha float32, avail float32) {
	width := float32(660)
	if avail > 0 {
		width = avail * 0.60
		if width > 660 {
			width = 660
		}
		if width < 300 {
			width = 300
		}
		if avail-56 < width {
			width = avail - 56
		}
	}
	a.transportWidth = width
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Padding(0, 28, 18, 28)).Children(func() {
		ui.Box().Style(s.Width(width), s.Opacity(alpha)).Children(func() {
			cell := &a.playerPage.cells[i]
			switch {
			case cell.local && cell.video != nil && cell.stream != nil:
				a.localTransport(i)
			case !cell.local && cell.video != nil && cell.state == cellPlaying:
				a.liveTransport(i)
			default:
				a.idleTransport(i)
			}
		})
	})
}

// overlayButton is the quiet control the full-screen layers float over the
// picture: a dark translucent disc with an icon, not a labelled pill, so the
// picture stays the subject of the window. The hairline keeps the disc readable
// where the film behind it is already black.
func (a *App) overlayButton(name, tip string, fn func()) {
	bg := s.Palette.Background
	// TODO(mygo 1.0): .Border(s.Palette.Text.Alpha(0.18)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(bg.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	btn := ui.ButtonBase().Style(s.Width(28), s.Height(28), s.Align(s.Center), s.Justify(s.Center), s.Radius(999), s.Cursor(s.CursorPointer), s.BorderWidth(1), s.BorderColor(s.Palette.
		Text.Alpha(0.18)), s.Background(bg.Alpha(0.55))).Tooltip(tip)

	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if btn.Hovered() {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn = btn.Background(bg.Alpha(0.82)).Border(1, s.Palette.Text.Alpha(0.32))
	}
	btn.OnClick(fn).Children(func() { icon(name, 15, colors().stageInk) })
}

// toggleBareMode switches 播放模式 on and off; Esc is the other way out.
// The mode is written to the preferences, so the player reopens the way it was
// watched, and leaving it also gives the screen back.
func (a *App) toggleBareMode() {
	a.bareMode = !a.bareMode
	// Entering 播放模式 brings the brand row in for a moment, the way the
	// transport introduces itself; the wall then lets it fade. It shows whole on
	// the entry frame, since it is feedback for the switch, and the fade handles
	// its going.
	if a.bareMode {
		a.bareChromeAt = time.Now()
		a.transportFade.stop(1)
	}
	if !a.bareMode && a.bareFull {
		a.bareFull = false
		if a.win != nil {
			a.win.SetFullScreen(false)
		}
	}
	a.menuOpen = -1
	a.splitOpen = false
	a.refreshMenu()
	a.syncVideoHeight()
	a.savePrefs()
	a.invalidate()
}

// toggleBareFullScreen fills the screen with the player window, or gives the
// screen back; F and the bottom-right control both call it.
func (a *App) toggleBareFullScreen() {
	a.bareFull = !a.bareFull
	if a.win != nil {
		a.win.SetFullScreen(a.bareFull)
	}
	a.invalidate()
}

// focusPlayerView shows one window over the whole content area. The grid keeps
// decoding behind it, so leaving focus never reopens a stream.
func (a *App) focusPlayerView() {
	c := ui.Current()
	st := &a.playerPage
	i := a.focusCell
	if i < 0 || i >= st.split {
		a.focusCell = -1
		// The focused cell may have been stopped or fallen outside the split;
		// the rest of the wall goes back to the grid's cap.
		a.syncVideoHeight()
		return
	}
	cell := &st.cells[i]
	if cell.state == cellPlaying && cell.video != nil {
		if err := cell.video.Err(); err != nil {
			a.playerCellFailed(i, err)
		} else if cell.video.Ended() {
			// Only a finished play ends the cell; a paused one keeps its picture,
			// its transport and its place.
			a.playerCellFailed(i, errStreamEnded)
		}
	}
	// TODO(mygo 1.0): .Background(a.stageFill()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(a.stageFill())).Children(func() {
		stage := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
		// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
		if stage.DoubleClicked() && (cell.state == cellEmpty || cell.state == cellError) &&
			strings.TrimSpace(cell.addr) != "" {
			a.playPlayerCell(i)
			a.invalidate()
		}
		sk := a.inkSet(cell)
		stage.Children(func() {
			a.playerCellStage(i)
			a.cellBrackets(i, 0)
			// A recording is announced in the picture's top-right corner, always
			// on, exactly as the wall's own cells announce it.
			// 录像在画面右上角常显，与墙上的格宣布方式一致。
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if cell.recording {
				ui.Row().Style(s.Position(s.Absolute), s.Right(6), s.Top(6), s.Gap(5), s.Align(s.Center)).IgnoreInput(true).Children(func() {
					dot(s.Hex("#ff453a"), 7)
					ui.Text(T("wall.recording")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.RGBA(255, 255, 255, 0.95)), ui.TextShadow(0, 1, 3, s.RGBA(0, 0, 0, 0.7)), s.SingleLine(true))
				})
			}
			// The picture keeps the wall's own quiet labels: the playing dot, the
			// sound glyph and the plain name with one soft shadow behind it.
			playing := cell.state == cellPlaying && !cell.paused
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if playing {
				ui.Box().Style(s.Position(s.Absolute), s.Left(8), s.Top(8), s.Width(6), s.Height(6), s.Radius(999), s.Background(s.Palette.
					Accent)).IgnoreInput(true)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.audioOn && i == st.audioFocus && cell.audio && playing {
				ui.Row().Style(s.Position(s.Absolute), s.Right(8), s.Top(7), s.Gap(4), s.Align(s.Center)).
					IgnoreInput(true).Children(func() {
					icon("volume", 13, s.RGBA(255, 255, 255, 0.8))
					dot(s.Hex("#30d158"), 4)
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if cell.sourceName != "" {
				ink, shade := s.RGBA(255, 255, 255, 0.78), s.RGBA(0, 0, 0, 0.7)
				if !a.cellShowsPicture(cell) {
					ink, shade = sk.muted, s.Transparent
				}
				ui.Row().Style(s.Position(s.Absolute), s.Left(9), s.Bottom(7), s.MaxWidth(s.Percent(82)), s.Gap(6), s.Align(s.Center)).IgnoreInput(true).Children(func() {
					ui.Text(cell.sourceName).Style(s.FontSize(11), s.TextColor(ink), ui.TextShadow(0, 1, 3, shade), s.SingleLine(true), s.Ellipsis("…"))
				})
			}
		})
		// IINA's one-picture layout: the picture is the window, and the corner
		// switches and the dock come up only while the pointer is near an edge.
		// They fade together, and the only state that holds them up is a paused
		// file, whose controls are the only way to press play again — a live
		// picture, an idle slot or an error lets the chrome go like a player's.
		top := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Height(48))
		bottom := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(120))
		hold := cell.local && cell.paused
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		alpha := a.chromeOpacity(top.Hovered() || bottom.Hovered(), hold || a.transportKeyHold())
		a.chromeAlpha = alpha
		top.Children(func() {
			if alpha <= 0.01 {
				return
			}
			// TODO(mygo 1.0): .Opacity(alpha) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(6), s.Align(s.Center), s.Opacity(alpha)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if cell.state != cellPlaying {
					status, ink := T("state.notPlaying"), sk.muted
					switch cell.state {
					case cellLoading:
						status, ink = T("state.pulling"), sk.warning
					case cellReconnecting:
						status, ink = T("state.reconnecting"), sk.warning
					case cellError:
						status, ink = T("state.playFailed"), sk.danger
					}
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).IgnoreInput(true).Children(func() {
						dot(ink, 6)
						// TODO(mygo 1.0): .TextColor(sk.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(status).Style(s.FontSize(11), s.TextColor(sk.ink), ui.TextShadow(0, 1, 3, s.RGBA(0, 0, 0, 0.7)), s.SingleLine(true))
					})
				}
				ui.Spacer()
				name, tip := "volume", T("wall.muteThis")
				if !cell.audio {
					name, tip = "mute", T("wall.unmuteThis")
				}
				a.playerCellButton(name, fmt.Sprintf(T("player.windowAudio"), i+1), tip,
					false, !st.audioOn, func() { a.togglePlayerCellAudio(i) })
				a.playerCellButton("shrink", T("win.backToGrid"), T("win.backToGrid"),
					false, false, a.exitFocus)
			})
		})
		bottom.Children(func() {
			if alpha <= 0.01 {
				return
			}
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			w, _ := c.Size()
			a.floatingTransport(i, alpha, w)
		})
	})
}

// toggleFocusCell opens the focus layer on a cell, or closes it when one is
// already open.
func (a *App) toggleFocusCell(i int) {
	if a.focusCell >= 0 {
		a.exitFocus()
		return
	}
	if i < 0 || i >= a.playerPage.split {
		return
	}
	a.focusCell = i
	a.selectPlayerCell(i)
	// 全屏 is the whole screen: the OS window goes with the picture, the way
	// 多画面全屏 fills the screen with the wall. When 多画面全屏 already owns
	// the screen there is nothing to switch, and leaving focus lands back on
	// its full-screen grid instead of a windowed one.
	a.focusFull = !a.gridFullScreen
	if a.focusFull && a.win != nil && !a.win.IsFullScreen() {
		a.win.SetFullScreen(true)
	}
	// The control layer introduces itself on the way in, as IINA's does, then
	// fades while the picture plays.
	a.revealChrome(2600 * time.Millisecond)
	a.syncVideoHeight()
	a.refreshMenu()
	a.invalidate()
}

func (a *App) exitFocus() {
	a.focusCell = -1
	// The screen goes back to whoever owned it before the focus layer: 多画面
	// 全屏 keeps it, a plain window hands it over.
	if a.focusFull {
		a.focusFull = false
		if a.win != nil && !a.gridFullScreen {
			a.win.SetFullScreen(false)
		}
	}
	// Leaving the layer drops its chrome too, so the wall below is not painted
	// with a reveal that belonged to the single picture.
	a.transportShown = false
	a.transportFade.stop(0)
	a.syncVideoHeight()
	a.refreshMenu()
	a.invalidate()
}

// toggleGridFullScreen fills the OS window with the wall. The menu, toolbar and
// play list disappear while it is on.
func (a *App) toggleGridFullScreen() {
	a.focusCell = -1
	a.focusFull = false
	a.gridFullScreen = !a.gridFullScreen
	if a.win != nil {
		a.win.SetFullScreen(a.gridFullScreen)
	}
	a.syncVideoHeight()
	a.refreshMenu()
	a.invalidate()
}

// ---- keyboard ----

// playerShortcuts binds the prototype's bare keys. A field that takes text keeps
// them to itself, except Esc, which always reaches the dialogs.
func (a *App) playerShortcuts() {
	// Ctrl+I opens the import dialog, Ctrl+L the stream information for the
	// selected window and F1 the help; all are chords, so they stay available
	// while a field has the text focus.
	c := ui.Current()
	// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
	c.OnShortcut(ui.Ctrl, ui.KeyI, func() { a.openImport(-1) })
	c.OnShortcut(ui.Ctrl, ui.KeyO, a.openLocalFiles)
	c.OnShortcut(ui.Ctrl, ui.KeyL, func() { a.openStreamInfo(-1) })
	// Ctrl+Shift+P is the player's own mode switch: the wall edge to edge.
	c.OnShortcut(ui.Ctrl|ui.Shift, ui.KeyP, a.toggleBareMode)
	c.OnShortcut(0, ui.KeyF1, func() { a.helpOpen = true; a.invalidate() })
	if c.FocusTakesText() {
		c.OnShortcut(0, ui.KeyEscape, a.escapeAction)
		return
	}
	if a.focusCell >= 0 {
		i := a.focusCell
		// The arrow keys scrub the file that fills the focus layer, as they do
		// on the wall; there is no selection to move here.
		c.OnShortcut(0, ui.KeyLeft, func() {
			a.revealTransport()
			a.seekLocalBy(i, -a.seekStep())
		})
		c.OnShortcut(0, ui.KeyRight, func() {
			a.revealTransport()
			a.seekLocalBy(i, a.seekStep())
		})
		// Up and Down are the level keys here: the focus layer always has one
		// picture and no selection to move.
		c.OnShortcut(0, ui.KeyUp, func() { a.stepVolume(volumeKeyStep) })
		c.OnShortcut(0, ui.KeyDown, func() { a.stepVolume(-volumeKeyStep) })
		c.OnShortcut(0, ui.KeyEscape, a.exitFocus)
		c.OnShortcut(0, ui.KeyEnter, a.exitFocus)
		return
	}
	digits := []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8}
	for idx, key := range digits {
		split := playerSplits[idx]
		c.OnShortcut(0, key, func() { a.setPlayerSplit(split) })
	}
	c.OnShortcut(0, ui.KeyEnter, func() { a.toggleFocusCell(a.playerPage.active) })
	c.OnShortcut(0, ui.KeyF, func() {
		// In 播放模式 F is the player window's own full screen; on the wall it
		// still fills the screen with all the splits.
		if a.bareMode {
			a.toggleBareFullScreen()
			return
		}
		a.toggleGridFullScreen()
	})
	c.OnShortcut(0, ui.KeyEscape, a.escapeAction)
	c.OnShortcut(0, ui.KeyM, a.muteCurrentCell)
	c.OnShortcut(0, ui.KeyS, func() {
		a.stopPlayerCell(a.playerPage.active)
		a.refreshMenu()
		a.invalidate()
	})
	c.OnShortcut(0, ui.KeyA, a.togglePlayerAudio)
	c.OnShortcut(0, ui.KeyLeft, func() {
		// The arrows are also a way to ask for the controls: the transport comes
		// up for a moment, then fades like it does after the pointer leaves.
		a.revealTransport()
		// While a local file plays, the arrows scrub it; otherwise they move the
		// selection, as before.
		if !a.seekLocalBy(a.localTransportCell(), -a.seekStep()) {
			a.movePlayerSelection(-1, 0)
		}
	})
	c.OnShortcut(0, ui.KeyRight, func() {
		a.revealTransport()
		if !a.seekLocalBy(a.localTransportCell(), a.seekStep()) {
			a.movePlayerSelection(1, 0)
		}
	})
	c.OnShortcut(0, ui.KeyUp, func() {
		// While the wall is sounding, Up and Down move its level, as a player's
		// volume keys do; a silent wall keeps them for the grid selection. The
		// level chip is the feedback while they do, so the transport stays down:
		// the bar and the chip are never two lines at once.
		if a.volumeKeysActive() {
			a.stepVolume(volumeKeyStep)
			return
		}
		a.revealTransport()
		a.movePlayerSelection(0, -1)
	})
	c.OnShortcut(0, ui.KeyDown, func() {
		if a.volumeKeysActive() {
			a.stepVolume(-volumeKeyStep)
			return
		}
		a.revealTransport()
		a.movePlayerSelection(0, 1)
	})
}

// escapeAction closes the topmost thing Esc can close: a dialog, then the focus
// layer, then full screen.
func (a *App) escapeAction() {
	st := &a.lib
	switch {
	// A layer the manager owns closes in the manager's own Esc handling, not
	// here: this path belongs to the main window.
	case st.confirmOpen && !st.confirmOnPeer:
		a.closeConfirm()
	case st.editorOpen && !st.editorOnPeer:
		a.closeSourceEditor()
	case st.groupOpen && !st.groupOnPeer:
		a.closeGroupEditor()
	case st.importOpen:
		a.closeImport()
	case a.propsOpen:
		a.closeProps()
	case a.helpOpen:
		a.helpOpen = false
		a.invalidate()
	case a.contactOpen:
		a.contactOpen = false
		a.invalidate()
	case a.aboutOpen:
		a.aboutOpen = false
		a.invalidate()
	case a.layoutSaveOpen:
		a.closeLayoutSave()
	case a.layoutManageOpen:
		a.closeLayoutManage()
	case a.seekStepOpen:
		a.closeSeekStep()
	case a.focusCell >= 0:
		a.exitFocus()
	case a.gridFullScreen:
		a.toggleGridFullScreen()
	case a.bareMode:
		// The screen comes back first: the mode is the outer layer, so a second
		// Esc is what leaves it.
		if a.bareFull {
			a.toggleBareFullScreen()
			return
		}
		a.toggleBareMode()
	}
}

// movePlayerSelection walks the active window by one grid step.
func (a *App) movePlayerSelection(dx, dy int) {
	st := &a.playerPage
	cols := playerCols(st.split)
	i := st.active
	switch {
	case dx < 0:
		if i%cols > 0 {
			i--
		}
	case dx > 0:
		if i%cols < cols-1 && i+1 < st.split {
			i++
		}
	case dy < 0:
		if i-cols >= 0 {
			i -= cols
		}
	case dy > 0:
		if i+cols < st.split {
			i += cols
		}
	}
	a.selectPlayerCell(i)
}
