// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/data"
)

// ---- panel ----

func (a *App) libraryPanel(c *ui.Context) {
	st := &a.lib
	p := colors(c)
	a.flushLibrarySearch(c)
	sidedSurface(c, st.width, func() {
		ui.Column(c).FillWidth().Children(func() {
			ui.Row(c).Height(30).FillWidth().Padding(0, 6).Gap(6).AlignItems(ui.Center).Children(func() {
				icon(c, "grid", 13, p.ink)
				ui.Text(c, T("library.playlist")).FontSize(12).TextColor(p.ink)
				ui.Spacer(c)
				actionIcon(c, "refresh", T("common.refresh"), actPlain, false, func() {
					a.reloadLibrary()
					a.toast(T("msg.libraryRefreshed"))
				})
			})
		})
		ui.Row(c).FillWidth().Padding(6, 6, 4, 6).Children(func() {
			searchInput(c, &st.keyword, T("library.search"), a.noteLibrarySearch)
		})
		a.libraryList(c)
		a.libraryActions(c)
		a.libraryFoot(c)
	})
}

func (a *App) libraryList(c *ui.Context) {
	st := &a.lib
	t := c.Theme()
	if st.err != "" {
		ui.Row(c).Padding(10, 12).Children(func() {
			ui.Text(c, st.err).FontSize(12).TextColor(colors(c).danger).Wrap()
		})
	}
	if st.mode == "tree" {
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).Padding(2, 6).Gap(1).Children(func() {
				a.libraryTree(c)
			})
		})
		return
	}
	// The prototype's two columns: a 108px group strip, then the sources of the
	// chosen group under a small head naming it and counting them. The strip is
	// the same fill as the panel, and rows separate by their hover and selected
	// wells rather than by lines.
	ui.Row(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).Width(108).FillHeight().Background(t.Background).Children(func() {
			ui.Row(c).Height(26).FillWidth().Padding(0, 10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, T("library.group")).FontSize(11).Bold().TextColor(t.TextMuted)
			})
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).Padding(2, 0).Children(func() {
					for _, g := range st.groups {
						a.libraryGroupRow(c, g)
					}
				})
			})
		})
		ui.Column(c).Grow(1).FillHeight().MinWidth(0).Children(func() {
			name, count := T("library.all"), len(st.sources)
			if g := a.groupByID(st.groupID); g != nil {
				name = groupName(*g)
			}
			ui.Row(c).Height(24).FillWidth().Padding(0, 8).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, name).FontSize(11).TextColor(t.TextMuted).
					Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
				ui.Textf(c, T("frag.countItems"), count).FontSize(10.5).TextColor(t.TextMuted)
			})
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).Padding(2, 0).Children(func() {
					if len(st.sources) == 0 {
						emptyState(c, T("library.emptyGroup"))
						return
					}
					for _, s := range st.sources {
						a.librarySourceRow(c, s)
					}
				})
			})
		})
	})
}

func (a *App) libraryTree(c *ui.Context) {
	st := &a.lib
	// The pick wears one row even when the same source sits in several groups:
	// the first visible copy takes it. A row inside a collapsed branch never
	// claims the mark, or the one on screen would lose it to a hidden twin.
	marked := false
	ui.Tree(c, func() {
		for _, g := range st.groups {
			g := g
			prevOpen := st.open[g.ID]
			open := prevOpen
			item := ui.TreeItem(c, groupLabel(g, st.counts[g.ID]), &open, func() {
				for _, s := range st.members[g.ID] {
					a.libraryTreeSource(c, s, prevOpen, &marked)
				}
			}).Cursor(ui.CursorPointer)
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

func (a *App) libraryTreeSource(c *ui.Context, s data.MediaSource, visible bool, marked *bool) {
	st := &a.lib
	item := ui.TreeItem(c, s.Name, nil, nil).Cursor(ui.CursorPointer)
	if visible && !*marked && st.selected == s.ID {
		item = item.Background(c.Theme().Selection)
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
	sourceTip(c, item, s.Name, sourceAddress(s))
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

func (a *App) libraryGroupRow(c *ui.Context, g data.MediaGroup) {
	st := &a.lib
	t := c.Theme()
	ink, countInk := t.TextMuted, t.TextMuted
	row := ui.Row(c).FillWidth().Height(26).Padding(0, 7).Gap(5).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Radius(6)
	if st.groupID == g.ID {
		// The row says "selected" with a wash of the accent, not a block of it:
		// the label keeps the reading ink and the count takes the pigment, so a
		// colour look tints this corner without painting the panel.
		row, ink, countInk = row.Background(colors(c).wash), t.Text, t.Accent
	}
	el := row.Children(func() {
		ui.Text(c, groupName(g)).FontSize(11.5).TextColor(ink).
			Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
		ui.Textf(c, "%d", st.counts[g.ID]).FontSize(10.5).TextColor(countInk)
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
		a.groupMenuAt(c, el, g)
	}
}

func (a *App) librarySourceRow(c *ui.Context, s data.MediaSource) {
	st := &a.lib
	t := c.Theme()
	p := colors(c)
	row := ui.Row(c).FillWidth().Height(23).Padding(0, 8).Gap(6).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Radius(6)
	if st.selected == s.ID {
		row = row.Background(t.SurfacePressed)
	}
	el := row.Children(func() {
		dot(c, p.dotOff, 6)
		ui.Text(c, s.Name).FontSize(12).TextColor(t.Text).
			Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
		if label := addressLabel(sourceAddress(s)); label != "" {
			// The protocol tag is the first thing to lose when the two columns
			// squeeze the source list: it is a hint, and a clipped "HTTP-" is
			// worse than no hint at all. The row's tooltip still carries the
			// whole address.
			ui.Text(c, label).FontSize(9.5).TextColor(t.TextMuted).
				MaxWidth(58).SingleLine().Ellipsis("")
		}
	})
	el = el.Drag(sourceDrag(s.ID))
	sourceTip(c, el, s.Name, sourceAddress(s))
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
		a.sourceMenuAt(c, el, s)
	}
}

// ---- context menus ----

func (a *App) popoverItem(c *ui.Context, label string, danger bool, fn func()) {
	t := c.Theme()
	col := t.Text
	if danger {
		col = colors(c).danger
	}
	ui.ButtonBase(c).FillWidth().Padding(6, 10).Radius(6).Cursor(ui.CursorPointer).
		OnClick(fn).Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(col)
	})
}

func (a *App) closeMenu() {
	a.lib.menuOpen = false
	a.lib.menuFor = ""
}

func (a *App) sourceMenuAt(c *ui.Context, anchor ui.Element, s data.MediaSource) {
	st := &a.lib
	ui.PopoverBase(c, anchor, &st.menuOpen, popoverSurface(c, 190, func() {
		a.popoverItem(c, T("library.playToCurrent"), false, func() {
			a.closeMenu()
			a.playSourceInCell(s.ID, a.playerPage.active)
		})
		a.popoverItem(c, T("common.edit"), false, func() {
			a.closeMenu()
			a.openSourceEditor(s.ID)
		})
		a.popoverItem(c, T("common.delete"), true, func() {
			a.closeMenu()
			a.askDeleteSource(s.ID)
		})
		groups := a.customGroups()
		if len(groups) > 0 {
			ui.Divider(c)
			ui.Text(c, T("library.moveToGroup")).FontSize(11).TextColor(c.Theme().TextMuted).Padding(4, 10)
			for _, g := range groups {
				g := g
				a.popoverItem(c, groupName(g), false, func() {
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

func (a *App) groupMenuAt(c *ui.Context, anchor ui.Element, g data.MediaGroup) {
	st := &a.lib
	ui.PopoverBase(c, anchor, &st.menuOpen, popoverSurface(c, 190, func() {
		a.popoverItem(c, T("common.rename"), false, func() {
			a.closeMenu()
			a.openGroupEditor(g.ID, g.Name, false)
		})
		a.popoverItem(c, T("library.deleteGroup"), true, func() {
			a.closeMenu()
			a.askDeleteGroup(g.ID)
		})
	}))
	if !st.menuOpen {
		st.menuFor = ""
	}
}

// ---- bottom actions ----

func (a *App) libraryActions(c *ui.Context) {
	ui.Row(c).FillWidth().Padding(6, 8).Gap(4).AlignItems(ui.Center).Children(func() {
		a.taIcon(c, "plus", T("library.source"), T("library.newSource"), false, false, func() { a.openSourceEditor("") })
		a.taIcon(c, "grid", T("library.manage"), T("library.manageTitle"), false, false, a.openManage)
		s := a.selectedSource()
		a.taIcon(c, "edit", T("common.edit"), T("library.editSelected"), false, s == nil, func() {
			if s := a.selectedSource(); s != nil {
				a.openSourceEditor(s.ID)
			}
		})
		a.taIcon(c, "trash", T("common.delete"), T("library.deleteSelected"), true, s == nil, func() {
			if s := a.selectedSource(); s != nil {
				a.askDeleteSource(s.ID)
			}
		})
	})
}

// taIcon is the play list's action row as icons: one equal-width hairline
// button per action, holding a 12px glyph. The label keeps the old wording for
// the tooltip and for screen readers.
func (a *App) taIcon(c *ui.Context, name, label, tip string, danger, disabled bool, fn func()) {
	t := c.Theme()
	ink := t.TextMuted
	e := ui.ButtonBase(c).Grow(1).Height(23).Center().Radius(2).Border(1, t.Border).
		Label(label).Tooltip(tip)
	if disabled {
		e = e.Disabled(true).Opacity(0.4)
	} else {
		e = e.Cursor(ui.CursorPointer).OnClick(fn)
		if e.Hovered() {
			e = e.Background(t.SurfaceHover)
			if danger {
				ink = colors(c).danger
			} else {
				ink = t.Accent
			}
		}
	}
	e.Children(func() { icon(c, name, 12, ink) })
}

// libraryFoot counts what the panel lists: every source in the library.
func (a *App) libraryFoot(c *ui.Context) {
	st := &a.lib
	t := c.Theme()
	label := strconv.FormatInt(st.counts[data.GroupAllID], 10) + T("frag.sourcesSuffix")
	// The counter closes the panel at the same height and in the same fill as the
	// player's toolbar, so the window's foot reads as one band even though the
	// two columns are built apart.
	fill, hair := a.footChrome(c)
	ui.Column(c).FillWidth().Background(fill).Children(func() {
		ui.Box(c).Height(1).FillWidth().Background(hair)
		ui.Row(c).Height(36).FillWidth().Padding(0, 10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(10.5).TextColor(t.TextMuted)
		})
	})
}
