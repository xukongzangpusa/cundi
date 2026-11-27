// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"github.com/egoist/mygo/ui"
)

// The menu bar is drawn by the view, as in the prototype: six menus whose
// drop-downs repaint with the appearance. The Windows native menu cannot follow
// the application theme, which is why the window hides its system title bar and
// the view paints both the 32px title bar and this 26px menu row.
//
// Bare-letter shortcuts are not menu accelerators: Windows would take them while
// the operator types in a field. They live in playerShortcuts, which steps aside
// whenever a field takes text; the chord shortcuts (Ctrl+I, Ctrl+L, F1) are
// registered there too.

// menuEntry is one row of a drop-down. heading paints a small caption, separator
// a hairline; neither reacts to the pointer. icon names a leading line icon, the
// way IINA 1.5 names each action; a row without one keeps the text alone.
type menuEntry struct {
	label     string
	shortcut  string
	icon      string
	checked   bool
	disabled  bool
	separator bool
	heading   bool
	onClick   func()
	// children makes the row a parent: its list opens beside it while the
	// pointer is on the row or that list.
	children []menuEntry
}

// menuGroup is one top-level menu and its rows, built fresh every frame so the
// ticks always match the wall.
type menuGroup struct {
	label string
	items []menuEntry
}

func (a *App) entry(label, shortcut string, checked, disabled bool, fn func()) menuEntry {
	return menuEntry{label: label, shortcut: shortcut, checked: checked, disabled: disabled, onClick: fn}
}

// entryIcon is entry with a leading icon, for the rows whose action is known
// before its label is read. iconOn brands an entry built the long way — one that
// keeps a tick or a disabled face — with the same leading icon.
func entryIcon(iconName, label, shortcut string, fn func()) menuEntry {
	return menuEntry{label: label, shortcut: shortcut, icon: iconName, onClick: fn}
}

func iconOn(e menuEntry, iconName string) menuEntry {
	e.icon = iconName
	return e
}

func heading(label string) menuEntry { return menuEntry{label: label, heading: true, disabled: true} }

func menuSep() menuEntry { return menuEntry{separator: true} }

// refreshMenu is kept as the state-change hook: the view rebuilds the menus from
// the current state each pass, so a repaint is all it takes.
func (a *App) refreshMenu() { a.invalidate() }

// menuBar is the six menus the prototype shows.
func (a *App) menuBar() []menuGroup {
	// A closed menu bar keeps no nested list either.
	if a.menuOpen < 0 {
		a.subMenuFor, a.subMenuOpen = "", false
	}
	return []menuGroup{
		{T("menu.media"), a.mediaEntries()},
		{T("menu.play"), a.playEntries()},
		{T("menu.view"), a.viewEntries()},
		{T("menu.appearance"), a.styleEntries()},
		{T("menu.language"), a.langEntries()},
		{T("menu.help"), a.helpEntries()},
	}
}

// ---- drawn menu bar ----

// menuBarView draws the 26px menu row and one drop-down anchored on the open
// menu. Clicking the same label closes it; switching labels moves the drop-down,
// because only the menu index is stored.
func (a *App) menuBarView(c *ui.Context) {
	t := c.Theme()
	groups := a.menuBar()
	// Every appearance opens the same way: the brand on its own strip with the
	// window buttons, the menus underneath on the canvas, then the wall. The
	// strips separate by tone alone — no rule between them; only the title strip
	// takes the frame colour a dressed look carries.
	markInk := t.Text
	bar := c.TitleBar()
	ui.Column(c).FillWidth().Background(t.Background).Children(func() {
		ui.Row(c).Height(26).FillWidth().Padding(0, bar.Right+8, 0, bar.Left+10).
			AlignItems(ui.Center).DragWindow().Background(a.titleFill(c)).
			Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					// The mark rides dimmed beside the name: present, not competing.
					ui.Icon(c, mark).Size(10.5, 15.5).TextColor(markInk).Opacity(0.9)
					ui.Text(c, "CundiPlayer").FontSize(11.5).FontWeight(600).TextColor(t.Text)
				})
				ui.Spacer(c).DragWindow()
			})
		ui.Row(c).Height(24).FillWidth().Padding(0, bar.Right+8, 0, bar.Left+10).
			Gap(2).AlignItems(ui.Center).Children(func() {
			for i, g := range groups {
				i, g := i, g
				active := a.menuOpen == i
				btn := ui.ButtonBase(c).Height(22).Padding(0, 10).Center().Radius(6).
					Cursor(ui.CursorPointer)
				// Hover and open wear the same quiet wash; the open menu adds one
				// accent underline instead of a heavier fill, so the top row never
				// raises its voice.
				if active || btn.Hovered() {
					btn = btn.Background(colors(c).wash)
				}
				labelInk := t.TextMuted
				if active || btn.Hovered() {
					labelInk = t.Text
				}
				btn = btn.OnClick(func() {
					if a.menuOpen == i {
						a.menuOpen = -1
					} else {
						a.menuOpen = i
					}
					a.invalidate()
				}).Children(func() {
					ui.Text(c, g.label).FontSize(12).TextColor(labelInk)
					if active {
						ui.Box(c).Absolute().Left(7).Right(7).Bottom(1).Height(1.5).
							Radius(1).Background(t.Accent.Alpha(0.8)).IgnoreInput(true)
					}
				})
				open := active
				ui.PopoverBase(c, btn, &open, popoverSurface(c, 190, func() {
					a.menuDrop(c, g.items)
				}))
				if !open && a.menuOpen == i {
					a.menuOpen = -1
				}
			}
			ui.Spacer(c).DragWindow()
		})
	})
}

// titleFill is the brand strip's face: the frame colour on the dressed looks,
// the panel surface elsewhere, as the prototype's --mbar resolves.
func (a *App) titleFill(c *ui.Context) ui.Color {
	if l := lookFor(a.effectiveMode()); l.bar != "" {
		return ui.Hex(l.bar)
	}
	return c.Theme().Surface
}

// tipChip names a control in the app's own glass: a dark rounded pill with a
// hairline and a soft shadow, the same family as the transport, instead of the
// theme's bare tooltip box. TooltipBase returns the tip rather than the anchor,
// so this hangs the tip on e and leaves the caller's element untouched.
func tipChip(c *ui.Context, anchor ui.Element, text string) {
	t := c.Theme()
	ui.TooltipBase(c, anchor, func(tip ui.Element) {
		tip.AttachTo(anchor, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, 5, 0)
		tip.Padding(4, 9).Radius(8).
			// The pill takes the skin's own panel instead of a fixed cold grey:
			// a blue-black chip over a red window reads as a piece of another app.
			Background(t.Surface.Alpha(0.97)).
			Border(1, t.Border).
			Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, 0.5))
		tip.Children(func() {
			ui.Text(c, text).FontSize(11).TextColor(t.Text).SingleLine()
		})
	})
}

// sourceTip names a source and shows its whole address under the pointer. A
// stream URL is often longer than any single line, so the chip wraps it over as
// many lines as it takes instead of clipping it: the operator reads the exact
// address before acting on the row, however long the token is.
func sourceTip(c *ui.Context, anchor ui.Element, name, addr string) {
	t := c.Theme()
	ui.TooltipBase(c, anchor, func(tip ui.Element) {
		tip.AttachTo(anchor, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, 5, 0)
		tip.MaxWidth(360).Padding(6, 10).Radius(8).
			Background(t.Surface.Alpha(0.97)).
			Border(1, t.Border).
			Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, 0.5))
		tip.Children(func() {
			ui.Column(c).Gap(2).MaxWidth(340).Children(func() {
				if name != "" {
					ui.Text(c, name).FontSize(11).FontWeight(600).TextColor(t.Text)
				}
				if addr != "" {
					ui.Text(c, addr).FontSize(11).TextColor(t.TextMuted).Wrap()
				}
			})
		})
	})
}

// windowButtons draws the window's own controls floating over the top right
// corner, the way IINA does: 总在最前端, 最小化, 最大化, 全屏 and 退出. The native
// buttons are hidden (HideWindowButtons), so these are the only ones and always
// match the appearance. Each names itself in the app's own chip under the row.
func (a *App) windowButtons(c *ui.Context) {
	t := c.Theme()
	radius := float32(6)
	top := float32(2)
	// The same quiet wash the menu rows wear, so every hover in the chrome reads
	// as one gesture.
	hover := colors(c).wash
	shell := ui.Box(c).Absolute().Right(8).Top(top)
	shell.Children(func() {
		ui.Row(c).Gap(2).Children(func() {
			btn := func(name, tip string, danger, lit bool, fn func()) ui.Element {
				e := ui.ButtonBase(c).Size(31, 22).Center().Radius(radius).
					Cursor(ui.CursorPointer)
				hovered := e.Hovered()
				if hovered {
					bg := hover
					if danger {
						// Windows' own close red, so the one destructive control
						// never takes the skin's accent — 朱漆 would otherwise
						// paint "close" in the same pigment as everything it marks
						// as chosen.
						bg = ui.Hex("#c42b1c")
					}
					e = e.Background(bg)
				}
				e = e.OnClick(fn).Children(func() {
					ink := t.TextMuted
					if lit || hovered {
						ink = t.Text
					}
					if hovered && danger {
						ink = ui.Hex("#ffffff")
					}
					icon(c, name, 13, ink)
				})
				if tip != "" {
					tipChip(c, e, tip)
				}
				return e
			}
			pinName := "pin"
			if a.onTop {
				pinName = "pinOn"
			}
			// A held pin states itself in the full ink, not the muted one.
			btn(pinName, T("menu.alwaysOnTop"), false, a.onTop, a.toggleOnTop)
			btn("winmin", T("win.minimize"), false, false, func() {
				if a.win != nil {
					a.win.Minimize()
				}
			})
			btn("winmax", T("win.maximize"), false, false, func() {
				if a.win != nil {
					a.win.ToggleMaximize()
				}
			})
			// 全屏 is the wall's own: it takes the OS window full screen and drops
			// the chrome, which is the view an operator watches from.
			btn("maximize", T("win.fullScreen"), false, false, a.toggleGridFullScreen)
			btn("close", T("common.close"), true, false, func() {
				if a.win != nil {
					a.win.Close()
				}
			})
		})
	})
}

// toggleOnTop pins the window above the others; the pin's chip names the switch.
func (a *App) toggleOnTop() {
	a.onTop = !a.onTop
	if a.win != nil {
		a.win.SetAlwaysOnTop(a.onTop)
	}
	a.invalidate()
}

// menuDrop is one drop-down panel: headings, hairlines and rows with a tick,
// label and shortcut. A row closes the menu before it runs its action.
func (a *App) menuDrop(c *ui.Context, items []menuEntry) {
	a.menuItems(c, items, true)
}

// menuItems draws the rows. manageSub is false for a nested list, whose own rows
// must not clear the parent row's open state.
func (a *App) menuItems(c *ui.Context, items []menuEntry, manageSub bool) {
	t := c.Theme()
	ui.Column(c).FillWidth().Children(func() {
		for _, it := range items {
			it := it
			switch {
			case it.separator:
				ui.Column(c).Padding(4, 6).Children(func() {
					ui.Box(c).Height(1).FillWidth().Background(t.Border)
				})
			case it.heading:
				ui.Text(c, it.label).FontSize(10.5).TextColor(t.TextMuted).Padding(4, 10, 5, 12)
			default:
				ink := t.Text
				parent := len(it.children) > 0
				// IINA's menu rows are rounded wells, not full-bleed bands.
				item := ui.ButtonBase(c).FillWidth().Height(26).Padding(0, 8).Radius(6)
				if item.Hovered() {
					item = item.Background(colors(c).wash)
					// Pointing at a parent row opens its list; pointing at any other
					// row closes it. The list itself is drawn by a nested menuItems,
					// which never touches this state.
					if manageSub {
						if parent && (a.subMenuFor != it.label || !a.subMenuOpen) {
							a.subMenuFor, a.subMenuOpen = it.label, true
							a.invalidate()
						} else if !parent && a.subMenuFor != "" {
							a.subMenuFor, a.subMenuOpen = "", false
							a.invalidate()
						}
					}
				}
				if it.disabled {
					ink = t.TextMuted
					item = item.Disabled(true).Opacity(0.55)
				} else if parent {
					item = item.Cursor(ui.CursorPointer).OnClick(func() {
						a.subMenuFor, a.subMenuOpen = it.label, true
						a.invalidate()
					})
				} else {
					fn := it.onClick
					item = item.Cursor(ui.CursorPointer).OnClick(func() {
						a.menuOpen = -1
						a.subMenuFor, a.subMenuOpen = "", false
						if fn != nil {
							fn()
						}
						a.invalidate()
					})
				}
				item.Children(func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						if it.checked {
							ui.Text(c, "✓").FontSize(12).TextColor(t.Accent).Width(12)
						} else {
							ui.Box(c).Width(12)
						}
						// The icon rides in its own slot when the row has one, the
						// way IINA 1.5 names each action; rows without an icon keep
						// the text alone, so the menu stays quiet.
						if it.icon != "" {
							icon(c, it.icon, 14, ink)
						}
						ui.Text(c, it.label).FontSize(12).TextColor(ink).Grow(1)
						if it.shortcut != "" {
							ui.Text(c, it.shortcut).FontSize(11).TextColor(t.TextMuted)
						}
						if parent {
							ui.Text(c, "▸").FontSize(10).TextColor(t.TextMuted)
						}
					})
				})
				if parent && a.subMenuFor == it.label && a.subMenuOpen {
					anchor := item
					ui.PopoverBase(c, anchor, &a.subMenuOpen, func(panel ui.Element) {
						popoverSurface(c, 150, func() { a.menuItems(c, it.children, false) })(panel)
						panel.AttachTo(anchor, ui.AnchorTopRight, ui.AnchorTopLeft).MarginStart(2)
					})
				}
			}
		}
	})
}
