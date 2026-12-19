// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"strconv"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The two inspectors — 分组管理 and 流信息 — are peers of the player window,
// like the event window: they open beside the wall instead of scrimming it, so
// the pictures keep playing and answering while a source is edited or a stream
// is read. Their open flags stay in the library and stream state; the sync below
// turns a flag change into a window show or hide on the main thread.

// peerTitleBand is the peers' own title bar: drag it to move the window beside
// the player, read the window's name and a muted one-line explanation, and close
// it back to the menu that opened it. Its controls wear the player title bar's
// manners — quiet at rest, Windows' close red under the pointer — so a peer
// reads as the same app, not a dialog.
func (a *App) peerTitleBand(iconName, title, sub string, closeFn func()) {
	p := colors()
	// TODO(mygo 1.0): .Background(a.titleFill()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Height(32), s.Width(s.Fill), s.Padding(0, 8), s.Gap(6), s.Align(s.Center), s.Background(a.titleFill())).DragWindow().Children(func() {
		icon(iconName, 13, p.ink)
		ui.Text(title).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		if sub != "" {
			// TODO(mygo 1.0): .TextColor(p.placeholder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(s.FontSize(11), s.TextColor(p.placeholder), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
		}
		ui.Spacer().DragWindow()
		btn := func(name, tip string, danger, disabled bool, fn func()) {
			e := ui.ButtonBase().Style(s.Width(31), s.Height(22), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Cursor(s.CursorPointer)).
				Tooltip(tip).Disabled(disabled).OnClick(fn)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			hovered := e.Hovered() && !disabled
			if hovered {
				if danger {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					e = e.Background(s.Hex("#c42b1c"))
				} else {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					e = e.Background(p.wash)
				}
			}
			if disabled {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				e = e.Style(ui.LiveOpacity(0.45))
			}
			e.Children(func() {
				ink := s.Palette.TextMuted
				if hovered {
					if danger {
						ink = s.Hex("#ffffff")
					} else {
						ink = p.danger
					}
				}
				icon(name, 13, ink)
			})
		}
		btn("close", T("common.close"), true, false, closeFn)
	})
}

// syncInspectorWindows turns the inspectors' open flags into window lifecycle.
// It runs on the main view pass, so a flag set from a menu, a cell menu or a
// peer's own close button lands here exactly once per transition. Headless
// (no player window) there is no desktop to open peers on; the view tests paint
// manageWindowView and infoWindowView directly.
func (a *App) syncInspectorWindows() {
	if a.win == nil {
		return
	}
	if a.lib.manageOpen != a.manageShown {
		a.manageShown = a.lib.manageOpen
		if a.manageShown {
			a.ensureManageWindow()
			a.manageWin.SetTitle("Cundi · " + T("manage.title"))
			a.manageWin.Show()
			a.manageWin.Focus()
		} else {
			a.rememberManageBounds()
			a.manageWin.Hide()
		}
	}
	if a.streamInfo.open != a.infoShown {
		a.infoShown = a.streamInfo.open
		if a.infoShown {
			a.ensureInfoWindow()
			a.infoWin.SetTitle("Cundi · " + T("info.title"))
			a.infoWin.Show()
			a.infoWin.Focus()
		} else {
			a.rememberInfoBounds()
			a.infoWin.Hide()
		}
	}
}

// manageWindowView paints the independent 分组管理 window: the drag band, then
// the same group/source split the dialog used, filling the window so both panes
// grow with it instead of sitting in a fixed card.
func (a *App) manageWindowView() {
	c := ui.Current()
	c.SetTheme(themeFor(a.effectiveMode()))
	c.SetZoom(a.zoomFactor())
	c.SetMenuPresentation(ui.PopoverMenus)
	st := &a.lib
	// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
	c.OnShortcut(0, ui.KeyEscape, func() {
		// The peer's layers close from the top: confirmation, 复制/移动 dialog,
		// group editor, source editor, then the manager itself.
		switch {
		case st.confirmOpen:
			a.closeConfirm()
		case st.manageTransferID != "":
			st.manageTransferID = ""
			a.invalidate()
		case st.groupOpen:
			a.closeGroupEditor()
		case st.editorOpen:
			a.closeSourceEditor()
		default:
			a.closeManage()
		}
	})
	a.flushManageSearch()

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		a.peerTitleBand("devlist", T("manage.title"), T("manage.subtitle"), a.closeManage)
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Padding(12, 14)).Children(func() {
			// TODO(mygo 1.0): ui.Split takes a signal in 1.0, not a pointer: keep st.manageSplit in a *ui.Signal and pass it
			// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
			ui.Split(&st.manageSplit, func() {
				a.manageGroupsPane()
			}, func() {
				a.manageSourcesPane()
			}).Style(s.Height(s.Fill)).SplitReset(168)
		})
	})
	// An editor opened from this window paints here, so it covers the manager
	// instead of sitting on the main window below it. The same goes for the group
	// editor and a delete confirmation.
	if st.groupOpen && st.groupOnPeer {
		a.groupEditorView()
	}
	if st.editorOpen && st.editorOnPeer {
		a.sourceEditorView()
	}
	a.renderConfirmInManage()
	a.manageTransferView()
}

// infoWindowView paints the independent 流信息 window. It carries two tabs:
// 窗口 is the detail of one cell plus that cell's own log ring, and 事件 is the
// wall-wide event feed that used to have a window of its own — the same history
// with the same click-to-jump, one window less on the desktop.
func (a *App) infoWindowView() {
	c := ui.Current()
	c.SetTheme(themeFor(a.effectiveMode()))
	c.SetZoom(a.zoomFactor())
	c.SetMenuPresentation(ui.PopoverMenus)
	// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
	c.OnShortcut(0, ui.KeyEscape, a.closeStreamInfo)
	st := &a.streamInfo

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		a.peerTitleBand("info", T("info.title"), T("info.subtitle"), a.closeStreamInfo)
		a.infoTabBar()
		if st.tab == infoTabEvents {
			a.infoEventsPane()
			return
		}
		a.infoCellPane()
	})
	// Only the 窗口 tab reads changing stream data; the event list repaints when
	// the wall records something.
	if st.open && st.auto && st.tab == infoTabWindow {
		if wait := time.Until(st.updated.Add(time.Second)); wait > 0 {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(wait)
		} else {
			st.updated = time.Now()
			a.invalidate()
		}
	}
}

// infoTabBar switches between the per-window inspector and the event feed.
func (a *App) infoTabBar() {
	st := &a.streamInfo

	p := colors()
	// TODO(mygo 1.0): .Background(a.titleFill()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Padding(0, 14), s.Gap(4), s.Align(s.Center), s.Background(a.titleFill())).Children(func() {
		tab := func(label string, idx int, badge string) {
			active := st.tab == idx
			e := ui.ButtonBase().Style(s.Height(22), s.Padding(0, 10), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).OnClick(func() {
				st.tab = idx
				st.updated = time.Now()
				a.invalidate()
			})
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if active {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				e = e.Background(p.wash)
			} else if e.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				e = e.Background(s.Palette.SurfaceHover)
			}
			ink := s.Palette.TextMuted
			if active {
				ink = s.Palette.Text
			}
			e.Children(func() {
				ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
					ui.Text(label).Style(s.FontSize(12), s.TextColor(ink))
					if badge != "" {
						// TODO(mygo 1.0): .TextColor(p.placeholder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(badge).Style(s.FontSize(10.5), s.TextColor(p.placeholder))
					}
				})
			})
		}
		tab(T("info.tabWindow"), infoTabWindow, "")
		badge := ""
		if n := len(a.events); n > 0 {
			badge = strconv.Itoa(n)
		}
		tab(T("info.tabEvents"), infoTabEvents, badge)
	})
}

// infoCellPane is the 窗口 tab: the window list, the detail of the chosen one,
// and the refresh strip along the bottom.
func (a *App) infoCellPane() {
	st := &a.streamInfo

	ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Gap(12), s.Padding(12, 14)).Children(func() {
		a.streamInfoList()
		// The detail pane scrolls and is Selectable: any field — value,
		// label or log line — is a drag and a right-click away from copied.
		ui.ScrollView().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 14, 0, 0)).Selectable().
				Children(func() { a.streamInfoDetail() })
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 14), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.
		Surface)).Children(func() {
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep st.auto in a *ui.Signal and pass it
		ui.Checkbox(&st.auto, T("info.autoRefresh")).Style(s.FontSize(12), s.Cursor(s.CursorPointer))
		ui.Textf(T("info.updatedAt"), st.updated.Format("15:04:05")).
			Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Spacer()
		dialogButton(T("common.refresh"), func() {
			st.updated = time.Now()
			a.invalidate()
		})
	})
}

// infoEventsPane is the 事件 tab: the newest-first feed the event window used to
// paint, with 清空事件 along the bottom. A click still jumps to the window an
// entry came from.
func (a *App) infoEventsPane() {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(12, 14), s.Gap(8)).Children(func() {
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(2), s.Background(s.Palette.
			Background), s.Overflow(s.Clip)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(a.events) == 0 {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(colors().placeholder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(T("events.empty")).Style(s.FontSize(12), s.TextColor(colors().placeholder))
				})
				return
			}
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(4, 8), s.Gap(1)).Children(func() {
					for i := len(a.events) - 1; i >= 0; i-- {
						a.eventRow(a.events[i])
					}
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spacer()
			clear := dialogButton(T("events.clear"), a.clearEvents)
			if len(a.events) == 0 {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				clear = clear.Disabled(true).Style(ui.LiveOpacity(0.55))
			}
		})
	})
}

// The inspector peers' floors. The manager is the wider one: every source row
// carries 复制 and 移动 beside its name.
const (
	manageMinWidth  = 720
	manageMinHeight = 480
	infoMinWidth    = 560
	infoMinHeight   = 400
)

// ensureManageWindow creates the 分组管理 peer once, at the size and place the
// operator left it this session. It hides its native buttons like the player
// does and draws its own band, so both windows wear the same appearance.
func (a *App) ensureManageWindow() {
	if a.manageWin != nil && !a.manageWin.IsDestroyed() {
		return
	}
	x, y := a.manageX, a.manageY
	if x == 0 && y == 0 {
		x, y = a.peerSeat(a.manageW, a.manageH, 36)
	}
	a.manageWin = mygo.NewWindow(mygo.WindowOptions{
		Title:             "Cundi · " + T("manage.title"),
		Width:             a.manageW,
		Height:            a.manageH,
		X:                 x,
		Y:                 y,
		MinWidth:          manageMinWidth,
		MinHeight:         manageMinHeight,
		TitleBarStyle:     mygo.TitleBarHidden,
		TitleBarHeight:    32,
		HideWindowButtons: true,
		BackgroundColor:   a.WindowBackground(),
		Content:           ui.View(a.manageWindowView),
	})
	if err := a.manageWin.SetIcon(AppIcon()); err != nil {
		a.log.Warn("set manage window icon", "err", err)
	}
	// Closing the window is hiding it: the page, the keyword and the split
	// survive, and 视频 → 分组管理 brings the same window back.
	a.manageWin.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		a.closeManage()
	})
}

// ensureInfoWindow creates the 流信息 peer once, the same way as the manage
// window, a step lower so the two inspectors cascade instead of stacking.
func (a *App) ensureInfoWindow() {
	if a.infoWin != nil && !a.infoWin.IsDestroyed() {
		return
	}
	x, y := a.infoX, a.infoY
	if x == 0 && y == 0 {
		x, y = a.peerSeat(a.infoW, a.infoH, 72)
	}
	a.infoWin = mygo.NewWindow(mygo.WindowOptions{
		Title:             "Cundi · " + T("info.title"),
		Width:             a.infoW,
		Height:            a.infoH,
		X:                 x,
		Y:                 y,
		MinWidth:          infoMinWidth,
		MinHeight:         infoMinHeight,
		TitleBarStyle:     mygo.TitleBarHidden,
		TitleBarHeight:    32,
		HideWindowButtons: true,
		BackgroundColor:   a.WindowBackground(),
		Content:           ui.View(a.infoWindowView),
	})
	if err := a.infoWin.SetIcon(AppIcon()); err != nil {
		a.log.Warn("set info window icon", "err", err)
	}
	a.infoWin.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		a.closeStreamInfo()
	})
}

// rememberManageBounds stores the manage peer's place and size, saving them so a
// restart opens at the size the operator left it.
func (a *App) rememberManageBounds() {
	if a.manageWin == nil || a.manageWin.IsDestroyed() {
		return
	}
	r := a.manageWin.Bounds()
	if r.Width <= 0 || r.Height <= 0 {
		return
	}
	a.manageX, a.manageY = r.X, r.Y
	a.manageW = max(min(r.Width, 1600), manageMinWidth)
	a.manageH = max(min(r.Height, 1200), manageMinHeight)
	a.savePrefs()
}

// rememberInfoBounds stores the info peer's place and size for this session and
// the next, mirroring rememberManageBounds.
func (a *App) rememberInfoBounds() {
	if a.infoWin == nil || a.infoWin.IsDestroyed() {
		return
	}
	r := a.infoWin.Bounds()
	if r.Width <= 0 || r.Height <= 0 {
		return
	}
	a.infoX, a.infoY = r.X, r.Y
	a.infoW = max(min(r.Width, 1600), infoMinWidth)
	a.infoH = max(min(r.Height, 1200), infoMinHeight)
	a.savePrefs()
}

// peerSeat picks a peer's first open place: to the player's right with a small
// gap, to its left when the screen ends there, and inside the work area either
// way. dy steps successive peers down so they cascade instead of stacking.
func (a *App) peerSeat(w, h, dy int) (int, int) {
	b := a.win.Bounds()
	x, y := b.X+b.Width+12, b.Y+dy
	wa := mygo.Screen.PrimaryDisplay().WorkArea
	if wa.Width <= 0 || wa.Height <= 0 {
		return x, y
	}
	if x+w > wa.X+wa.Width {
		x = b.X - w - 12
	}
	x = max(min(x, wa.X+wa.Width-w), wa.X)
	y = max(min(y, wa.Y+wa.Height-h), wa.Y)
	return x, y
}
