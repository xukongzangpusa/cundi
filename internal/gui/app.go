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

	"github.com/xukongzangpusa/cundi/internal/conf"
	"github.com/xukongzangpusa/cundi/internal/data"
)

// View builds the whole player window each frame on the main thread. Background
// work (pull, decode, audio) publishes through post, so the view only reads state.
func (a *App) View() {
	ui.Dynamic(func() {
		a.beginFrame()
		a.ViewBody()
	})
}

func (a *App) ViewBody() {
	// The preference debounce has to run on every frame, including the focus and
	// full-screen paths below that return early: a resume point saved while a
	// film plays in the focus layer would otherwise never reach disk.
	c := ui.Current()
	defer a.flushPrefs()
	// A "system" preference follows the OS appearance, which c.Theme() carries at
	// the start of the pass, before SetTheme replaces it. An explicit choice wins
	// for the rest of the session.
	if a.themePref == "system" && !a.themeManual {
		a.dark = c.Theme().Dark
	}
	c.SetTheme(themeFor(a.effectiveMode()))
	// The interface scale is a content zoom: one factor for text, controls,
	// menus, dialogs and hit tests, and no-op while it stays the same.
	c.SetZoom(a.zoomFactor())
	// Popup menus — the copy menu over selected text, and any ContextMenu we
	// grow later — draw in the window with the theme's look, like every other
	// panel here: the desktop's own menu beside this window reads as another
	// app's, the way the system title bar did before it was hidden.
	c.SetMenuPresentation(ui.PopoverMenus)

	// The floating transport's width is set while the wall paints; a page without
	// it (focus, 播放模式) falls back to the window width.
	a.transportWidth = 0
	a.syncWindowButtons()
	// The inspectors are peers of this window: a flag set by a menu or a cell
	// becomes a show or hide here, on the main thread, once per transition.
	a.syncInspectorWindows()
	// 轮播管理 is a peer too, opened from 媒体.
	a.syncCarouselWindow()
	// The play list's slide moves the window and the panel together; one frame at
	// a time keeps the pictures still while it runs.
	a.tickTreeAnim()
	// The window's page size is the operator's: remember it as it settles so
	// the next start opens the same view.
	a.rememberWindowSize()
	a.playerShortcuts()
	a.tickPatrol()
	a.tickLocalPositions()
	// The focus layer shows one window over everything; the wall keeps decoding
	// underneath, so leaving it needs no new pull.
	if a.focusCell >= 0 {
		a.focusPlayerView()
		a.renderLibraryDialogs()
		a.renderInfoDialogs()
		a.renderStaticDialogs()
		a.renderConfirm()
		a.renderToast()
		return
	}
	if a.gridFullScreen {
		a.gridFullScreenView()
		a.renderLibraryDialogs()
		a.renderInfoDialogs()
		a.renderStaticDialogs()
		a.renderConfirm()
		a.renderToast()
		return
	}
	// 播放模式 keeps the picture and the local file's transport and drops
	// every other surface, so a film reads like a player window, not a wall.
	if a.bareMode {
		a.bareView()
		// The dialogs still paint here: 添加源 on a slot opens the import dialog,
		// and a layer that only draws the picture would swallow the click.
		a.renderLibraryDialogs()
		a.renderInfoDialogs()
		a.renderStaticDialogs()
		a.renderConfirm()
		a.renderToast()
		return
	}
	root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))
	root = root.Children(func() {
		a.menuBarView()
		a.workspaceView()
		// The window's own controls float over the top-right corner, above the
		// wall and the play list, each naming itself under the row.
		a.windowButtons()
	})
	// The whole window accepts a file drag; a drop on a cell is handled there.
	a.handleWindowFiles(root)
	a.renderLibraryDialogs()
	a.renderInfoDialogs()
	a.renderStaticDialogs()
	a.renderConfirm()
	a.renderToast()
}

// dividerGreen is the play list's resize line: WorkBuddy's mint green, which
// reads as a handle rather than a border.
var dividerGreen = s.Hex("#10b981")

// syncWindowButtons keeps the system window controls of the hidden title bar on
// the same side of light and dark as the drawn bar. Windows only; other
// platforms follow their own appearance, which is what this asks for anyway.
func (a *App) syncWindowButtons() {
	if a.win == nil {
		return
	}
	// The pin's state is authoritative: if the platform dropped TOPMOST (a
	// full-screen round trip, a hide/show), put it back before repainting.
	if a.win.IsAlwaysOnTop() != a.onTop {
		a.win.SetAlwaysOnTop(a.onTop)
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

// wallWithPanels lays out the play list beside the wall, resizable and clamped
// to 160..420. The events left for a window of their own, so the wall keeps
// every pixel the play list does not take.
func (a *App) wallWithPanels() {
	// A hidden play list leaves the wall the whole width; the top bar's
	// sidebar switch is always there to bring it back. While the slide runs the
	// panel is still drawn, at the width the window has grown by, so the wall
	// keeps the size it had.
	if !a.treeVisible && !a.treeAnimOn {
		a.playerWallColumn()
		return
	}
	total := func() float32 {
		if a.treeAnimOn {
			return a.treeAnimWidth
		}
		return clampPanelWidth(a.lib.width) + panelGripWidth
	}
	size := &a.lib.width
	if a.treeAnimOn {
		size = &a.treeAnimWidth
	}
	a.panelSplit(size, total, func() {
		a.libraryPanel()
	}, func() {
		a.playerWallColumn()
	})
}

// renderInfoDialogs draws the read-only 窗口属性 dialog; 流信息 lives in its own
// peer window now, so it no longer scrims the wall.
func (a *App) renderInfoDialogs() {
	if a.propsOpen {
		a.propsView()
	}
}

// panelSplit lays the play list beside the wall with a divider the pointer can
// find: a six-pixel grip that shows a green line while hovered, drags the
// panel's width, and saves it when the pointer lets go. total is the whole
// region the panel takes, grip included; during the play list's slide it shrinks
// to zero, so the grip folds away with the panel and the wall never changes size.
func (a *App) panelSplit(size *float32, total func() float32, first, second func()) {
	reversed := a.cfg.UI.TreeRight
	width := total()
	if width < 0 {
		width = 0
	}
	gripWidth := min(width, float32(panelGripWidth))
	paneWidth := width - gripWidth
	grip := func() {
		if gripWidth <= 0 {
			return
		}
		// The line rides the player's edge, so it sits on the side of the grip
		// that faces the wall.
		align := s.End
		if reversed {
			align = s.Start
		}
		side := ui.Column().Style(s.Width(gripWidth), s.Height(s.Fill), s.Align(align), s.Cursor(s.CursorResizeEW)).
			OnHover(func(in bool) {
				if a.panelHover != in {
					a.panelHover = in
					a.invalidateSoon()
				}
			}).OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					a.panelDragging = true
					a.panelDragX = ev.Window.X
					a.panelDragW = *size
					a.invalidate()
				}
			case ui.PointerMove:
				if a.panelDragging {
					dx := ev.Window.X - a.panelDragX
					if reversed {
						dx = -dx
					}
					*size = clampPanelWidth(a.panelDragW + dx)
					a.invalidate()
				}
			case ui.PointerRelease, ui.PointerCancel:
				if a.panelDragging {
					a.panelDragging = false
					a.savePrefs()
					a.invalidate()
				}
			}
		})
		// The line exists only under the pointer (or during a drag), so at rest
		// the play list and the wall are one surface. It is one pixel wide and
		// fades out at both ends, as WorkBuddy's divider does.
		if a.panelHover || a.panelDragging {
			side.Children(func() {
				ui.Column().Style(s.Width(1), s.Height(s.Fill)).IgnoreInput(true).Children(func() {
					// Short fades at the ends, solid in between: the line reads as
					// a divider, not a gradient.
					ui.Box().Style(s.Height(26), s.Width(s.Fill), ui.GradientFill(ui.LinearGradient{From: s.Transparent, To: dividerGreen, Angle: 180}))
					ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Background(dividerGreen))
					ui.Box().Style(s.Height(26), s.Width(s.Fill), ui.GradientFill(ui.LinearGradient{From: dividerGreen, To: s.Transparent, Angle: 180}))
				})
			})
		}
	}
	pane := func(body func()) {
		// TODO(mygo 1.0): .Width(paneWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(paneWidth), s.Height(s.Fill), s.Overflow(s.Clip)).Children(body)
	}
	ui.Row().Style(s.Height(s.Fill), s.Width(s.Fill)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if reversed {
			ui.Box().Style(s.Grow(1), s.Height(s.Fill)).Children(second)
			grip()
			pane(first)
			return
		}
		pane(first)
		grip()
		ui.Box().Style(s.Grow(1), s.Height(s.Fill)).Children(second)
	})
}

// playerWallColumn gives the grid every pixel the play list does not take. The
// control bar floats inside the page, so the column itself is one surface.
func (a *App) playerWallColumn() {
	ui.Box().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
		a.playerPageView()
	})
}

// renderToast is the bottom-center pill shown for 2.2 seconds. A destructive
// action keeps it longer and adds 撤销, which runs the undo and closes it.
func (a *App) renderToast() {
	c := ui.Current()
	if a.toastText == "" || time.Now().After(a.toastUntil) {
		a.toastFn = nil
		return
	}
	c.After(time.Until(a.toastUntil), func() { a.invalidate() })

	// The local transport occupies the strip along the bottom; the pill steps
	// above it so it never covers a control the operator may need.
	bottom := float32(40)
	if a.focusCell >= 0 || a.localTransportCell() >= 0 {
		bottom = 84
	}
	ui.Overlay(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(bottom), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Row().Style(s.Background(s.Palette.Inverse), s.Radius(999), s.Padding(9, 20), s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 16, Spread: 0, Color: s.RGBA(0, 0, 0, 0.25)}), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text(a.toastText).Style(s.FontSize(13), s.TextColor(s.Palette.InverseText))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.toastFn != nil {
					ui.ButtonBase().Style(s.Radius(999), s.Padding(2, 8), s.Cursor(s.CursorPointer)).
						OnClick(func() {
							fn := a.toastFn
							a.toastFn = nil
							a.toastText = ""
							a.toastUntil = time.Time{}
							if fn != nil {
								fn()
							}
							a.invalidate()
						}).Children(func() {
						ui.Text(T("common.undo")).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Hex("#7fe0a8")))
					})
				}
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
	// The play list starts folded away so the pictures own the whole window;
	// the top bar's sidebar switch is always there to bring it up.
	a.treeVisible = false
	// The inspectors open at the size their dialogs used, grown a little so the
	// split and the detail pane breathe as windows rather than as cards.
	a.manageW, a.manageH = 980, 700
	a.infoW, a.infoH = 820, 600
	a.carouselW, a.carouselH = 560, 640
	a.carouselOff = map[string]bool{}
	a.focusCell = -1
	a.menuOpen = -1
	a.rev = ui.NewSignal(0)
	a.cellDropOver = -1
	a.binds = map[any]any{}
	a.scrolls = map[string]*ui.ScrollState{}
	a.dialogSigs = map[string]*ui.Signal[bool]{}
	a.patrolLeft = a.patrolSeconds()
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

func (a *App) invalidate() {
	a.syncBinds()
	a.bump()
}

// bump advances the revision every window's view follows, rebuilding the tree.
func (a *App) bump() {
	if a.rev != nil {
		a.rev.Set(a.rev.Peek() + 1)
	}
}

// beginFrame is called at the top of every window's Dynamic view. It follows
// the revision signal and keeps one 16 ms timer running so the view rebuilds
// every frame, as the immediate-mode view did before mygo 1.0.
func (a *App) beginFrame() {
	if a.rev == nil {
		a.rev = ui.NewSignal(0)
	}
	a.rev.Get()
	if !a.tickScheduled {
		a.tickScheduled = true
		c := ui.Current()
		c.After(16*time.Millisecond, func() {
			a.tickScheduled = false
			a.syncBinds()
			a.bump()
		})
	}
}

// toast shows the bottom-center pill for 2.2 seconds.
func (a *App) toast(text string) {
	a.toastText = text
	a.toastUntil = time.Now().Add(2200 * time.Millisecond)
	a.toastFn = nil
	a.invalidate()
}

// toastUndo keeps the pill longer and offers 撤销, so a delete stays reversible
// without a second confirmation the operator did not ask for.
func (a *App) toastUndo(text string, undo func()) {
	a.toastText = text
	a.toastUntil = time.Now().Add(6 * time.Second)
	a.toastFn = undo
	a.invalidate()
}
