// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/data"
)

// ---- panel ----

func (a *App) libraryPanel() {
	st := &a.lib
	p := colors()
	a.flushLibrarySearch()
	sidedSurface(st.width, func() {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			ui.Row().Style(style.Height(30), style.Width(style.Fill), style.Padding(0, 6), style.Gap(6), style.Align(style.Center)).Children(func() {
				icon("grid", 13, p.ink)
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(T("library.playlist")).Style(style.FontSize(12), style.TextColor(p.ink))
				ui.Spacer()
				actionIcon("refresh", T("common.refresh"), actPlain, false, func() {
					a.reloadLibrary()
					a.toast(T("msg.libraryRefreshed"))
				})
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Padding(6, 6, 4, 6)).Children(func() {
			searchInput(&st.keyword, T("library.search"), a.noteLibrarySearch)
		})
		a.libraryList()
		a.libraryActions()
		a.libraryFoot()
	})
}

func (a *App) libraryList() {
	st := &a.lib

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.err != "" {
		ui.Row().Style(style.Padding(10, 12)).Children(func() {
			// TODO(mygo 1.0): .TextColor(colors().danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(st.err).Style(style.FontSize(12), style.TextColor(colors().danger))
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.mode == "tree" {
		ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
			ui.Column().Style(style.Padding(2, 6), style.Gap(1)).Children(func() {
				a.libraryTree()
			})
		})
		return
	}
	// The prototype's two columns: a 108px group strip, then the sources of the
	// chosen group under a small head naming it and counting them. The strip is
	// the same fill as the panel, and rows separate by their hover and selected
	// wells rather than by lines.
	ui.Row().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(108), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() {
			ui.Row().Style(style.Height(26), style.Width(style.Fill), style.Padding(0, 10), style.Align(style.Center)).Children(func() {
				ui.Text(T("library.group")).Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted))
			})
			ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
				ui.Column().Style(style.Padding(2, 0)).Children(func() {
					for _, g := range st.groups {
						a.libraryGroupRow(g)
					}
				})
			})
		})
		ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0)).Children(func() {
			name, count := T("library.all"), len(st.sources)
			if g := a.groupByID(st.groupID); g != nil {
				name = groupName(*g)
			}
			ui.Row().Style(style.Height(24), style.Width(style.Fill), style.Padding(0, 8), style.Gap(4), style.Align(style.Center)).Children(func() {
				ui.Text(name).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				ui.Textf(T("frag.countItems"), count).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted))
			})
			ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
				ui.Column().Style(style.Padding(2, 0)).Children(func() {
					if len(st.sources) == 0 {
						emptyState(T("library.emptyGroup"))
						return
					}
					for _, s := range st.sources {
						a.librarySourceRow(s)
					}
				})
			})
		})
	})
}

func (a *App) libraryTree() {
	st := &a.lib
	// The pick wears one row even when the same source sits in several groups:
	// the first visible copy takes it. A row inside a collapsed branch never
	// claims the mark, or the one on screen would lose it to a hidden twin.
	marked := false
	ui.Tree(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, g := range st.groups {
			g := g
			prevOpen := st.open[g.ID]
			open := prevOpen
			// TODO(mygo 1.0): ui.TreeItem takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.TreeItem is gone: ui.Tree(roots, key, children, row) makes the tree from data, and what is open is .Expanded(set), a *ui.Set of keys
			item := ui.TreeItem(groupLabel(g, st.counts[g.ID]), &open, func() {
				for _, s := range st.members[g.ID] {
					a.libraryTreeSource(s, prevOpen, &marked)
				}
			}).Style(style.Cursor(style.CursorPointer))
			// One click browses a group; only a double click loads it onto the wall.
			switch {
			case item.DoubleClicked():
				a.showLibraryGroup(g.ID)
				a.loadGroupToWall(g.ID)
			case item.Clicked():
				a.showLibraryGroup(g.ID)
			}
			if open != prevOpen {
				st.open[g.ID] = open
				a.savePrefs()
			}
		}
	})
}

func (a *App) libraryTreeSource(s data.MediaSource, visible bool, marked *bool) {
	st := &a.lib
	// TODO(mygo 1.0): ui.TreeItem is gone: ui.Tree(roots, key, children, row) makes the tree from data, and what is open is .Expanded(set), a *ui.Set of keys
	item := ui.TreeItem(s.Name, nil, nil).Style(style.Cursor(style.CursorPointer))
	if visible && !*marked && st.selected == s.ID {
		item = item.Background(style.Palette.Selection)
		*marked = true
	}
	item = item.Drag(sourceDrag(s.ID))
	switch {
	case item.DoubleClicked():
		a.playSourceInCell(s.ID, -1)
	case item.Clicked():
		// A leaf row selects on one click, like the pane rows; only the group
		// labels load a wall, so a click here never restarts a stream. The window
		// it starts from is remembered for the double click that may follow.
		st.selected = s.ID
		st.rowSrc, st.rowCell, st.rowAt = s.ID, a.playerPage.active, time.Now()
		a.selectSourceCell(s.ID)
		a.invalidate()
	}
	if item.RightClicked() {
		st.selected = s.ID
		st.menuFor = s.ID
		st.menuOpen = true
		a.invalidate()
	}
	sourceTip(item, s.Name, sourceAddress(s))
}

// groupName renders a group's display name. The two built-in groups are
// wording rather than data — the way 未配置 is — so they translate with the
// interface; a group the operator named does not.
func groupName(g data.MediaGroup) string {
	switch g.ID {
	case data.GroupAllID:
		return T("library.all")
	case data.GroupRecentID:
		return T("group.recent")
	}
	return g.Name
}

func groupLabel(g data.MediaGroup, count int64) string {
	return groupName(g) + "  " + strconv.FormatInt(count, 10)
}

func (a *App) libraryGroupRow(g data.MediaGroup) {
	st := &a.lib

	ink, countInk := style.Palette.TextMuted, style.Palette.TextMuted
	row := ui.Row().Style(style.Width(style.Fill), style.Height(26), style.Padding(0, 7), style.Gap(5), style.Align(style.Center), style.Cursor(style.CursorPointer), style.Radius(6))
	if st.groupID == g.ID {
		// The row says "selected" with a wash of the accent, not a block of it:
		// the label keeps the reading ink and the count takes the pigment, so a
		// colour look tints this corner without painting the panel.
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row, ink, countInk = row.Background(colors().wash), style.Palette.Text, style.Palette.Accent
	}
	el := row.Children(func() {
		ui.Text(groupName(g)).Style(style.FontSize(11.5), style.TextColor(ink), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
		ui.Textf("%d", st.counts[g.ID]).Style(style.FontSize(10.5), style.TextColor(countInk))
	})
	// One click browses a group; only a double click plays it onto the wall.
	switch {
	case el.DoubleClicked():
		a.showLibraryGroup(g.ID)
		a.loadGroupToWall(g.ID)
	case el.Clicked():
		a.showLibraryGroup(g.ID)
	}
	if !g.System && el.RightClicked() {
		st.menuFor = "g:" + g.ID
		st.menuOpen = true
		a.invalidate()
	}
	if st.menuOpen && st.menuFor == "g:"+g.ID {
		a.groupMenuAt(el, g)
	}
}

func (a *App) librarySourceRow(s data.MediaSource) {
	st := &a.lib

	p := colors()
	row := ui.Row().Style(style.Width(style.Fill), style.Height(23), style.Padding(0, 8), style.Gap(6), style.Align(style.Center), style.Cursor(style.CursorPointer), style.Radius(6))
	if st.selected == s.ID {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row = row.Background(style.Palette.SurfacePressed)
	}
	el := row.Children(func() {
		dot(p.dotOff, 6)
		ui.Text(s.Name).Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if label := addressLabel(sourceAddress(s)); label != "" {
			// The protocol tag is the first thing to lose when the two columns
			// squeeze the source list: it is a hint, and a clipped "HTTP-" is
			// worse than no hint at all. The row's tooltip still carries the
			// whole address.
			ui.Text(label).Style(style.FontSize(9.5), style.TextColor(style.Palette.TextMuted), style.MaxWidth(58), style.SingleLine(true))
		}
	})
	el = el.Drag(sourceDrag(s.ID))
	sourceTip(el, s.Name, sourceAddress(s))
	switch {
	case el.DoubleClicked():
		a.playSourceInCell(s.ID, -1)
	case el.Clicked():
		// One click selects the row and the window showing it; the window it
		// starts from is remembered for the double click that may follow. The list
		// never scrolls itself here: the row is already under the pointer.
		st.selected = s.ID
		st.rowSrc, st.rowCell, st.rowAt = s.ID, a.playerPage.active, time.Now()
		a.selectSourceCell(s.ID)
		a.invalidate()
	}
	if el.RightClicked() {
		st.selected = s.ID
		st.menuFor = s.ID
		st.menuOpen = true
		a.invalidate()
	}
	if st.menuOpen && st.menuFor == s.ID {
		a.sourceMenuAt(el, s)
	}
}

// ---- context menus ----

func (a *App) popoverItem(label string, danger bool, fn func()) {
	col := style.Palette.Text
	if danger {
		col = colors().danger
	}
	ui.ButtonBase().Style(style.Width(style.Fill), style.Padding(6, 10), style.Radius(6), style.Cursor(style.CursorPointer)).
		OnClick(fn).Children(func() {
		ui.Text(label).Style(style.FontSize(13), style.TextColor(col))
	})
}

func (a *App) closeMenu() {
	a.lib.menuOpen = false
	a.lib.menuFor = ""
}

func (a *App) sourceMenuAt(anchor ui.Element, s data.MediaSource) {
	st := &a.lib
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep st.menuOpen in a *ui.Signal and pass it
	ui.PopoverBase(anchor, &st.menuOpen, popoverSurface(190, func() {
		a.popoverItem(T("library.playToCurrent"), false, func() {
			a.closeMenu()
			a.playSourceInCell(s.ID, a.playerPage.active)
		})
		a.popoverItem(T("common.edit"), false, func() {
			a.closeMenu()
			a.openSourceEditor(s.ID)
		})
		a.popoverItem(T("common.delete"), true, func() {
			a.closeMenu()
			a.askDeleteSource(s.ID)
		})
		groups := a.customGroups()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(groups) > 0 {
			ui.Divider()
			ui.Text(T("library.moveToGroup")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Padding(4, 10))
			for _, g := range groups {
				g := g
				a.popoverItem(groupName(g), false, func() {
					a.closeMenu()
					if err := a.lib.lib.AppendToGroup(context.Background(), g.ID, s.ID); err != nil {
						a.toast(message(err))
						return
					}
					a.afterLibraryChange()
					a.toast(T("library.movedToPrefix") + groupName(g) + T("frag.rq"))
				})
			}
		}
	}))
	if !st.menuOpen {
		st.menuFor = ""
	}
}

func (a *App) groupMenuAt(anchor ui.Element, g data.MediaGroup) {
	st := &a.lib
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep st.menuOpen in a *ui.Signal and pass it
	ui.PopoverBase(anchor, &st.menuOpen, popoverSurface(190, func() {
		a.popoverItem(T("common.rename"), false, func() {
			a.closeMenu()
			a.openGroupEditor(g.ID, g.Name, false)
		})
		a.popoverItem(T("library.deleteGroup"), true, func() {
			a.closeMenu()
			a.askDeleteGroup(g.ID)
		})
	}))
	if !st.menuOpen {
		st.menuFor = ""
	}
}

// ---- bottom actions ----

func (a *App) libraryActions() {
	ui.Row().Style(style.Width(style.Fill), style.Padding(6, 8), style.Gap(4), style.Align(style.Center)).Children(func() {
		a.taIcon("plus", T("library.source"), T("library.newSource"), false, false, func() { a.openSourceEditor("") })
		a.taIcon("grid", T("library.manage"), T("library.manageTitle"), false, false, a.openManage)
		s := a.selectedSource()
		a.taIcon("edit", T("common.edit"), T("library.editSelected"), false, s == nil, func() {
			if s := a.selectedSource(); s != nil {
				a.openSourceEditor(s.ID)
			}
		})
		a.taIcon("trash", T("common.delete"), T("library.deleteSelected"), true, s == nil, func() {
			if s := a.selectedSource(); s != nil {
				a.askDeleteSource(s.ID)
			}
		})
	})
}

// taIcon is the play list's action row as icons: one equal-width hairline
// button per action, holding a 12px glyph. The label keeps the old wording for
// the tooltip and for screen readers.
func (a *App) taIcon(name, label, tip string, danger, disabled bool, fn func()) {
	ink := style.Palette.TextMuted
	e := ui.ButtonBase().Style(style.Grow(1), style.Height(23), style.Align(style.Center), style.Justify(style.Center), style.Radius(2), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
		Label(label).Tooltip(tip)
	if disabled {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		e = e.Disabled(true).Style(ui.LiveOpacity(0.4))
	} else {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		e = e.Cursor(style.CursorPointer).OnClick(fn)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if e.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			e = e.Background(style.Palette.SurfaceHover)
			if danger {
				ink = colors().danger
			} else {
				ink = style.Palette.Accent
			}
		}
	}
	e.Children(func() { icon(name, 12, ink) })
}

// libraryFoot counts what the panel lists: every source in the library.
func (a *App) libraryFoot() {
	st := &a.lib

	label := strconv.FormatInt(st.counts[data.GroupAllID], 10) + T("frag.sourcesSuffix")
	// The counter closes the panel at the same height and in the same fill as the
	// player's toolbar, so the window's foot reads as one band even though the
	// two columns are built apart.
	fill, hair := a.footChrome()
	// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Background(fill)).Children(func() {
		// TODO(mygo 1.0): .Background(hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(hair))
		ui.Row().Style(style.Height(36), style.Width(style.Fill), style.Padding(0, 10), style.Align(style.Center)).Children(func() {
			ui.Text(label).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted))
		})
	})
}
