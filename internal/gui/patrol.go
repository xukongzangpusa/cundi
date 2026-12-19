// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xukongzangpusa/cundi/internal/conf"
)

// patrolIntervals are the rotation pauses 轮播管理 offers, inside the config's
// 5..600 second bounds.
var patrolIntervals = []int{10, 20, 30, 60, 120, 300}

// setPatrolInterval stores the pause in the config document and applies it to the
// running countdown.
func (a *App) setPatrolInterval(sec int) {
	if sec < 5 || sec > 600 {
		return
	}
	a.cfg.UI.PatrolInterval = conf.Duration(time.Duration(sec) * time.Second)
	a.patrolLeft = a.patrolSeconds()
	a.patrolAt = time.Now()
	a.savePrefs()
	a.refreshMenu()
	a.toast(T("msg.carouselSetPrefix") + strconv.Itoa(sec) + T("frag.seconds"))
}

func (a *App) patrolLabel() string {
	if a.patrol {
		return T("menu.stopCarousel")
	}
	return T("menu.startCarousel")
}

// ---- patrol ----

// togglePatrol starts or stops the rotation. It only rotates while the wall is
// in the normal view, so a focused window or full screen never shuffles under
// the operator.
func (a *App) togglePatrol() {
	a.patrol = !a.patrol
	a.patrolLeft = a.patrolSeconds()
	a.patrolAt = time.Now()
	a.refreshMenu()
	a.invalidate()
	if a.patrol {
		a.toast(T("msg.carouselStarted"))
	} else {
		a.toast(T("msg.carouselStopped"))
	}
}

func (a *App) patrolSeconds() int {
	if d := a.cfg.UI.PatrolInterval.D(); d > 0 {
		return int(d / time.Second)
	}
	return 30
}

// tickPatrol advances the countdown and switches to the next group when it
// reaches zero. The countdown is shown in the toolbar while rotation is on.
// 播放模式 is a film filling the window, so rotation holds there too.
func (a *App) tickPatrol() {
	c := ui.Current()
	if !a.patrol || a.focusCell >= 0 || a.gridFullScreen || a.bareMode {
		return
	}
	if a.patrolLeft <= 0 {
		a.patrolLeft = a.patrolSeconds()
	}
	if a.patrolAt.IsZero() {
		a.patrolAt = time.Now().Add(time.Second)
	}
	now := time.Now()
	if !now.Before(a.patrolAt) {
		a.patrolLeft--
		a.patrolAt = now.Add(time.Second)
		if a.patrolLeft <= 0 {
			a.patrolNextGroup()
			a.patrolLeft = a.patrolSeconds()
		}
		a.invalidate()
	}
	// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
	c.After(time.Until(a.patrolAt))
}

// patrolNextGroup selects the next group in the order 轮播管理 keeps: the
// operator's arrangement first, any group added since appended in library order,
// groups switched off left out. It wraps around.
func (a *App) patrolNextGroup() {
	order := a.carouselOrderIDs()
	if len(order) == 0 {
		return
	}
	next := order[0]
	for i, id := range order {
		if id == a.lib.groupID && i+1 < len(order) {
			next = order[i+1]
			break
		}
	}
	a.selectLibraryGroup(next)
}

// carouselList is every group in 轮播管理's order: the stored IDs that still
// exist, then the groups created since, so a new group is never invisible to the
// manager.
func (a *App) carouselList() []string {
	exists := make(map[string]bool, len(a.lib.groups))
	for _, g := range a.lib.groups {
		exists[g.ID] = true
	}
	out := make([]string, 0, len(a.lib.groups))
	seen := make(map[string]bool, len(a.lib.groups))
	for _, id := range a.carouselOrder {
		if !exists[id] || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	for _, g := range a.lib.groups {
		if seen[g.ID] {
			continue
		}
		seen[g.ID] = true
		out = append(out, g.ID)
	}
	return out
}

// carouselOrderIDs is the rotation itself: carouselList without the groups the
// operator switched off.
func (a *App) carouselOrderIDs() []string {
	list := a.carouselList()
	out := make([]string, 0, len(list))
	for _, id := range list {
		if !a.carouselOff[id] {
			out = append(out, id)
		}
	}
	return out
}

// moveCarouselGroup swaps a group with its neighbour and stores the whole order,
// so the arrangement survives a restart and a new group still lands at the end.
func (a *App) moveCarouselGroup(id string, delta int) {
	list := a.carouselList()
	i := -1
	for k, v := range list {
		if v == id {
			i = k
			break
		}
	}
	j := i + delta
	if i < 0 || j < 0 || j >= len(list) {
		return
	}
	list[i], list[j] = list[j], list[i]
	a.carouselOrder = list
	a.savePrefs()
	a.invalidate()
}

// setCarouselIncluded switches one group in or out of the rotation.
func (a *App) setCarouselIncluded(id string, on bool) {
	if a.carouselOff == nil {
		a.carouselOff = map[string]bool{}
	}
	if on {
		delete(a.carouselOff, id)
	} else {
		a.carouselOff[id] = true
	}
	a.savePrefs()
	a.invalidate()
}

// carouselOffIDs is the stored switch-off set in a stable order, so the
// preference document does not churn on every save.
func (a *App) carouselOffIDs() []string {
	out := make([]string, 0, len(a.carouselOff))
	for id := range a.carouselOff {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// ---- 轮播管理 peer ----

// openCarousel shows the 轮播管理 window, a peer of the player like 分组管理:
// the wall keeps playing while the operator orders the groups.
func (a *App) openCarousel() {
	a.carouselOpen = true
	a.invalidate()
}

func (a *App) closeCarousel() {
	a.carouselOpen = false
	a.invalidate()
}

// syncCarouselWindow turns the open flag into a window show or hide on the main
// thread, once per transition, the way the inspectors do.
func (a *App) syncCarouselWindow() {
	if a.win == nil {
		return
	}
	if a.carouselOpen == a.carouselShown {
		return
	}
	a.carouselShown = a.carouselOpen
	if a.carouselShown {
		a.ensureCarouselWindow()
		a.carouselWin.SetTitle("Cundi · " + T("carousel.title"))
		a.carouselWin.Show()
		a.carouselWin.Focus()
	} else {
		a.rememberCarouselBounds()
		a.carouselWin.Hide()
	}
}

const (
	carouselMinWidth  = 460
	carouselMinHeight = 420
)

func (a *App) ensureCarouselWindow() {
	if a.carouselWin != nil && !a.carouselWin.IsDestroyed() {
		return
	}
	x, y := a.carouselX, a.carouselY
	if x == 0 && y == 0 {
		x, y = a.peerSeat(a.carouselW, a.carouselH, 108)
	}
	a.carouselWin = mygo.NewWindow(mygo.WindowOptions{
		Title:             "Cundi · " + T("carousel.title"),
		Width:             a.carouselW,
		Height:            a.carouselH,
		X:                 x,
		Y:                 y,
		MinWidth:          carouselMinWidth,
		MinHeight:         carouselMinHeight,
		TitleBarStyle:     mygo.TitleBarHidden,
		TitleBarHeight:    32,
		HideWindowButtons: true,
		BackgroundColor:   a.WindowBackground(),
		Content:           ui.View(a.carouselWindowView),
	})
	if err := a.carouselWin.SetIcon(AppIcon()); err != nil {
		a.log.Warn("set carousel window icon", "err", err)
	}
	a.carouselWin.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		a.closeCarousel()
	})
}

func (a *App) rememberCarouselBounds() {
	if a.carouselWin == nil || a.carouselWin.IsDestroyed() {
		return
	}
	r := a.carouselWin.Bounds()
	if r.Width <= 0 || r.Height <= 0 {
		return
	}
	a.carouselX, a.carouselY = r.X, r.Y
	a.carouselW = max(min(r.Width, 1600), carouselMinWidth)
	a.carouselH = max(min(r.Height, 1200), carouselMinHeight)
	a.savePrefs()
}

// carouselWindowView paints 轮播管理: the interval strip and start switch on top,
// then the groups in rotation order with their 参与 ticks and 上移/下移 controls.
func (a *App) carouselWindowView() {
	c := ui.Current()
	c.SetTheme(themeFor(a.effectiveMode()))
	c.SetZoom(a.zoomFactor())
	c.SetMenuPresentation(ui.PopoverMenus)
	// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
	c.OnShortcut(0, ui.KeyEscape, func() {
		// The custom-interval dialog is the top layer when it is up.
		if a.carouselIntervalOpen {
			a.closeCarouselInterval()
			return
		}
		a.closeCarousel()
	})

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		a.peerTitleBand("refresh", T("carousel.title"), T("carousel.subtitle"), a.closeCarousel)
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(12, 14), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(26), s.Align(s.Center)).Children(func() {
				ui.Text(T("menu.carouselInterval")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				ui.Spacer()
				dialogButton(a.patrolLabel(), a.togglePatrol)
			})
			// The presets and 自定义 sit on their own row: beside the switch they
			// would squeeze the label to one character per line in a narrow window.
			ui.Row().Style(s.Width(s.Fill), s.Height(24), s.Gap(6), s.Align(s.Center)).Children(func() {
				for _, sec := range patrolIntervals {
					a.carouselIntervalChip(sec)
				}
				a.carouselCustomChip()
				ui.Spacer()
			})
			ui.Text(T("carousel.hint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(2), s.Background(s.Palette.
				Background), s.Overflow(s.Clip)).Children(func() {
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.Column().Style(s.Padding(2, 2)).Children(func() {
						list := a.carouselList()
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if len(list) == 0 {
							ui.Row().Style(s.Width(s.Fill), s.Padding(18, 10), s.Justify(s.Center)).Children(func() {
								ui.Text(T("carousel.empty")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
							})
							return
						}
						for i, id := range list {
							a.carouselRow(id, i, len(list))
						}
					})
				})
			})
		})
	})
	if a.carouselIntervalOpen {
		a.carouselIntervalView()
	}
}

// carouselIntervalChip is one interval choice; the active one wears the accent
// the way the menu's tick does.
func (a *App) carouselIntervalChip(sec int) {
	active := a.patrolSeconds() == sec
	e := ui.ButtonBase().Style(s.Height(22), s.Padding(0, 8), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).OnClick(func() { a.setPatrolInterval(sec) })
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if active {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		e = e.Background(colors().wash)
	} else if e.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		e = e.Background(s.Palette.SurfaceHover)
	}
	ink := s.Palette.TextMuted
	if active {
		ink = s.Palette.Accent
	}
	e.Children(func() {
		ui.Text(strconv.Itoa(sec)+T("frag.seconds")).Style(s.FontSize(11), s.TextColor(ink))
	})
}

// carouselCustomChip opens the custom-interval dialog. When the stored pause is
// not one of the presets it carries the value itself, so the active choice is
// always visible.
func (a *App) carouselCustomChip() {
	active := true
	for _, sec := range patrolIntervals {
		if a.patrolSeconds() == sec {
			active = false
			break
		}
	}
	e := ui.ButtonBase().Style(s.Height(22), s.Padding(0, 8), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).OnClick(a.openCarouselInterval)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if active {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		e = e.Background(colors().wash)
	} else if e.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		e = e.Background(s.Palette.SurfaceHover)
	}
	ink := s.Palette.TextMuted
	label := T("menu.custom")
	if active {
		ink = s.Palette.Accent
		label = strconv.Itoa(a.patrolSeconds()) + T("frag.seconds")
	}
	e.Children(func() { ui.Text(label).Style(s.FontSize(11), s.TextColor(ink)) })
}

// openCarouselInterval asks for a rotation pause outside the presets.
func (a *App) openCarouselInterval() {
	a.carouselIntervalOpen = true
	a.carouselIntervalInput = strconv.Itoa(a.patrolSeconds())
	a.carouselIntervalErr = ""
	a.invalidate()
}

func (a *App) closeCarouselInterval() {
	a.carouselIntervalOpen = false
	a.invalidate()
}

// saveCarouselInterval stores the typed pause, inside the config's 5..600 second
// bounds; setPatrolInterval then applies it to the running countdown.
func (a *App) saveCarouselInterval() {
	n, err := strconv.Atoi(strings.TrimSpace(a.carouselIntervalInput))
	if err != nil || n < 5 || n > 600 {
		a.carouselIntervalErr = T("err.carouselRange")
		return
	}
	a.carouselIntervalOpen = false
	a.setPatrolInterval(n)
}

// carouselIntervalView is the custom pause dialog, painted inside 轮播管理 so it
// covers that window instead of the player beneath it.
func (a *App) carouselIntervalView() {
	bump := func(delta int) {
		n, err := strconv.Atoi(strings.TrimSpace(a.carouselIntervalInput))
		if err != nil {
			n = a.patrolSeconds()
		}
		n += delta
		if n < 5 {
			n = 5
		}
		if n > 600 {
			n = 600
		}
		a.carouselIntervalInput = strconv.Itoa(n)
		a.carouselIntervalErr = ""
		a.invalidate()
	}
	dialogCard(a.closeCarouselInterval, 300, func() {
		ui.Column().Children(func() {
			dialogHeader(T("menu.carouselInterval"), T("carousel.intervalHint"), 300, a.closeCarouselInterval)
			ui.Column().Style(s.Padding(18, 16), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Justify(s.Center), s.Align(s.Center), s.Gap(6)).Children(func() {
					nudge := func(label, tip string, delta int) {
						btn := ui.ButtonBase().Style(s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Cursor(s.CursorPointer)).Tooltip(tip)
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if btn.Hovered() {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							btn = btn.Background(s.Palette.SurfaceHover)
						}
						btn.OnClick(func() { bump(delta) }).Children(func() {
							ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						})
					}
					nudge("−", T("menu.decreaseSecond"), -1)
					field := ui.Box().Style(s.Width(76), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Radius(3), s.Background(s.Palette.
						Background))
					field.Children(func() {
						// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.carouselIntervalInput in a *ui.Signal and pass it
						input := ui.TextInputBase(&a.carouselIntervalInput).
							OnSubmit(a.saveCarouselInterval).Style(s.Width(s.Fill), s.Height(20), s.TextAlign(s.Center), s.FontSize(12))

						if input.Focused() {
							// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
							field.Border(1, s.Palette.Accent)
						} else {
							// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
							field.Border(1, s.Palette.Border)
						}
					})
					nudge("+", T("menu.increaseSecond"), 1)
					ui.Text(T("common.secondsUnit")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.carouselIntervalErr != "" {
					// TODO(mygo 1.0): .TextColor(colors().danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(a.carouselIntervalErr).Style(s.FontSize(11), s.TextColor(colors().danger))
				} else {
					ui.Text(T("carousel.intervalRange")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
			})
			dialogFooter(func() {
				dialogButton(T("common.cancel"), a.closeCarouselInterval)
				dialogPrimaryButton(T("common.apply"), a.saveCarouselInterval)
			})
		})
	})
}

func (a *App) carouselRow(id string, index, total int) {
	g := a.groupByID(id)
	if g == nil {
		return
	}
	row := ui.Row().Style(s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Gap(8), s.Align(s.Center))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row = row.Background(s.Palette.SurfaceHover)
	}
	row.Children(func() {
		on := !a.carouselOff[id]
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Checkbox(&on, "").Style(s.Cursor(s.CursorPointer)).Changed() {
			a.setCarouselIncluded(id, on)
		}
		ui.Textf("%d", index+1).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.Width(16))
		ui.Text(groupName(*g)).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
		ui.Textf("%d", a.lib.counts[id]).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
		a.gmIcon("up", T("carousel.moveUp"), false, index == 0, func() { a.moveCarouselGroup(id, -1) })
		a.gmIcon("down", T("carousel.moveDown"), false, index == total-1, func() { a.moveCarouselGroup(id, 1) })
	})
}
