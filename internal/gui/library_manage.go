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

// ---- management window ----

func (a *App) openManage() {
	st := &a.lib
	st.manageOpen = true
	st.manageGroup = ""
	st.managePage = 0
	st.manageKeyword = ""
	st.manageRenaming = ""
	a.reloadManage()
	a.invalidate()
}

func (a *App) closeManage() {
	st := &a.lib
	// The peer's editors and confirmations live in this window; leaving must not
	// leave them behind for the next open.
	if st.confirmOpen && st.confirmOnPeer {
		a.closeConfirm()
	}
	if st.groupOpen && st.groupOnPeer {
		a.closeGroupEditor()
	}
	if st.editorOpen && st.editorOnPeer {
		a.closeSourceEditor()
	}
	if st.manageTransferID != "" {
		a.closeManageTransfer()
	}
	st.manageOpen = false
	st.manageRenaming = ""
	st.manageRename = ""
	st.manageSearchAt = time.Time{}
	a.invalidate()
}

func (a *App) noteManageSearch() {
	a.lib.manageSearchAt = time.Now().Add(250 * time.Millisecond)
	a.invalidate()
}

func (a *App) flushManageSearch() {
	c := ui.Current()
	st := &a.lib
	if st.manageSearchAt.IsZero() {
		return
	}
	if d := time.Until(st.manageSearchAt); d > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(d)
		return
	}
	st.manageSearchAt = time.Time{}
	st.managePage = 0
	a.reloadManage()
}

// reloadManage pages the right pane. The total drives the pager, so a page past
// the end after a delete falls back to the last one that exists.
func (a *App) reloadManage() {
	st := &a.lib
	if st.lib == nil || !st.manageOpen {
		return
	}
	ctx := context.Background()
	// A reload rebuilds the rows, so a dialog pointing at one of them would not
	// find its row again.
	st.manageTransferID = ""
	st.manageTransferGroup = ""
	query := data.SourceQuery{GroupID: st.manageGroup, Keyword: st.manageKeyword}
	total, err := st.lib.CountSources(ctx, query)
	if err != nil {
		st.err = message(err)
		return
	}
	st.manageTotal = total
	size := st.manageSize
	pages := int((total + int64(size) - 1) / int64(size))
	if pages < 1 {
		pages = 1
	}
	if st.managePage >= pages {
		st.managePage = pages - 1
	}
	if st.managePage < 0 {
		st.managePage = 0
	}
	query.Offset = st.managePage * size
	query.Size = size
	rows, err := st.lib.ListSources(ctx, query)
	if err != nil {
		st.err = message(err)
		return
	}
	st.manageRows = rows
	member := map[string]bool{}
	if st.manageGroup != "" {
		if slots, err := st.lib.GroupSlots(ctx, st.manageGroup); err == nil {
			for _, id := range slots {
				if id != "" {
					member[id] = true
				}
			}
		}
	}
	st.manageMember = member
}

func (a *App) manageGroupsPane() {
	st := &a.lib

	g := a.groupByID(st.manageGroup)
	all := g == nil || g.System
	ui.Column().Style(style.Height(style.Fill)).Children(func() {
		ui.Row().Style(style.Height(22), style.Width(style.Fill), style.Gap(4), style.Align(style.Center)).Children(func() {
			ui.Text(T("library.group")).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted))
			ui.Spacer()
			a.gmIcon("plus", T("library.newGroup"), false, false, func() {
				a.openGroupEditorInManage("", "", false)
			})
			a.gmIcon("edit", T("library.renameGroup"), false, all, func() {
				if g != nil && !g.System {
					st.manageRenaming = g.ID
					st.manageRename = g.Name
				}
			})
			a.gmIcon("trash", T("library.deleteGroup"), true, all, func() {
				if g != nil && !g.System {
					a.askDeleteGroupInManage(g.ID)
				}
			})
		})
		ui.Box().Style(style.Height(6))
		ui.Box().Style(style.Grow(1), style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(2), style.Background(style.Palette.
			Background), style.Overflow(style.Clip)).Children(func() {
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Column().Style(style.Padding(2, 0)).Children(func() {
					a.manageAllRow()
					for _, g := range a.customGroups() {
						a.manageGroupRow(g)
					}
				})
			})
		})
	})
}

// gmIcon is the small hairline icon button of the manage dialog's group head.
func (a *App) gmIcon(name, tip string, danger, disabled bool, fn func()) {
	ink := style.Palette.TextMuted
	e := ui.ButtonBase().Style(style.Width(22), style.Height(22), style.Align(style.Center), style.Justify(style.Center), style.Radius(2), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Tooltip(tip)
	if disabled {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		e = e.Disabled(true).Style(ui.LiveOpacity(0.35))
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

func (a *App) manageAllRow() {
	st := &a.lib

	p := colors()
	selected := st.manageGroup == ""
	ink := style.Palette.TextMuted
	row := ui.Row().Style(style.Width(style.Fill), style.Height(23), style.Padding(0, 8), style.Gap(8), style.Align(style.Center), style.Cursor(style.CursorPointer))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if selected {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row, ink = row.Background(p.wash), style.Palette.Text
	} else if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row = row.Background(style.Palette.SurfaceHover)
	}
	row.OnClick(func() {
		st.manageGroup = ""
		st.managePage = 0
		a.reloadManage()
	})
	row.Children(func() {
		ui.Text(T("manage.allSources")).Style(style.FontSize(12), style.TextColor(ink), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"))
		ui.Textf("%d", st.counts[data.GroupAllID]).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted))
	})
}

func (a *App) manageGroupRow(g data.MediaGroup) {
	st := &a.lib

	p := colors()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.manageRenaming == g.ID {
		ui.Row().Style(style.Width(style.Fill), style.Height(23), style.Padding(0, 2), style.Gap(2), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.manageRename in a *ui.Signal and pass it
			ui.TextInputBase(&st.manageRename).
				OnSubmit(func() { a.renameManagedGroup(g.ID) }).Style(style.Width(style.Fill), style.FontSize(12))

			actionIcon("check", T("manage.saveName"), actPlain, false, func() { a.renameManagedGroup(g.ID) })
			actionIcon("close", T("common.cancel"), actPlain, false, func() {
				st.manageRenaming = ""
				st.manageRename = ""
			})
		})
		return
	}
	selected := st.manageGroup == g.ID
	ink := style.Palette.TextMuted
	row := ui.Row().Style(style.Width(style.Fill), style.Height(23), style.Padding(0, 8), style.Gap(8), style.Align(style.Center), style.Cursor(style.CursorPointer))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if selected {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row, ink = row.Background(p.wash), style.Palette.Text
	} else if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row = row.Background(style.Palette.SurfaceHover)
	}
	row.OnClick(func() {
		st.manageGroup = g.ID
		st.managePage = 0
		a.reloadManage()
	})
	row.Children(func() {
		ui.Text(groupName(g)).Style(style.FontSize(12), style.TextColor(ink), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"))
		ui.Textf("%d", st.counts[g.ID]).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted))
	})
}

func (a *App) renameManagedGroup(id string) {
	st := &a.lib
	if err := a.lib.lib.RenameGroup(context.Background(), id, st.manageRename); err != nil {
		a.toast(message(err))
		return
	}
	st.manageRenaming = ""
	a.afterLibraryChange()
}

func (a *App) manageSourcesPane() {
	st := &a.lib

	head := T("manage.allVideosPrefix") + strconv.FormatInt(st.counts[data.GroupAllID], 10) + T("frag.readOnlySuffix")
	if g := a.groupByID(st.manageGroup); g != nil && !g.System {
		head = T("manage.checkToJoinPrefix") + g.Name + T("frag.rq")
	}
	ui.Column().Style(style.Height(style.Fill), style.MinWidth(0)).Children(func() {
		ui.Row().Style(style.Height(26), style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(head).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			searchInput(&st.manageKeyword, T("library.search"), a.noteManageSearch)
			ui.Button(T("manage.addSource")).Style(style.Height(24), style.Padding(0, 10), style.Radius(2), style.FontSize(12), style.Cursor(style.CursorPointer)).OnClick(func() { a.openSourceEditorInManage("") })
		})
		ui.Box().Style(style.Height(6))
		ui.Box().Style(style.Grow(1), style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(2), style.Background(style.Palette.
			Background), style.Overflow(style.Clip)).Children(func() {
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Column().Style(style.Padding(2, 2)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(st.manageRows) == 0 {
						empty := T("manage.noSources")
						if st.manageKeyword != "" {
							empty = T("manage.noMatch")
						}
						ui.Row().Style(style.Width(style.Fill), style.Padding(18, 10), style.Justify(style.Center)).Children(func() {
							ui.Text(empty).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted))
						})
						return
					}
					for _, s := range st.manageRows {
						a.manageSourceRow(s)
					}
				})
			})
		})
		a.pager(st.manageTotal, st.managePage+1, st.manageSize, managePageSizes,
			func(page int) {
				st.managePage = page - 1
				a.reloadManage()
			},
			func(size int) {
				st.manageSize = size
				st.managePage = 0
				a.savePrefs()
				a.reloadManage()
			})
	})
}

func (a *App) manageSourceRow(s data.MediaSource) {
	st := &a.lib

	row := ui.Row().Style(style.Width(style.Fill), style.Height(23), style.Padding(0, 8), style.Gap(8), style.Align(style.Center))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row = row.Background(style.Palette.SurfaceHover)
	}
	row.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.manageGroup != "" {
			checked := st.manageMember[s.ID]
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep checked in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if ui.Checkbox(&checked, "").Style(style.Cursor(style.CursorPointer)).Changed() {
				ctx := context.Background()
				if checked {
					if err := a.lib.lib.AppendToGroup(ctx, st.manageGroup, s.ID); err != nil {
						a.toast(message(err))
						return
					}
				} else if err := a.lib.lib.RemoveFromGroup(ctx, st.manageGroup, s.ID); err != nil {
					a.toast(message(err))
					return
				} else {
					a.releaseSourceFromWall(s.ID, st.manageGroup)
				}
				a.afterLibraryChange()
			}
		}
		ui.Text(s.Name).Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.MaxWidth(style.Percent(
			34)), style.SingleLine(true), style.Ellipsis("…"))
		ui.Text(sourceAddress(s)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
		a.gmMini(T("common.edit"), false, func() { a.openSourceEditorInManage(s.ID) })
		a.gmMini(T("manage.copy"), false, func() { a.beginTransferInManage(s.ID, true) })
		if a.manageGroupMovable(st.manageGroup) {
			a.gmMini(T("manage.move"), false, func() { a.beginTransferInManage(s.ID, false) })
		}
		a.gmMini(T("common.delete"), true, func() { a.askDeleteSourceInManage(s.ID) })
	})
}

// manageGroupMovable reports whether the pane is showing a real group, which is
// the only case where 移动 has somewhere to move out of.
func (a *App) manageGroupMovable(id string) bool {
	g := a.groupByID(id)
	return g != nil && !g.System
}

// beginTransferInManage opens the 复制/移动 dialog for one row, preselecting the
// first group it can go to.
func (a *App) beginTransferInManage(sourceID string, copyOnly bool) {
	st := &a.lib
	st.manageTransferID, st.manageTransferCopy = sourceID, copyOnly
	st.manageTransferGroup = a.firstTransferTarget()
	a.invalidate()
}

// firstTransferTarget is the group the 复制/移动 dialog starts on: the first one
// other than the current, system groups excluded.
func (a *App) firstTransferTarget() string {
	st := &a.lib
	for _, g := range st.groups {
		if !g.System && g.ID != st.manageGroup {
			return g.ID
		}
	}
	return ""
}

// closeManageTransfer dismisses the 复制/移动 dialog without moving anything.
func (a *App) closeManageTransfer() {
	st := &a.lib
	st.manageTransferID = ""
	st.manageTransferGroup = ""
	a.invalidate()
}

// confirmTransferInManage carries out the verb on the chosen group.
func (a *App) confirmTransferInManage() {
	st := &a.lib
	if st.manageTransferGroup == "" {
		return
	}
	id, target := st.manageTransferID, st.manageTransferGroup
	a.closeManageTransfer()
	a.transferInManage(id, target)
}

// manageTransferView asks where a row should go: one select of the groups it
// can move to, and the usual 取消/确定 pair. The current group is left out:
// copying into it changes nothing, and moving out of and back into it is a
// no-op.
func (a *App) manageTransferView() {
	st := &a.lib
	if st.manageTransferID == "" {
		return
	}

	title := T("manage.moveToTitle")
	if st.manageTransferCopy {
		title = T("manage.copyToTitle")
	}
	var src data.MediaSource
	for _, s := range st.manageRows {
		if s.ID == st.manageTransferID {
			src = s
			break
		}
	}
	var targets []data.MediaGroup
	names := []string{}
	for _, g := range st.groups {
		if g.System || g.ID == st.manageGroup {
			continue
		}
		targets = append(targets, g)
		names = append(names, g.Name)
	}
	selected := ""
	for i, g := range targets {
		if g.ID == st.manageTransferGroup {
			selected = names[i]
			break
		}
	}
	closeFn := a.closeManageTransfer
	dialogCard(closeFn, 360, func() {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			dialogHeader(title, src.Name, 360, closeFn)
			ui.Column().Style(style.Width(style.Fill), style.Padding(14, 16), style.Gap(6)).Children(func() {
				fieldLabel(T("library.group"))
				if len(targets) == 0 {
					ui.Text(T("manage.noOtherGroups")).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted))
				} else {
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					if compactSelect(&selected, names, 260).Changed() {
						for i, name := range names {
							if name == selected {
								st.manageTransferGroup = targets[i].ID
								break
							}
						}
					}
				}
			})
			dialogFooter(func() {
				dialogButton(T("common.cancel"), closeFn)
				ok := dialogPrimaryButton(T("common.ok"), a.confirmTransferInManage)
				if len(targets) == 0 {
					ok = ok.Disabled(true)
				}
			})
		})
	})
}

// transferInManage copies a row into the chosen group, or moves it there when
// the pane shows a real source group. 复制 leaves the row in its current group;
// 移动 detaches it. The library cache and the wall slots are refreshed together
// so the list and the playing windows never disagree.
func (a *App) transferInManage(sourceID, target string) {
	st := &a.lib
	ctx := context.Background()
	from := st.manageGroup
	moving := !st.manageTransferCopy && a.manageGroupMovable(from) && target != from
	if st.manageTransferCopy {
		if err := st.lib.CopyToGroup(ctx, target, sourceID); err != nil {
			a.toast(message(err))
			return
		}
	} else if err := st.lib.AppendToGroup(ctx, target, sourceID); err != nil {
		a.toast(message(err))
		return
	} else if moving {
		// AppendSource detaches the other groups only when it actually appends.
		// A row that was copied here earlier already sits in the target, so the
		// old membership has to go explicitly.
		if err := st.lib.RemoveFromGroup(ctx, from, sourceID); err != nil {
			a.toast(message(err))
			return
		}
		a.releaseSourceFromWall(sourceID, from)
	}
	st.manageTransferID = ""
	st.manageTransferGroup = ""
	name := target
	if g := a.groupByID(target); g != nil {
		name = g.Name
	}
	if st.manageTransferCopy {
		a.toast(T("msg.copiedToPrefix") + name + T("frag.rq"))
	} else {
		a.toast(T("msg.movedToPrefix") + name + T("frag.rq"))
	}
	a.afterLibraryChange()
}

// gmMini is the manage dialog's row action: a 19px hairline label.
func (a *App) gmMini(label string, danger bool, fn func()) ui.Element {
	ink := style.Palette.TextMuted
	e := ui.ButtonBase().Style(style.Height(19), style.Padding(0, 6), style.Align(style.Center), style.Justify(style.Center), style.Radius(2), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Cursor(style.CursorPointer)).Label(label)
	e = e.OnClick(fn)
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
	e.Children(func() { ui.Text(label).Style(style.FontSize(10.5), style.TextColor(ink)) })
	return e
}

// renderLibraryDialogs draws the dialogs the panel can open. They are built
// after the wall so an overlay always sits above it. 分组管理 is a peer window
// now, so it no longer scrims the wall.
func (a *App) renderLibraryDialogs() {
	st := &a.lib
	if st.lib == nil {
		return
	}
	if st.importOpen {
		a.importView()
	}
	if st.groupOpen && !st.groupOnPeer {
		a.groupEditorView()
	}
	if st.editorOpen && !st.editorOnPeer {
		a.sourceEditorView()
	}
}
