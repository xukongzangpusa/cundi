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
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(func() s.Color { return a.stageFillLive() })).Children(func() {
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
	root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(func() s.Color { return a.stageFillLive() })).
		OnPointerMove(func(x, y float32) {
			a.wallPointerMoved(x, y)
			a.after("wall-idle", wallIdle, a.updateChrome)
			a.updateChrome()
		}).
		OnHover(func(in bool) {
			a.wallPointerHover(in)
			a.updateChrome()
		})
	root.Children(func() {
		ui.DynamicOn(a.rev.wall.Get, func(int) {
			a.playerGrid()
		})
		// The bands sit over the picture, so they are made after the grid: a
		// later sibling paints and takes the pointer on top of an earlier one.
		// They pass the pointer through so a dense wall keeps its cells
		// clickable under them.
		top := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Height(26)).PassThrough(true)
		bottom := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(80)).PassThrough(true)
		top.Children(func() {
			ui.Show(func() bool { return a.chrome.Get() > 0.01 }, func() {
				bar := c.TitleBar().Peek()
				ui.Row().Style(s.Height(26), s.Width(s.Fill), s.Align(s.Center), s.Padding(0, bar.Right+8, 0, bar.Left+10),
					s.Opacity(func() float32 { return a.chrome.Get() }),
					s.Background(func() s.Color { return a.titleFillLive() })).DragWindow().Children(func() {
					ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
						ui.Icon(mark).Style(s.Width(10.5), s.Height(15.5), s.TextColor(s.Palette.Text), s.Opacity(0.9))
						ui.Text("CundiPlayer").Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(s.Palette.Text))
						// The way back to the wall rides right beside the name, where
						// a player puts it.
						back := ui.ButtonBase().Style(s.Width(20), s.Height(18), s.Align(s.Center), s.Justify(s.Center), s.Radius(4), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover))).Label(T("common.back"))
						back = back.OnClick(a.toggleBareMode).Children(func() {
							icon("return", 14, s.Palette.TextMuted)
						})
						tipChip(back, T("common.backEsc"))
					})
					// The row states the picture the way the focus layer does: one dot
					// of the state's own ink, the plain state word and the source name,
					// so 播放模式 names what it plays instead of only the product.
					ui.DynamicOn(a.rev.player.Get, func(int) {
						target := a.transportTarget()
						if target < 0 {
							return
						}
						cell := &a.playerPage.cells[target]
						p := colors()
						status, ink := focusStatus(cell, p)
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).IgnoreInput(true).Children(func() {
							dot(ink, 6)
							ui.Text(status).Style(s.FontSize(11), s.TextColor(p.stageInk), s.SingleLine(true))
						})
						ui.Show(live(a.rev.player, func() bool { return cell.sourceName != "" }), func() {
							ui.Row().Style(s.Padding(0, 0, 0, 6)).Children(func() {
								ui.Text(func() string {
									a.rev.player.Get()
									return cell.sourceName
								}).Style(s.FontSize(11), s.TextColor(func() s.Color { return colors().stageMuted }), s.MaxWidth(240), s.SingleLine(true), s.Ellipsis("…"))
							})
						})
					})
					ui.Spacer().DragWindow()
				})
				// The row carries the window's own buttons, as the frame does, and
				// its empty space starts a window move.
				a.windowButtons()
			})
		})
		bottom.Children(func() {
			ui.Show(func() bool { return a.chrome.Get() > 0.01 && a.transportTarget() >= 0 }, func() {
				ui.DynamicOn(a.rev.transport.Get, func(int) {
					target := a.transportTarget()
					if target < 0 {
						return
					}
					// A dense wall docks the transport along the foot instead of
					// floating it over the pictures. It keeps the same wink: the
					// bar rides in with the title row and fades on the same timer.
					if a.transportInToolbar() {
						ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End)).Children(func() {
							ui.Box().Style(s.Width(s.Fill), s.Height(34),
								s.Background(func() s.Color { return a.titleFillLive() }),
								s.Opacity(func() float32 { return a.chrome.Get() })).Children(func() { a.toolbarTransport() })
						})
						return
					}
					a.floatingTransport(target)
				})
			})
		})
	})
}

// focusStatus is a cell's state word and dot ink for the focus and 播放模式
// title rows.
func focusStatus(cell *playerCell, p palette) (string, s.Color) {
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
	return status, ink
}

// revealChrome shows the overlay layer now and keeps it up for d, which is how
// a layer that opens on a playing picture still introduces its controls. The
// reveal is instant on purpose — it is feedback for the action that opened the
// layer — while later pointer moves fade in and out at the bar's pace.
func (a *App) revealChrome(d time.Duration) {
	now := time.Now()
	if c := currentCtx(); c != nil {
		now = c.Now()
	} else if a.mainCtx != nil {
		now = a.mainCtx.Now()
	}
	a.transportShown = true
	a.transportHideAt = now.Add(d)
	a.transportFade.stop(1)
	if a.chrome != nil {
		a.chrome.Set(1)
	}
	a.after("chrome-deadline", d, a.updateChrome)
}

// revealTransport brings the bar up for the arrow keys and holds it for the same
// moment the pointer gets before the fade begins.
func (a *App) revealTransport() {
	a.chromeShownAt = time.Now()
	a.revealChrome(1500 * time.Millisecond)
}

// floatingTransport centres the selected window's transport as the glass
// capsule IINA floats over the picture, inset from the window edges instead of
// spanning the whole width as the docked bar on the wall does. It speaks for a
// file, a live stream or an idle window, as the wall's bar does.
func (a *App) floatingTransport(i int) {
	c := ui.Current()
	widthOf := func(avail float32) float32 {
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
		return width
	}
	a.transportWidth = widthOf(c.Size().Peek().Width)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Padding(0, 28, 18, 28)).Children(func() {
		ui.Box().Style(
			s.Width(func() float32 { return widthOf(c.Size().Get().Width) }),
			s.Opacity(func() float32 { return a.chrome.Get() }),
		).Children(func() {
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
	btn := ui.ButtonBase().Style(s.Width(28), s.Height(28), s.Align(s.Center), s.Justify(s.Center), s.Radius(999), s.Cursor(s.CursorPointer), s.BorderWidth(1), s.BorderColor(s.Palette.
		Text.Alpha(0.18)), s.Background(bg.Alpha(0.55)), s.Hover(s.Background(bg.Alpha(0.82)), s.BorderColor(s.Palette.Text.Alpha(0.32)))).Tooltip(tip)
	btn.OnClick(fn).Children(func() { icon(name, 15, colors().stageInk) })
}

// toggleBareMode switches 播放模式 on and off; Esc is the other way out.
// The mode is written to the preferences, so the player reopens the way it was
// watched, and leaving it also gives the screen back.
func (a *App) toggleBareMode() {
	a.bareMode = !a.bareMode
	// Entering 播放模式 brings the brand row in for a moment, the way the
	// transport introduces itself; the wall then lets it fade.
	if a.bareMode {
		a.bareChromeAt = time.Now()
		a.transportFade.stop(1)
		if a.chrome != nil {
			a.chrome.Set(1)
		}
		a.after("wall-idle", wallIdle, a.updateChrome)
	}
	if !a.bareMode && a.bareFull {
		a.bareFull = false
		if a.win != nil {
			a.win.SetFullScreen(false)
		}
	}
	a.menuOpen.Set(-1)
	a.splitOpen.Set(false)
	a.refreshMenu()
	a.syncVideoHeight()
	a.savePrefs()
	a.syncPage()
	a.updateChrome()
}

// toggleBareFullScreen fills the screen with the player window, or gives the
// screen back; F and the bottom-right control both call it.
func (a *App) toggleBareFullScreen() {
	a.bareFull = !a.bareFull
	if a.win != nil {
		a.win.SetFullScreen(a.bareFull)
	}
	a.updateChrome()
}

// focusPlayerView shows one window over the whole content area. The grid keeps
// decoding behind it, so leaving focus never reopens a stream.
func (a *App) focusPlayerView() {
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
		if err := ui.Untrack(cell.video.Err); err != nil {
			a.playerCellFailed(i, err)
		} else if ui.Untrack(cell.video.Ended) {
			// Only a finished play ends the cell; a paused one keeps its picture,
			// its transport and its place.
			a.playerCellFailed(i, errStreamEnded)
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(func() s.Color { return a.stageFillLive() })).Children(func() {
		stage := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerRelease && ev.Button == 0 && ev.Clicks >= 2 &&
				(cell.state == cellEmpty || cell.state == cellError) &&
				strings.TrimSpace(cell.addr) != "" {
				a.playPlayerCell(i)
			}
		})
		stage.Children(func() {
			a.playerCellStage(i)
			a.cellBrackets(i, 0)
			// A recording is announced in the picture's top-right corner, always
			// on, exactly as the wall's own cells announce it.
			ui.Show(live(a.rev.player, func() bool { return cell.recording }), func() {
				ui.Row().Style(s.Position(s.Absolute), s.Right(6), s.Top(6), s.Gap(5), s.Align(s.Center)).IgnoreInput(true).Children(func() {
					dot(s.Hex("#ff453a"), 7)
					ui.Text(T("wall.recording")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.RGBA(255, 255, 255, 0.95)), ui.TextShadow(0, 1, 3, s.RGBA(0, 0, 0, 0.7)), s.SingleLine(true))
				})
			})
			// The picture keeps the wall's own quiet labels: the playing dot, the
			// sound glyph and the plain name with one soft shadow behind it.
			ui.Show(live(a.rev.player, func() bool { return cell.state == cellPlaying && !cell.paused }), func() {
				ui.Box().Style(s.Position(s.Absolute), s.Left(8), s.Top(8), s.Width(6), s.Height(6), s.Radius(999), s.Background(s.Palette.
					Accent)).IgnoreInput(true)
			})
			ui.Show(live(a.rev.player, func() bool {
				return st.audioOn && i == st.audioFocus && cell.audio && cell.state == cellPlaying && !cell.paused
			}), func() {
				ui.Row().Style(s.Position(s.Absolute), s.Right(8), s.Top(7), s.Gap(4), s.Align(s.Center)).
					IgnoreInput(true).Children(func() {
					icon("volume", 13, s.RGBA(255, 255, 255, 0.8))
					dot(s.Hex("#30d158"), 4)
				})
			})
			ui.Show(live(a.rev.player, func() bool { return cell.sourceName != "" }), func() {
				ui.Row().Style(s.Position(s.Absolute), s.Left(9), s.Bottom(7), s.MaxWidth(s.Percent(82)), s.Gap(6), s.Align(s.Center)).IgnoreInput(true).Children(func() {
					ui.Text(func() string {
						a.rev.player.Get()
						return cell.sourceName
					}).Style(s.FontSize(11),
						s.TextColor(func() s.Color {
							a.rev.player.Get()
							if a.cellShowsPicture(cell) {
								return s.RGBA(255, 255, 255, 0.78)
							}
							return a.inkSet(cell).muted
						}),
						ui.TextShadow(0, 1, 3, s.RGBA(0, 0, 0, 0.7)), s.SingleLine(true), s.Ellipsis("…"))
				})
			})
		})
		// IINA's one-picture layout: the picture is the window, and the corner
		// switches and the dock come up only while the pointer is near an edge.
		top := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Height(48)).
			OnHover(func(in bool) { a.setFocusHover(1, in) })
		bottom := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(120)).
			OnHover(func(in bool) { a.setFocusHover(2, in) })
		top.Children(func() {
			ui.Show(func() bool { return a.chrome.Get() > 0.01 }, func() {
				ui.DynamicOn(a.rev.player.Get, func(int) {
					ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(6), s.Align(s.Center),
						s.Opacity(func() float32 { return a.chrome.Get() })).Children(func() {
						// The state word only shows when the picture is not playing.
						ui.Show(live(a.rev.player, func() bool { return cell.state != cellPlaying }), func() {
							sk := a.inkSet(cell)
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).IgnoreInput(true).Children(func() {
								ui.Box().Style(s.Width(6), s.Height(6), s.Radius(999),
									s.Background(func() s.Color {
										a.rev.player.Get()
										_, ink := focusStatus(cell, colors())
										return ink
									}))
								ui.Text(func() string {
									a.rev.player.Get()
									status, _ := focusStatus(cell, colors())
									return status
								}).Style(s.FontSize(11), s.TextColor(func() s.Color {
									a.rev.player.Get()
									return sk.ink
								}), ui.TextShadow(0, 1, 3, s.RGBA(0, 0, 0, 0.7)), s.SingleLine(true))
							})
						})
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
			})
		})
		bottom.Children(func() {
			ui.Show(func() bool { return a.chrome.Get() > 0.01 }, func() {
				ui.DynamicOn(a.rev.transport.Get, func(int) {
					a.floatingTransport(i)
				})
			})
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
	// 多画面全屏 fills the screen with the wall.
	a.focusFull = !a.gridFullScreen
	if a.focusFull && a.win != nil && !a.win.IsFullScreen() {
		a.win.SetFullScreen(true)
	}
	a.syncVideoHeight()
	a.refreshMenu()
	a.syncPage()
	// The control layer introduces itself on the way in, as IINA's does, then
	// fades while the picture plays.
	a.revealChrome(2600 * time.Millisecond)
	a.updateChrome()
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
	if a.chrome != nil {
		a.chrome.Set(0)
	}
	if a.focusHover != nil {
		a.focusHover.Set(0)
	}
	a.syncVideoHeight()
	a.refreshMenu()
	a.syncPage()
	a.updateChrome()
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
	a.syncPage()
	if a.gridFullScreen {
		// Full screen carries no transport, so the outline has nothing to ride
		// and stays clear instead of freezing at the wall's last opacity.
		a.transportShown = false
		a.transportFade.stop(0)
		if a.chrome != nil {
			a.chrome.Set(0)
		}
	} else {
		a.updateChrome()
	}
}

// ---- keyboard ----

// playerShortcuts binds the prototype's bare keys. A field that takes text keeps
// them to itself, except Esc, which always reaches the dialogs.
func (a *App) playerShortcuts() {
	// Ctrl+I opens the import dialog, Ctrl+L the stream information for the
	// selected window and F1 the help; all are chords, so they stay available
	// while a field has the text focus.
	c := ui.Current()
	ui.Shortcut(ui.Ctrl, ui.KeyI, func() { a.openImport(-1) })
	ui.Shortcut(ui.Ctrl, ui.KeyO, a.openLocalFiles)
	ui.Shortcut(ui.Ctrl, ui.KeyL, func() { a.openStreamInfo(-1) })
	// Ctrl+Shift+P is the player's own mode switch: the wall edge to edge.
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyP, a.toggleBareMode)
	ui.Shortcut(0, ui.KeyF1, func() { a.helpOpen = true; a.touchDialogs() })
	if c.FocusTakesText() {
		ui.Shortcut(0, ui.KeyEscape, a.escapeAction)
		return
	}
	if a.focusCell >= 0 {
		i := a.focusCell
		// The arrow keys scrub the file that fills the focus layer, as they do
		// on the wall; there is no selection to move here.
		ui.Shortcut(0, ui.KeyLeft, func() {
			a.revealTransport()
			a.seekLocalBy(i, -a.seekStep())
		})
		ui.Shortcut(0, ui.KeyRight, func() {
			a.revealTransport()
			a.seekLocalBy(i, a.seekStep())
		})
		// Up and Down are the level keys here: the focus layer always has one
		// picture and no selection to move.
		ui.Shortcut(0, ui.KeyUp, func() { a.stepVolume(volumeKeyStep) })
		ui.Shortcut(0, ui.KeyDown, func() { a.stepVolume(-volumeKeyStep) })
		ui.Shortcut(0, ui.KeyEscape, a.exitFocus)
		ui.Shortcut(0, ui.KeyEnter, a.exitFocus)
		return
	}
	digits := []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8}
	for idx, key := range digits {
		split := playerSplits[idx]
		ui.Shortcut(0, key, func() { a.setPlayerSplit(split) })
	}
	ui.Shortcut(0, ui.KeyEnter, func() { a.toggleFocusCell(a.playerPage.active) })
	ui.Shortcut(0, ui.KeyF, func() {
		// In 播放模式 F is the player window's own full screen; on the wall it
		// still fills the screen with all the splits.
		if a.bareMode {
			a.toggleBareFullScreen()
			return
		}
		a.toggleGridFullScreen()
	})
	ui.Shortcut(0, ui.KeyEscape, a.escapeAction)
	ui.Shortcut(0, ui.KeyM, a.muteCurrentCell)
	ui.Shortcut(0, ui.KeyS, func() {
		a.stopPlayerCell(a.playerPage.active)
		a.refreshMenu()
		a.playerChanged()
	})
	ui.Shortcut(0, ui.KeyA, a.togglePlayerAudio)
	ui.Shortcut(0, ui.KeyLeft, func() {
		// The arrows are also a way to ask for the controls: the transport comes
		// up for a moment, then fades like it does after the pointer leaves.
		a.revealTransport()
		// While a local file plays, the arrows scrub it; otherwise they move the
		// selection, as before.
		if !a.seekLocalBy(a.localTransportCell(), -a.seekStep()) {
			a.movePlayerSelection(-1, 0)
		}
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		a.revealTransport()
		if !a.seekLocalBy(a.localTransportCell(), a.seekStep()) {
			a.movePlayerSelection(1, 0)
		}
	})
	ui.Shortcut(0, ui.KeyUp, func() {
		// While the wall is sounding, Up and Down move its level, as a player's
		// volume keys do; a silent wall keeps them for the grid selection.
		if a.volumeKeysActive() {
			a.stepVolume(volumeKeyStep)
			return
		}
		a.revealTransport()
		a.movePlayerSelection(0, -1)
	})
	ui.Shortcut(0, ui.KeyDown, func() {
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
	case a.themeOpen:
		a.closeThemeDialog()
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
	case a.subtitleOpen:
		a.closeSubtitleDialog()
	case a.propsOpen:
		a.closeProps()
	case a.helpOpen:
		a.helpOpen = false
		a.touchDialogs()
	case a.contactOpen:
		a.contactOpen = false
		a.touchDialogs()
	case a.aboutOpen:
		a.aboutOpen = false
		a.touchDialogs()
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
