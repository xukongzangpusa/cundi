// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"math"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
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

// menuGroup is one top-level menu and its rows.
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

// refreshMenu rebuilds the menu bar's drop-down contents from the current
// state: the ticks, labels and layout list are read when the drop-down builds.
func (a *App) refreshMenu() { a.touchMenu() }

// menuBarLabelIDs are the msgids of the six top-level menus, in bar order.
var menuBarLabelIDs = [6]string{
	"menu.media", "menu.play", "menu.view", "menu.appearance", "menu.language", "menu.help",
}

// menuBar is the six menus the prototype shows.
func (a *App) menuBar() []menuGroup {
	return []menuGroup{
		{T(menuBarLabelIDs[0]), a.mediaEntries()},
		{T(menuBarLabelIDs[1]), a.playEntries()},
		{T(menuBarLabelIDs[2]), a.viewEntries()},
		{T(menuBarLabelIDs[3]), a.styleEntries()},
		{T(menuBarLabelIDs[4]), a.langEntries()},
		{T(menuBarLabelIDs[5]), a.helpEntries()},
	}
}

// ---- drawn menu bar ----

// menuBarView draws the 26px menu row and one drop-down anchored on the open
// menu. The six buttons are made once; their labels, active face and the
// drop-down contents follow signals, so switching the language or opening a
// menu relabels them in place without replacing an anchor.
func (a *App) menuBarView() {
	c := ui.Current()
	// Every appearance opens the same way: the brand on its own strip with the
	// window buttons, the menus underneath on the canvas, then the wall. The
	// strips separate by tone alone — no rule between them; only the title strip
	// takes the frame colour a dressed look carries.
	markInk := s.Palette.Text
	bar := c.TitleBar().Peek()
	ui.Column().Style(s.Width(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(s.Height(26), s.Width(s.Fill), s.Padding(0, bar.Right+8, 0, bar.Left+10), s.Align(s.Center),
			s.Background(func() s.Color { return a.titleFill() })).DragWindow().
			Children(func() {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					// The mark rides dimmed beside the name: present, not competing.
					ui.Icon(mark).Style(s.Width(10.5), s.Height(15.5), s.TextColor(markInk), s.Opacity(0.9))
					ui.Text("CundiPlayer").Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(s.Palette.Text))
				})
				ui.Spacer().DragWindow()
			})
		ui.Row().Style(s.Height(24), s.Width(s.Fill), s.Padding(0, bar.Right+8, 0, bar.Left+10), s.Gap(2), s.Align(s.Center)).Children(func() {
			for i, id := range menuBarLabelIDs {
				i, id := i, id
				active := func() bool { return a.menuOpen.Get() == i && a.menuFlyoutActive() }
				btn := ui.ButtonBase().Style(
					s.Height(22), s.Padding(0, 10), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(colors().wash)),
					s.Dynamic(func() s.Attr {
						if active() {
							return s.Background(colors().wash)
						}
						return s.Attr{}
					}))
				btn = btn.OnClick(func() {
					if active() {
						// The same menu: close its flyout.
						a.closeMenuFlyout()
					} else {
						// Another menu or none: close what is open, open this one.
						a.openMenuBarFlyout(i, btn)
					}
				}).OnHover(func(in bool) {
					a.hoverMenuBarItem(i, btn, in)
				}).Children(func() {
					ui.Text(live(a.rev.menu, func() string { return T(id) })).Style(s.FontSize(12), s.Hover(s.TextColor(s.Palette.Text)),
						s.Dynamic(func() s.Attr {
							if active() {
								return s.TextColor(s.Palette.Text)
							}
							return s.TextColor(s.Palette.TextMuted)
						}))
					ui.Show(active, func() {
						ui.Box().Style(s.Position(s.Absolute), s.Left(7), s.Right(7), s.Bottom(1), s.Height(1.5), s.Radius(1), s.Background(s.Palette.
							Accent.Alpha(0.8))).IgnoreInput(true)
					})
				})
			}
			ui.Spacer().DragWindow()
		})
	})
}

// menuFlyoutActive reports whether the menu bar drop-down flyout is open.
func (a *App) menuFlyoutActive() bool {
	return a.menuFlyout != nil && !a.menuFlyout.IsDestroyed()
}

// flyoutAnchor converts an element's Bounds into the window DIPs a flyout's
// Anchor is placed in. Bounds reports content DIPs under SetZoom (z of them to
// a window DIP), whereas PlaceFlyout places the popup window against the
// parent's unzoomed client area. Passing Bounds straight through drops the
// flyout too high whenever interface scale is above 100%, covering the bottom
// of the very menu button it belongs to. Each edge is rounded after scaling so
// the far edge stays exact and never rounds the flyout back over the anchor.
func flyoutAnchor(b ui.Rect, zoom float32) mygo.Rectangle {
	if zoom <= 0 {
		zoom = 1
	}
	x := int(math.Round(float64(b.X * zoom)))
	y := int(math.Round(float64(b.Y * zoom)))
	right := int(math.Round(float64((b.X + b.W) * zoom)))
	bottom := int(math.Round(float64((b.Y + b.H) * zoom)))
	return mygo.Rectangle{X: x, Y: y, Width: right - x, Height: bottom - y}
}

// openMenuBarFlyout switches the bar to menu i: closes whatever drop-down is
// open and opens i's under its button.
func (a *App) openMenuBarFlyout(i int, anchor ui.Element) {
	a.closeMenuFlyout()
	a.menuOpen.Set(i)
	a.openMenuFlyout(i, anchor)
}

// hoverMenuBarItem moves an already-open drop-down to another top-level menu
// as the pointer reaches that button, without opening menus on a cold hover.
func (a *App) hoverMenuBarItem(i int, anchor ui.Element, in bool) {
	if !shouldSwitchMenuOnHover(in, a.menuFlyoutActive(), a.menuOpen.Peek(), i) {
		return
	}
	a.openMenuBarFlyout(i, anchor)
}

func shouldSwitchMenuOnHover(in, flyoutOpen bool, openMenu, hoverMenu int) bool {
	return in && flyoutOpen && openMenu != hoverMenu
}

// openMenuFlyout creates the drop-down flyout for the menu at index i, anchored
// on the menu button. The flyout is a window of its own, so it extends beyond
// the main window's edges and the work area decides where it goes, as a menu
// does. FitContent sizes it to its contents; Focusable takes the keyboard and
// closes on a press outside or Escape, as a menu does.
func (a *App) openMenuFlyout(i int, anchor ui.Element) {
	if a.win == nil {
		return
	}
	flyout := mygo.NewFlyout(mygo.FlyoutOptions{
		Parent:     a.win,
		Anchor:     flyoutAnchor(anchor.Bounds(), a.zoomFactor()),
		Placement:  mygo.PlacementBottomStart,
		Gap:        2,
		FitContent: true,
		Focusable:  true,
		Shadow:     true,
		Content:    ui.View(func() { a.menuFlyoutView(i) }),
	})
	a.menuFlyout = flyout
	flyout.OnClosed(func() {
		if a.menuFlyout != flyout {
			return
		}
		a.menuFlyout = nil
		a.menuOpen.Set(-1)
		// The sub-menu flyout is owned by this one and closes with it.
		a.subMenuFlyout = nil
		a.subMenuOpen.Set(false)
		a.subMenuFor.Set("")
	})
}

// closeMenuFlyout closes the open drop-down flyout, if any.
func (a *App) closeMenuFlyout() {
	if a.menuFlyoutActive() {
		a.menuFlyout.Close()
	}
	a.menuOpen.Set(-1)
}

// menuFlyoutView paints the drop-down's contents in the flyout's own window:
// the same surface, hairline and shadow as the popover it replaces, so the
// appearance carries over. The contents follow the menu revision: ticks and
// labels rebuild in place as state changes.
func (a *App) menuFlyoutView(i int) {
	c := ui.Current()
	c.SetTheme(themeFor(a.effectiveMode()))
	c.SetZoom(a.zoomFactor())
	c.SetMenuPresentation(ui.PopoverMenus)
	c.Root().Style(s.Background(s.Transparent))
	popoverSurface(190, func() {
		ui.DynamicOn(a.rev.menu.Get, func(int) {
			a.menuDrop(a.menuBar()[i].items)
		})
	})(ui.Column().Style(s.Width(s.Fill)))
}

// openSubMenuFlyout creates the sub-menu flyout beside the parent row, owned by
// the menu bar drop-down flyout so it closes with it. A sub-menu of the wall
// cell's context menu, which is drawn in the window rather than in a flyout,
// belongs to the main window instead. FitContent sizes it to its contents.
func (a *App) openSubMenuFlyout(parentItem ui.Element, children []menuEntry) {
	owner := a.menuFlyout
	if !a.menuFlyoutActive() {
		if a.playerPage.cellMenuFor < 0 || a.win == nil {
			return
		}
		owner = a.win
	}
	if a.subMenuFlyout != nil && !a.subMenuFlyout.IsDestroyed() {
		a.subMenuFlyout.Close()
	}
	a.subMenuFlyout = mygo.NewFlyout(mygo.FlyoutOptions{
		Parent:     owner,
		Anchor:     flyoutAnchor(parentItem.Bounds(), a.zoomFactor()),
		Placement:  mygo.PlacementRightStart,
		Gap:        2,
		FitContent: true,
		Shadow:     true,
		Content:    ui.View(func() { a.subMenuFlyoutView(children) }),
	})
	a.subMenuFlyout.OnClosed(func() {
		a.subMenuFlyout = nil
		a.subMenuOpen.Set(false)
		a.subMenuFor.Set("")
	})
}

// closeSubMenuFlyout closes the open sub-menu flyout, if any.
func (a *App) closeSubMenuFlyout() {
	if a.subMenuFlyout != nil && !a.subMenuFlyout.IsDestroyed() {
		a.subMenuFlyout.Close()
	}
	a.subMenuOpen.Set(false)
	a.subMenuFor.Set("")
}

// subMenuFlyoutView paints the sub-menu's contents in its own window, the same
// surface as the parent drop-down.
func (a *App) subMenuFlyoutView(children []menuEntry) {
	c := ui.Current()
	c.SetTheme(themeFor(a.effectiveMode()))
	c.SetZoom(a.zoomFactor())
	c.SetMenuPresentation(ui.PopoverMenus)
	c.Root().Style(s.Background(s.Transparent))
	popoverSurface(150, func() {
		a.menuItems(children, false)
	})(ui.Column().Style(s.Width(s.Fill)))
}

// titleFill is the brand strip's face: the frame colour on the dressed looks,
// the panel surface elsewhere, as the prototype's --mbar resolves.
func (a *App) titleFill() s.Color {
	if l := lookFor(a.effectiveMode()); l.bar != "" {
		return s.Hex(l.bar)
	}
	return s.Palette.Surface
}

// tipChip names a control in the app's own glass: a dark rounded pill with a
// hairline and a soft shadow, the same family as the transport, instead of the
// theme's bare tooltip box. TooltipBase returns the tip rather than the anchor,
// so this hangs the tip on e and leaves the caller's element untouched.
func tipChip(anchor ui.Element, text string) {
	ui.TooltipBase(anchor, text, func(tip ui.Element) {
		tip.Style(s.Padding(4, 9), s.Radius(8),
			// The pill takes the skin's own panel instead of a fixed cold grey:
			// a blue-black chip over a red window reads as a piece of another app.
			s.Background(s.Palette.Surface.Alpha(0.97)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: s.RGBA(0, 0, 0, 0.5)}))
		tip.Children(func() {
			ui.Text(text).Style(s.FontSize(11), s.TextColor(s.Palette.Text), s.SingleLine(true))
		})
	})
}

// sourceTip names a source and shows its whole address under the pointer. A
// stream URL is often longer than any single line, so the chip wraps it over as
// many lines as it takes instead of clipping it: the operator reads the exact
// address before acting on the row, however long the token is.
func sourceTip(anchor ui.Element, name, addr string) {
	label := name
	if label == "" {
		label = addr
	}
	ui.TooltipBase(anchor, label, func(tip ui.Element) {
		tip.Style(s.MaxWidth(360), s.Padding(6, 10), s.Radius(8),
			s.Background(s.Palette.Surface.Alpha(0.97)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: s.RGBA(0, 0, 0, 0.5)}))
		tip.Children(func() {
			ui.Column().Style(s.Gap(2), s.MaxWidth(340)).Children(func() {
				if name != "" {
					ui.Text(name).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(s.Palette.Text))
				}
				if addr != "" {
					ui.Text(addr).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
			})
		})
	})
}

// windowButtons draws the window's own controls floating over the top right
// corner, the way IINA does: 总在最前端, 最小化, 最大化, 全屏 and 退出. The native
// buttons are hidden (HideWindowButtons), so these are the only ones and always
// match the appearance. Each names itself in the app's own chip under the row.
func (a *App) windowButtons() {
	radius := float32(6)
	top := float32(2)
	// The same quiet wash the menu rows wear, so every hover in the chrome reads
	// as one gesture.
	hover := colors().wash
	shell := ui.Box().Style(s.Position(s.Absolute), s.Right(8), s.Top(top))
	shell.Children(func() {
		ui.Row().Style(s.Gap(2)).Children(func() {
			btn := func(name, tip string, danger bool, fn func()) ui.Element {
				bg := hover
				if danger {
					// Windows' own close red, so the one destructive control
					// never takes the skin's accent.
					bg = s.Hex("#c42b1c")
				}
				e := ui.ButtonBase().Style(s.Width(31), s.Height(22), s.Align(s.Center), s.Justify(s.Center), s.Radius(radius), s.Cursor(s.CursorPointer), s.Hover(s.Background(bg)))
				e = e.OnClick(fn).Children(func() {
					icon(name, 13, s.Palette.TextMuted)
				})
				if tip != "" {
					tipChip(e, tip)
				}
				return e
			}
			// The pin flips its glyph and its ink with 总在最前端, so the held
			// state reads at a glance without a rebuild.
			pin := ui.ButtonBase().Style(s.Width(31), s.Height(22), s.Align(s.Center), s.Justify(s.Center), s.Radius(radius), s.Cursor(s.CursorPointer), s.Hover(s.Background(hover))).
				OnClick(a.toggleOnTop)
			pin.Children(func() {
				ui.Show(func() bool { return a.onTop.Get() }, func() {
					icon("pinOn", 13, s.Palette.Text)
				}, func() {
					icon("pin", 13, s.Palette.TextMuted)
				})
			})
			tipChip(pin, T("menu.alwaysOnTop"))
			btn("winmin", T("win.minimize"), false, func() {
				if a.win != nil {
					a.win.Minimize()
				}
			})
			btn("winmax", T("win.maximize"), false, func() {
				if a.win != nil {
					a.win.ToggleMaximize()
				}
			})
			// 全屏 is the wall's own: it takes the OS window full screen and drops
			// the chrome, which is the view an operator watches from.
			btn("maximize", T("win.fullScreen"), false, a.toggleGridFullScreen)
			btn("close", T("common.close"), true, func() {
				if a.win != nil {
					a.win.Close()
				}
			})
		})
	})
}

// toggleOnTop pins the window above the others; the pin's chip names the switch.
func (a *App) toggleOnTop() {
	on := !a.onTop.Peek()
	a.onTop.Set(on)
	if a.win != nil {
		a.win.SetAlwaysOnTop(on)
	}
}

// menuDrop is one drop-down panel: headings, hairlines and rows with a tick,
// label and shortcut. A row closes the menu before it runs its action.
func (a *App) menuDrop(items []menuEntry) {
	a.menuItems(items, true)
}

// menuItems draws the rows. manageSub is false for a nested list, whose own rows
// must not clear the parent row's open state.
func (a *App) menuItems(items []menuEntry, manageSub bool) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		for _, it := range items {
			it := it
			switch {
			case it.separator:
				ui.Column().Style(s.Padding(4, 6)).Children(func() {
					ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(s.Palette.Border))
				})
			case it.heading:
				ui.Text(it.label).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.Padding(4, 10, 5, 12))
			default:
				ink := s.Palette.Text
				parent := len(it.children) > 0
				// IINA's menu rows are rounded wells, not full-bleed bands.
				attrs := []s.Attr{s.Width(s.Fill), s.Height(26), s.Padding(0, 8), s.Radius(6), s.Hover(s.Background(colors().wash))}
				if it.disabled {
					ink = s.Palette.TextMuted
					attrs = append(attrs, s.Opacity(0.55))
				} else {
					attrs = append(attrs, s.Cursor(s.CursorPointer))
				}
				item := ui.ButtonBase().Style(attrs...).Disabled(it.disabled)
				item = item.OnHover(func(in bool) {
					// Pointing at a parent row opens its list; pointing at any other
					// row closes it. The list is a flyout of its own, owned by the
					// drop-down, which closes it as it closes.
					if !in || !manageSub || it.disabled {
						return
					}
					if parent && (a.subMenuFor.Peek() != it.label || !a.subMenuOpen.Peek()) {
						a.subMenuFor.Set(it.label)
						a.subMenuOpen.Set(true)
						a.openSubMenuFlyout(item, it.children)
					} else if !parent && a.subMenuFor.Peek() != "" {
						a.subMenuFor.Set("")
						a.subMenuOpen.Set(false)
						a.closeSubMenuFlyout()
					}
				})
				if !it.disabled {
					if parent {
						item = item.OnClick(func() {
							a.subMenuFor.Set(it.label)
							a.subMenuOpen.Set(true)
						})
					} else {
						fn := it.onClick
						item = item.OnClick(func() {
							a.closeMenuFlyout()
							if fn != nil {
								fn()
							}
						})
					}
				}
				item.Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						if it.checked {
							ui.Text("✓").Style(s.FontSize(12), s.TextColor(s.Palette.Accent), s.Width(12))
						} else {
							ui.Box().Style(s.Width(12))
						}
						// The icon rides in its own slot when the row has one, the
						// way IINA 1.5 names each action; rows without an icon keep
						// the text alone, so the menu stays quiet.
						if it.icon != "" {
							icon(it.icon, 14, ink)
						}
						ui.Text(it.label).Style(s.FontSize(12), s.TextColor(ink), s.Grow(1))
						if it.shortcut != "" {
							ui.Text(it.shortcut).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						}
						if parent {
							ui.Text("▸").Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
						}
					})
				})
			}
		}
	})
}
