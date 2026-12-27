// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"log/slog"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/data"
	"github.com/xukongzangpusa/cundi/pkg/conf"
	"github.com/xukongzangpusa/cundi/pkg/player"
)

// View builds the player window once. The elements stay for the life of the
// window; everything that changes is bound to a signal, and only the top-level
// page switch, the open dialogs and the wall's layout structure are remade when
// their own state changes.
func (a *App) View() {
	c := ui.Current()
	if c != nil {
		a.mainCtx = c
	}
	a.ensureReactive()
	// A "system" preference follows the OS appearance, which c.Theme() carries at
	// the start of the pass, before SetTheme replaces it. An explicit choice wins
	// for the rest of the session.
	if a.themePref == "system" && !a.themeManual && !a.themeOpen {
		a.dark = ui.Untrack(func() bool { return c.Theme().Dark })
	}
	c.SetTheme(themeFor(a.effectiveMode()))
	// The interface scale is a content zoom: one factor for text, controls,
	// menus, dialogs and hit tests, and no-op while it stays the same.
	c.SetZoom(a.zoomFactor())
	// Popup menus draw in the window with the theme's look, like every other
	// panel here.
	c.SetMenuPresentation(ui.PopoverMenus)

	// The floating transport's width is set while the wall paints; a page without
	// it (focus, 播放模式) falls back to the window width.
	a.transportWidth = 0
	a.syncWindowButtons()
	a.syncInspectorWindows()
	a.syncCarouselWindow()
	a.installWatchers(c)
	a.playerShortcuts()

	root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))
	root.Children(func() {
		// The page switches only when the operator leaves the wall for the focus
		// layer, 多画面全屏 or 播放模式: those are different trees.
		ui.DynamicOn(a.page.Get, func(page int) {
			switch page {
			case 1:
				a.focusPlayerView()
			case 2:
				a.gridFullScreenView()
			case 3:
				a.bareView()
			default:
				a.wallPageView()
			}
		})
		// Dialogs and the toast float over whichever page is showing.
		a.dialogsView()
		a.toastView()
	})
	// The whole window accepts a file drag; a drop on a cell is handled there.
	a.handleWindowFiles(root)
}

// installWatchers wires the things that follow state rather than a click: the
// window's theme and zoom, the remembered window size, the clock, the playback
// watchdog and the position-save timer. They live as long as the window.
func (a *App) installWatchers(c *ui.Context) {
	ui.Watch(a.theme.Get, func(mode string, _ string) {
		c.SetTheme(themeFor(mode))
		a.syncWindowButtons()
	})
	ui.Watch(a.zoom.Get, func(z float32, _ float32) {
		c.SetZoom(z)
	})
	ui.Watch(func() ui.Size { return c.Size().Get() }, func(sz ui.Size, _ ui.Size) {
		a.rememberWindowSizeAt(sz)
	})
	if !a.clockArmed {
		a.clockArmed = true
		a.armClock(c)
	}
	if a.playerDecoding(-1) > 0 || a.localPlaying() {
		a.armPlayWatch(c)
	}
	if a.localPlaying() {
		a.armPositionSave(c, positionSaveEvery)
	}
}

// ensureReactive creates the view signals when the app was not built through
// New, so a test constructing an App literal still has working bindings.
func (a *App) ensureReactive() {
	if a.page == nil {
		a.initReactive()
	}
}

// wallPageView is the normal window: the title strip and menu row, the wall
// with its play list, and the window's own buttons over the top-right corner.
func (a *App) wallPageView() {
	root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))
	root.Children(func() {
		a.menuBarView()
		a.workspaceView()
		a.windowButtons()
	})
}

// dialogsView is the dialog region: the modal layers are rebuilt when a
// dialog's state changes, never the page under them.
func (a *App) dialogsView() {
	ui.DynamicOn(a.rev.dialog.Get, func(int) {
		a.renderLibraryDialogs()
		a.renderInfoDialogs()
		a.renderStaticDialogs()
		a.renderConfirm()
	})
}

// syncWindowButtons keeps the system window controls of the hidden title bar on
// the same side of light and dark as the drawn bar. Windows only; other
// platforms follow their own appearance, which is what this asks for anyway.
func (a *App) syncWindowButtons() {
	if a.win == nil {
		return
	}
	// The pin's state is authoritative: if the platform dropped TOPMOST (a
	// full-screen round trip, a hide/show), put it back before repainting.
	if a.onTop != nil && a.win.IsAlwaysOnTop() != a.onTop.Peek() {
		a.win.SetAlwaysOnTop(a.onTop.Peek())
	}
	dark := !lookFor(a.effectiveMode()).light
	if a.buttonsSet && a.buttonsDark == dark {
		return
	}
	a.buttonsSet, a.buttonsDark = true, dark
	if dark {
		a.win.SetWindowButtonsTheme(mygo.ThemeDark)
		return
	}
	a.win.SetWindowButtonsTheme(mygo.ThemeLight)
}

// workspaceView gives the wall the frame between the toolbar and the bottom.
// The stage fills it, so the panels reach the window's edges as in the prototype.
func (a *App) workspaceView() {
	// The stage behind the panes is the chrome fill; the pictures carry their own
	// black.
	bg := s.Palette.Background
	ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Background(bg)).Children(func() {
		a.wallWithPanels()
	})
}

// workspaceTopGap is the chrome gap between the menu row and the wall's black
// card. Both columns share it so the play list's divider starts level with the
// card instead of poking up into the gap.
const workspaceTopGap = 8

// wallWithPanels lays out the play list beside the wall, resizable and clamped
// to 160..420. The events left for a window of their own, so the wall keeps
// every pixel the play list does not take.
//
// The panel and the wall are siblings, not a split: the play list's shell
// carries the width that slides between zero and the panel's open width, so
// the divider, its grip and the list stay mounted throughout a show or hide.
// While the window resizes for the slide, wallLock holds the wall at the width
// it had so the pictures keep their size.
func (a *App) wallWithPanels() {
	row := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip), s.Padding(workspaceTopGap, 0, 0, 0))
	row.Children(func() {
		a.playerWallColumn()
		a.playListShell(row)
	})
}

// renderInfoDialogs draws the read-only 窗口属性 dialog; 流信息 lives in its own
// peer window now, so it no longer scrims the wall.
func (a *App) renderInfoDialogs() {
	if a.propsOpen {
		a.propsView()
	}
}

// playerWallColumn gives the grid every pixel the play list does not take. The
// control bar floats inside the page, so the column itself is one surface.
func (a *App) playerWallColumn() {
	ui.Box().Style(
		s.Height(s.Fill),
		s.Dynamic(func() s.Attr {
			if w := a.wallLock.Get(); w > 0 {
				return s.Of(s.Width(w), s.NoShrink(true))
			}
			return s.Of(s.Grow(1), s.MinWidth(0))
		}),
	).Children(func() {
		a.playerPageView()
	})
}

// toastView is the bottom-center pill shown for 2.2 seconds. A destructive
// action keeps it longer and adds 撤销, which runs the undo and closes it.
func (a *App) toastView() {
	// The local transport occupies the strip along the bottom; the pill steps
	// above it so it never covers a control the operator may need.
	bottom := float32(40)
	if a.focusCell >= 0 || a.localTransportCell() >= 0 {
		bottom = 84
	}
	ui.Show(func() bool { return a.toastText.Get() != "" }, func() {
		ui.Overlay(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(bottom), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Row().Style(s.Background(s.Palette.Inverse), s.Radius(999), s.Padding(9, 20), s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 16, Spread: 0, Color: s.RGBA(0, 0, 0, 0.25)}), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text(a.toastText).Style(s.FontSize(13), s.TextColor(s.Palette.InverseText))
					ui.Show(func() bool { return a.toastText.Get() != "" && a.toastFn != nil }, func() {
						ui.ButtonBase().Style(s.Radius(999), s.Padding(2, 8), s.Cursor(s.CursorPointer)).
							OnClick(func() {
								fn := a.toastFn
								a.clearToast()
								if fn != nil {
									fn()
								}
							}).Children(func() {
							ui.Text(T("common.undo")).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Hex("#7fe0a8")))
						})
					})
				})
			})
		})
	})
}

// Stop releases every cell's decoder, audio chain and pending reconnect. The
// window's close handler calls it before the process exits.
func (a *App) Stop() {
	a.stopPlayerCells()
	// The inspector peers go with the player: leaving them up would keep the
	// process alive with nothing left to show.
	if a.manageWin != nil && !a.manageWin.IsDestroyed() {
		a.manageWin.Destroy()
	}
	if a.infoWin != nil && !a.infoWin.IsDestroyed() {
		a.infoWin.Destroy()
	}
	if a.carouselWin != nil && !a.carouselWin.IsDestroyed() {
		a.carouselWin.Destroy()
	}
	// Stopping records the final position of every local file, and no frame is
	// left to run the debounce: write the document now or the last few seconds
	// of a film are lost on quit.
	a.writePrefs()
}

// New builds the player state. The window is attached with SetWindow after it is
// created, so post can publish on the main thread. A library is optional so the
// wall can be exercised headless without a database; the panel appears when one
// is handed in.
func New(cfg conf.PlayerFile, log *slog.Logger, libs ...Library) *App {
	if log == nil {
		log = slog.Default()
	}
	// The play list is pinned to the window's right edge; a config seed or a
	// stored document cannot move it, so the layout never varies.
	cfg.UI.TreeRight = true
	// 深色 is the build's default appearance. A configuration written by an older
	// build may still name system, light, dark or black; normalTheme keeps the look
	// the operator had, and 跟随系统 falls back to 深色 so 回到默认 never pins a
	// retired appearance.
	cfg.UI.Theme = normalTheme(cfg.UI.Theme)
	if cfg.UI.Theme == "system" {
		cfg.UI.Theme = "cinema"
	}
	a := &App{
		cfg:           cfg,
		log:           log,
		themePref:     cfg.UI.Theme,
		scale:         "normal",
		scaleCustom:   defaultScaleCustom,
		remember:      true,
		defaultUI:     cfg.UI,
		autoPlay:      false,
		lowLatency:    true,
		minimizePause: true,
		subtitleAuto:     true,
		subtitleSnapshot: true,
		subEmbeddedCache: make(map[string][]player.EmbeddedSubtitle),
	}
	a.dark = darkMode(a.themePref)
	// Nothing is stored on a first run, so the interface reads the OS here;
	// loadPrefs re-resolves it once a stored language comes back.
	applyLang(a.langPref)
	a.playerPage.split = defaultPlayerSplit
	a.playerPage.audioOn = true
	a.playerPage.audioFocus = 0
	a.playerPage.volume = 100
	a.playerPage.cells[0].audio = true
	a.toolbarVisible = true
	a.manageW, a.manageH = 980, 700
	a.infoW, a.infoH = 820, 600
	a.carouselW, a.carouselH = 560, 640
	a.carouselOff = map[string]bool{}
	a.focusCell = -1
	a.patrolLeft = a.patrolSeconds()
	a.initReactive()
	if len(libs) > 0 && libs[0] != nil {
		a.lib = libraryState{
			lib:         libs[0],
			mode:        cfg.UI.ListMode,
			width:       defaultTreeWidth,
			groupID:     data.GroupAllID,
			open:        map[string]bool{},
			counts:      map[string]int64{},
			manageSize:  pageSizeOption(cfg.UI.PageSize),
			manageSplit: 210,
		}
		// Preferences win over the config's first-run seeds, and they land before
		// the first group reaches the wall so the restored split sticks.
		a.loadPrefs()
		// The picked window and the sound outlet restored above are the
		// operator's last choices; the wall load below starts windows and moves
		// both along with them, so the remembered values are taken first and put
		// back after the wall is stopped.
		focus := a.playerPage.audioFocus
		active := a.playerPage.active
		a.reloadLibrary()
		a.refreshLayouts()
		// A stored document may have collapsed both seeded groups; on a first run
		// keep 全部 open so the panel never looks empty on purpose.
		if !a.prefsLoaded {
			a.lib.open[data.GroupAllID] = true
			a.lib.open[data.GroupRecentID] = true
		}
		// Start on 全部: a monitoring wall should show its catalogue without the
		// operator clicking a group first.
		a.loadGroupToWall(data.GroupAllID)
		// Launch restores the wall but starts nothing: the sources come back with
		// their names, and 播放 on the toolbar (or a double click) starts them.
		for i := 0; i < a.playerPage.split; i++ {
			a.stopPlayerCell(i)
		}
		if focus >= 0 && focus < a.playerPage.split {
			a.playerPage.audioFocus = focus
		}
		if active >= 0 && active < a.playerPage.split {
			a.playerPage.active = active
		}
	}
	// The first layout is not a split change: no slide-in animation on launch.
	a.gridSplitSeen = a.playerPage.split
	a.syncPage()
	a.theme.Set(a.effectiveMode())
	a.libWidth.Set(a.lib.width)
	if a.treeVisible.Peek() {
		a.panelW.Set(a.lib.width + panelGripWidth)
	} else {
		a.panelW.Set(0)
	}
	return a
}

func (a *App) SetWindow(w *mygo.Window) {
	a.win = w
	if w != nil {
		w.OnMinimize(a.pauseForMinimize)
		w.OnRestore(a.resumeAfterMinimize)
	}
}

// post publishes a background result on the main thread and redraws. Without a
// window (headless view tests) it queues the callback instead: the test
// goroutine runs the queue through observe, so background results and the
// test's own state access stay on one goroutine, as the window's message loop
// keeps them in production.
func (a *App) post(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	a.headlessMu.Lock()
	a.headlessQ = append(a.headlessQ, fn)
	a.headlessMu.Unlock()
}

// uiClock is the clock deadlines live on: the window's clock when one is
// driving the view, and time.Now otherwise. Timers are scheduled on the same
// clock, so a deadline and its callback always agree.
func (a *App) uiClock() time.Time {
	if c := currentCtx(); c != nil {
		return c.Now()
	}
	if a.mainCtx != nil {
		return a.mainCtx.Now()
	}
	return time.Now()
}

// toast shows the bottom-center pill for 2.2 seconds.
func (a *App) toast(text string) {
	a.toastText.Set(text)
	a.toastUntil = a.uiClock().Add(2200 * time.Millisecond)
	a.toastFn = nil
	a.toastText.Notify()
	a.armToastClear()
}

// toastUndo keeps the pill longer and offers 撤销, so a delete stays reversible
// without a second confirmation the operator did not ask for.
func (a *App) toastUndo(text string, undo func()) {
	a.toastFn = undo
	a.toastText.Set(text)
	a.toastUntil = a.uiClock().Add(6 * time.Second)
	a.toastText.Notify()
	a.armToastClear()
}

// clearToast hides the pill now.
func (a *App) clearToast() {
	a.toastFn = nil
	a.toastText.Set("")
	a.toastUntil = time.Time{}
	a.cancelTimer("toast")
}

// armToastClear schedules the pill's disappearance for when its time is up. A
// second toast before the first expires moves the deadline later, so the timer
// must follow the latest one rather than keep the earliest.
func (a *App) armToastClear() {
	until := a.toastUntil
	if until.IsZero() {
		return
	}
	a.afterLatest("toast", until.Sub(a.uiClock()), func() {
		if a.toastUntil.Equal(until) {
			a.clearToast()
		}
	})
}
