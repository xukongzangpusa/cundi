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
	ui.Row().Style(s.Height(32), s.Width(s.Fill), s.Padding(0, 8), s.Gap(6), s.Align(s.Center), s.Background(func() s.Color { return a.titleFillLive() })).DragWindow().Children(func() {
		icon(iconName, 13, p.ink)
		ui.Text(title).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		if sub != "" {
			ui.Text(sub).Style(s.FontSize(11), s.TextColor(func() s.Color { return colors().placeholder }), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
		}
		ui.Spacer().DragWindow()
		btn := func(name, tip string, danger, disabled bool, fn func()) {
			attrs := []s.Attr{s.Width(31), s.Height(22), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Cursor(s.CursorPointer)}
			if danger {
				attrs = append(attrs, s.Hover(s.Background(s.Hex("#c42b1c"))))
			} else {
				attrs = append(attrs, s.Hover(s.Background(p.wash)))
			}
			if disabled {
				attrs = append(attrs, s.Opacity(0.45))
			}
			e := ui.ButtonBase().Style(attrs...).Tooltip(tip).Disabled(disabled).OnClick(fn)
			ink := s.Palette.TextMuted
			if danger {
				ink = s.Palette.Text
			}
			e.Children(func() { icon(name, 13, ink) })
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
	ui.DynamicOn(a.rev.lib.Get, func(int) {
		a.manageWindowViewBody()
	})
}

func (a *App) manageWindowViewBody() {
	c := ui.Current()
	c.SetTheme(themeFor(a.effectiveMode()))
	c.SetZoom(a.zoomFactor())
	c.SetMenuPresentation(ui.PopoverMenus)
	st := &a.lib
	ui.Shortcut(0, ui.KeyEscape, func() {
		// The peer's layers close from the top: confirmation, 复制/移动 dialog,
		// group editor, source editor, then the manager itself.
		switch {
		case st.confirmOpen:
			a.closeConfirm()
		case st.manageTransferID != "":
			a.closeManageTransfer()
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
			ui.Split(a.float32Sig(&st.manageSplit), func() {
				a.manageGroupsPane()
			}, func() {
				a.manageSourcesPane()
			}).Reset(168).Style(s.Height(s.Fill))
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
	ui.DynamicOn(func() int { return a.rev.player.Get() + a.rev.events.Get() }, func(int) {
		a.infoWindowViewBody()
	})
}

func (a *App) infoWindowViewBody() {
	c := ui.Current()
	c.SetTheme(themeFor(a.effectiveMode()))
	c.SetZoom(a.zoomFactor())
	c.SetMenuPresentation(ui.PopoverMenus)
	ui.Shortcut(0, ui.KeyEscape, a.closeStreamInfo)
	st := &a.streamInfo
	// Only the 窗口 tab reads changing stream data; the event list repaints
	// when the wall records something. One named timer covers the refresh,
	// however many times the view rebuilds meanwhile.
	if st.open && st.auto && st.tab == infoTabWindow {
		if time.Since(st.updated) >= time.Second {
			st.updated = time.Now()
		}
		a.after("info", time.Until(st.updated.Add(time.Second)), func() {
			a.streamInfo.updated = time.Now()
			a.touchPlayer()
		})
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		a.peerTitleBand("info", T("info.title"), T("info.subtitle"), a.closeStreamInfo)
		a.infoTabBar()
		ui.Show(func() bool { return st.tab == infoTabEvents }, func() {
			a.infoEventsPane()
		}, func() {
			a.infoCellPane()
		})
	})
}

// infoTabBar switches between the per-window inspector and the event feed.
func (a *App) infoTabBar() {
	st := &a.streamInfo

	p := colors()
	ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Padding(0, 14), s.Gap(4), s.Align(s.Center), s.Background(func() s.Color { return a.titleFillLive() })).Children(func() {
		tab := func(label string, idx int, badge string) {
			active := st.tab == idx
			attrs := []s.Attr{s.Height(22), s.Padding(0, 10), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)}
			if active {
				attrs = append(attrs, s.Background(p.wash))
			} else {
				attrs = append(attrs, s.Hover(s.Background(s.Palette.SurfaceHover)))
			}
			e := ui.ButtonBase().Style(attrs...).OnClick(func() {
				st.tab = idx
				st.updated = time.Now()
				a.touchPlayer()
			})
			ink := s.Palette.TextMuted
			if active {
				ink = s.Palette.Text
			}
			e.Children(func() {
				ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
					ui.Text(label).Style(s.FontSize(12), s.TextColor(ink))
					if badge != "" {
						ui.Text(badge).Style(s.FontSize(10.5), s.TextColor(func() s.Color { return colors().placeholder }))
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
		a.scrollView().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 14, 0, 0)).Selectable().
				Children(func() { a.streamInfoDetail() })
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 14), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.
		Surface)).Children(func() {
		a.checkbox(&st.auto, T("info.autoRefresh")).Style(s.FontSize(12), s.Cursor(s.CursorPointer))
		ui.Textf(T("info.updatedAt"), st.updated.Format("15:04:05")).
			Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Spacer()
		dialogButton(T("common.refresh"), func() {
			st.updated = time.Now()
			a.touchPlayer()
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
			ui.Show(func() bool { return len(a.events) == 0 }, func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(T("events.empty")).Style(s.FontSize(12), s.TextColor(func() s.Color { return colors().placeholder }))
				})
			})
			ui.Show(func() bool { return len(a.events) > 0 }, func() {
				a.scrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(4, 8), s.Gap(1)).Children(func() {
						for i := len(a.events) - 1; i >= 0; i-- {
							a.eventRow(a.events[i])
						}
					})
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spacer()
			dialogButton(T("events.clear"), a.clearEvents).
				Disabled(func() bool { return len(a.events) == 0 }).
				Style(ui.LiveOpacity(func() float32 {
					if len(a.events) == 0 {
						return 0.55
					}
					return 1
				}))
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
