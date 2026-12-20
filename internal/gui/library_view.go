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
			a.searchInput(&st.keyword, T("library.search"), a.noteLibrarySearch)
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
		// The tree is a virtualized list and scrolls itself, so it fills the
		// panel directly rather than sitting inside a scroll view's column.
		ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Height(style.Fill), style.Padding(2, 6), style.Gap(1)).Children(func() {
			a.libraryTree()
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
			a.scrollView().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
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
			a.scrollView().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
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

type libNode struct {
	key   string
	group *data.MediaGroup
	src   *data.MediaSource
	kids  []libNode
}

func (a *App) libraryTree() {
	st := &a.lib
	if a.treeOpen == nil {
		keys := make([]string, 0, len(st.open))
		for id, on := range st.open {
			if on {
				keys = append(keys, "g:"+id)
			}
		}
		a.treeOpen = ui.NewSet(keys...)
	}
	// Keep the persisted open map in step with the tree's set.
	for _, g := range st.groups {
		st.open[g.ID] = a.treeOpen.PeekHas("g:" + g.ID)
	}
	nodes := make([]libNode, 0, len(st.groups))
	for _, g := range st.groups {
		g := g
		n := libNode{key: "g:" + g.ID, group: &g}
		for _, src := range st.members[g.ID] {
			src := src
			n.kids = append(n.kids, libNode{key: "s:" + src.ID, src: &src})
		}
		nodes = append(nodes, n)
	}
	// The pick wears one row even when the same source sits in several groups:
	// the first visible copy takes it. A row inside a collapsed branch never
	// claims the mark, or the one on screen would lose it to a hidden twin.
	marked := false
	tree := ui.Tree(nodes,
		func(n libNode) string { return n.key },
		func(n libNode) []libNode { return n.kids },
		func(n libNode, r ui.TreeRow) {
			if n.group != nil {
				g := *n.group
				attrs := []style.Attr{style.Width(style.Fill), style.Height(22), style.Padding(0, 6), style.Gap(6), style.Align(style.Center), style.Cursor(style.CursorPointer), style.Radius(4), style.Hover(style.Background(style.Palette.SurfaceHover))}
				if st.groupID == g.ID {
					attrs = append(attrs, style.Background(colors().wash))
				}
				el := ui.Row().Style(attrs...)
				el.Children(func() {
					ui.Text(groupLabel(g, st.counts[g.ID])).Style(style.FontSize(11.5), style.TextColor(style.Palette.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				})
				// One click browses a group; only a double click loads it onto the wall.
				a.rowPointer(el, n.key,
					func() { a.showLibraryGroup(g.ID) },
					func() { a.showLibraryGroup(g.ID); a.loadGroupToWall(g.ID) },
					nil)
				return
			}
			src := *n.src
			visible := r.Expanded() || true
			_ = visible
			attrs := []style.Attr{style.Width(style.Fill), style.Height(22), style.Padding(0, 6), style.Gap(6), style.Align(style.Center), style.Cursor(style.CursorPointer), style.Radius(4), style.Hover(style.Background(style.Palette.SurfaceHover))}
			if !marked && st.selected == src.ID {
				attrs = append(attrs, style.Background(style.Palette.Selection))
				marked = true
			}
			el := ui.Row().Style(attrs...)
			el.Children(func() {
				ui.Text(src.Name).Style(style.FontSize(11.5), style.TextColor(style.Palette.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			})
			el = el.DragFrom(func() any { return sourceDrag(src.ID) })
			sourceTip(el, src.Name, sourceAddress(src))
			a.rowPointer(el, n.key,
				func() {
					st.selected = src.ID
					st.rowSrc, st.rowCell, st.rowAt = src.ID, a.playerPage.active, time.Now()
					a.selectSourceCell(src.ID)
					a.invalidate()
				},
				func() { a.playSourceInCell(src.ID, -1) },
				func() {
					st.selected = src.ID
					st.menuFor = src.ID
					st.menuOpen = true
					a.invalidate()
				})
		}).Expanded(a.treeOpen).TrackScroll(a.scrollState("library.tree")).Style(style.Grow(1), style.Width(style.Fill))
	tree.Style(style.Grow(1), style.Width(style.Fill))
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
	attrs := []style.Attr{style.Width(style.Fill), style.Height(26), style.Padding(0, 7), style.Gap(5), style.Align(style.Center), style.Cursor(style.CursorPointer), style.Radius(6)}
	if st.groupID == g.ID {
		// The row says "selected" with a wash of the accent, not a block of it:
		// the label keeps the reading ink and the count takes the pigment, so a
		// colour look tints this corner without painting the panel.
		attrs = append(attrs, style.Background(colors().wash))
		ink, countInk = style.Palette.Text, style.Palette.Accent
	}
	row := ui.Row().Style(attrs...)
	el := row.Children(func() {
		ui.Text(groupName(g)).Style(style.FontSize(11.5), style.TextColor(ink), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
		ui.Textf("%d", st.counts[g.ID]).Style(style.FontSize(10.5), style.TextColor(countInk))
	})
	// One click browses a group; only a double click plays it onto the wall.
	a.rowPointer(el, "g:"+g.ID,
		func() { a.showLibraryGroup(g.ID) },
		func() { a.showLibraryGroup(g.ID); a.loadGroupToWall(g.ID) },
		func() {
			if !g.System {
				st.menuFor = "g:" + g.ID
				a.setPop(&st.menuOpen, true)
				a.invalidateNow()
			}
		})
	if st.menuOpen && st.menuFor == "g:"+g.ID {
		a.groupMenuAt(el, g)
	}
}

func (a *App) librarySourceRow(s data.MediaSource) {
	st := &a.lib

	p := colors()
	attrs := []style.Attr{style.Width(style.Fill), style.Height(23), style.Padding(0, 8), style.Gap(6), style.Align(style.Center), style.Cursor(style.CursorPointer), style.Radius(6), style.Hover(style.Background(p.wash))}
	if st.selected == s.ID {
		attrs = append(attrs, style.Background(style.Palette.SurfacePressed))
	}
	row := ui.Row().Style(attrs...)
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
	el = el.DragFrom(func() any { return sourceDrag(s.ID) })
	sourceTip(el, s.Name, sourceAddress(s))
	a.rowPointer(el, "s:"+s.ID,
		func() {
			// One click selects the row and the window showing it; the window it
			// starts from is remembered for the double click that may follow. The list
			// never scrolls itself here: the row is already under the pointer.
			st.selected = s.ID
			st.rowSrc, st.rowCell, st.rowAt = s.ID, a.playerPage.active, time.Now()
			a.selectSourceCell(s.ID)
			a.invalidate()
		},
		func() { a.playSourceInCell(s.ID, -1) },
		func() {
			st.selected = s.ID
			st.menuFor = s.ID
			a.setPop(&st.menuOpen, true)
			a.invalidateNow()
		})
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
	a.setPop(&a.lib.menuOpen, false)
	a.lib.menuFor = ""
}

func (a *App) sourceMenuAt(anchor ui.Element, s data.MediaSource) {
	st := &a.lib
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep st.menuOpen in a *ui.Signal and pass it
	ui.PopoverBase(anchor, a.boolSig(&st.menuOpen), popoverSurface(190, func() {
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
	ui.PopoverBase(anchor, a.boolSig(&st.menuOpen), popoverSurface(190, func() {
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
	attrs := []style.Attr{style.Grow(1), style.Height(23), style.Align(style.Center), style.Justify(style.Center), style.Radius(2), style.BorderWidth(1), style.BorderColor(style.Palette.Border)}
	if disabled {
		attrs = append(attrs, style.Opacity(0.4))
	} else {
		attrs = append(attrs, style.Cursor(style.CursorPointer), style.Hover(style.Background(style.Palette.SurfaceHover)))
	}
	e := ui.ButtonBase().Style(attrs...).Label(label).Tooltip(tip).Disabled(disabled)
	if !disabled {
		e = e.OnClick(fn)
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
