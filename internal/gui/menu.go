// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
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
func (a *App) menuBarView() {
	c := ui.Current()
	groups := a.menuBar()
	// Every appearance opens the same way: the brand on its own strip with the
	// window buttons, the menus underneath on the canvas, then the wall. The
	// strips separate by tone alone — no rule between them; only the title strip
	// takes the frame colour a dressed look carries.
	markInk := s.Palette.Text
	bar := c.TitleBar().Peek()
	ui.Column().Style(s.Width(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		// TODO(mygo 1.0): .Padding(bar.Right + 8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(a.titleFill()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Height(26), s.Width(s.Fill), s.Padding(0, bar.Right+8, 0, bar.Left+10), s.Align(s.Center), s.Background(a.titleFill())).DragWindow().
			Children(func() {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					// The mark rides dimmed beside the name: present, not competing.
					ui.Icon(mark).Style(s.Width(10.5), s.Height(15.5), s.TextColor(markInk), s.Opacity(0.9))
					ui.Text("CundiPlayer").Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(s.Palette.Text))
				})
				ui.Spacer().DragWindow()
			})
		// TODO(mygo 1.0): .Padding(bar.Right + 8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Height(24), s.Width(s.Fill), s.Padding(0, bar.Right+8, 0, bar.Left+10), s.Gap(2), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, g := range groups {
				i, g := i, g
				active := a.menuOpen == i
				open := a.menuPopSig(i)
				if active && !open.Peek() {
					// The popover was dismissed by a press outside or Escape.
					a.menuOpen = -1
					active = false
				}
				attrs := []s.Attr{s.Height(22), s.Padding(0, 10), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(colors().wash))}
				if active {
					attrs = append(attrs, s.Background(colors().wash))
				}
				labelInk := s.Palette.TextMuted
				if active {
					labelInk = s.Palette.Text
				}
				btn := ui.ButtonBase().Style(attrs...)
				btn = btn.OnClick(func() {
					if a.menuOpen == i {
						a.menuOpen = -1
						open.Set(false)
					} else {
						for j, sig := range a.menuSigs {
							if j != i {
								sig.Set(false)
							}
						}
						a.menuOpen = i
						open.Set(true)
					}
					a.invalidate()
				}).Children(func() {
					ui.Text(g.label).Style(s.FontSize(12), s.TextColor(labelInk), s.Hover(s.TextColor(s.Palette.Text)))
					if active {
						ui.Box().Style(s.Position(s.Absolute), s.Left(7), s.Right(7), s.Bottom(1), s.Height(1.5), s.Radius(1), s.Background(s.Palette.
							Accent.Alpha(0.8))).IgnoreInput(true)
					}
				})
				ui.PopoverBase(btn, open, popoverSurface(190, func() {
					a.menuDrop(g.items)
				}))
			}
			ui.Spacer().DragWindow()
		})
	})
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
			btn := func(name, tip string, danger, lit bool, fn func()) ui.Element {
				bg := hover
				if danger {
					// Windows' own close red, so the one destructive control
					// never takes the skin's accent — 朱漆 would otherwise
					// paint "close" in the same pigment as everything it marks
					// as chosen.
					bg = s.Hex("#c42b1c")
				}
				e := ui.ButtonBase().Style(s.Width(31), s.Height(22), s.Align(s.Center), s.Justify(s.Center), s.Radius(radius), s.Cursor(s.CursorPointer), s.Hover(s.Background(bg)))
				e = e.OnClick(fn).Children(func() {
					ink := s.Palette.TextMuted
					if lit {
						ink = s.Palette.Text
					}
					icon(name, 13, ink)
				})
				if tip != "" {
					tipChip(e, tip)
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
					// row closes it. The list itself is drawn by a nested menuItems,
					// which never touches this state.
					if !in || !manageSub || it.disabled {
						return
					}
					if parent && (a.subMenuFor != it.label || !a.subMenuOpen) {
						a.subMenuFor, a.subMenuOpen = it.label, true
						a.invalidateSoon()
					} else if !parent && a.subMenuFor != "" {
						a.subMenuFor, a.subMenuOpen = "", false
						a.invalidateSoon()
					}
				})
				if !it.disabled {
					if parent {
						item = item.OnClick(func() {
							a.subMenuFor, a.subMenuOpen = it.label, true
							a.invalidate()
						})
					} else {
						fn := it.onClick
						item = item.OnClick(func() {
							a.menuOpen = -1
							for _, sig := range a.menuSigs {
								sig.Set(false)
							}
							a.subMenuFor, a.subMenuOpen = "", false
							if fn != nil {
								fn()
							}
							a.invalidate()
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
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if parent && a.subMenuFor == it.label && a.subMenuOpen {
					ui.PopoverBase(item, a.boolSig(&a.subMenuOpen), func(panel ui.Element) {
						popoverSurface(150, func() { a.menuItems(it.children, false) })(panel)
						panel.Style(s.MarginStart(2))
					}, ui.Placement{Side: ui.SideRight, Align: s.Start, Offset: 2})
				}
			}
		}
	})
}
