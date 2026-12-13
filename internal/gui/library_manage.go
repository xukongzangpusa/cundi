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

func (a *App) flushManageSearch(c *ui.Context) {
	st := &a.lib
	if st.manageSearchAt.IsZero() {
		return
	}
	if d := time.Until(st.manageSearchAt); d > 0 {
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

func (a *App) manageGroupsPane(c *ui.Context) {
	st := &a.lib
	t := c.Theme()
	g := a.groupByID(st.manageGroup)
	all := g == nil || g.System
	ui.Column(c).FillHeight().Children(func() {
		ui.Row(c).Height(22).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("library.group")).FontSize(11.5).TextColor(t.TextMuted)
			ui.Spacer(c)
			a.gmIcon(c, "plus", T("library.newGroup"), false, false, func() {
				a.openGroupEditorInManage("", "", false)
			})
			a.gmIcon(c, "edit", T("library.renameGroup"), false, all, func() {
				if g != nil && !g.System {
					st.manageRenaming = g.ID
					st.manageRename = g.Name
				}
			})
			a.gmIcon(c, "trash", T("library.deleteGroup"), true, all, func() {
				if g != nil && !g.System {
					a.askDeleteGroupInManage(g.ID)
				}
			})
		})
		ui.Box(c).Height(6)
		ui.Box(c).Grow(1).FillWidth().Border(1, t.Border).Radius(2).
			Background(t.Background).Clip().Children(func() {
			ui.Scroll(c).Fill().FillWidth().Children(func() {
				ui.Column(c).Padding(2, 0).Children(func() {
					a.manageAllRow(c)
					for _, g := range a.customGroups() {
						a.manageGroupRow(c, g)
					}
				})
			})
		})
	})
}

// gmIcon is the small hairline icon button of the manage dialog's group head.
func (a *App) gmIcon(c *ui.Context, name, tip string, danger, disabled bool, fn func()) {
	t := c.Theme()
	ink := t.TextMuted
	e := ui.ButtonBase(c).Size(22, 22).Center().Radius(2).Border(1, t.Border).Tooltip(tip)
	if disabled {
		e = e.Disabled(true).Opacity(0.35)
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

func (a *App) manageAllRow(c *ui.Context) {
	st := &a.lib
	t := c.Theme()
	p := colors(c)
	selected := st.manageGroup == ""
	ink := t.TextMuted
	row := ui.Row(c).FillWidth().Height(23).Padding(0, 8).Gap(8).AlignItems(ui.Center).
		Cursor(ui.CursorPointer)
	if selected {
		row, ink = row.Background(p.wash), t.Text
	} else if row.Hovered() {
		row = row.Background(t.SurfaceHover)
	}
	row.OnClick(func() {
		st.manageGroup = ""
		st.managePage = 0
		a.reloadManage()
	})
	row.Children(func() {
		ui.Text(c, T("manage.allSources")).FontSize(12).TextColor(ink).Grow(1).SingleLine().Ellipsis("…")
		ui.Textf(c, "%d", st.counts[data.GroupAllID]).FontSize(10.5).TextColor(t.TextMuted)
	})
}

func (a *App) manageGroupRow(c *ui.Context, g data.MediaGroup) {
	st := &a.lib
	t := c.Theme()
	p := colors(c)
	if st.manageRenaming == g.ID {
		ui.Row(c).FillWidth().Height(23).Padding(0, 2).Gap(2).AlignItems(ui.Center).Children(func() {
			ui.TextInputBase(c, &st.manageRename).FillWidth().FontSize(12).
				OnSubmit(func() { a.renameManagedGroup(g.ID) })
			actionIcon(c, "check", T("manage.saveName"), actPlain, false, func() { a.renameManagedGroup(g.ID) })
			actionIcon(c, "close", T("common.cancel"), actPlain, false, func() {
				st.manageRenaming = ""
				st.manageRename = ""
			})
		})
		return
	}
	selected := st.manageGroup == g.ID
	ink := t.TextMuted
	row := ui.Row(c).FillWidth().Height(23).Padding(0, 8).Gap(8).AlignItems(ui.Center).
		Cursor(ui.CursorPointer)
	if selected {
		row, ink = row.Background(p.wash), t.Text
	} else if row.Hovered() {
		row = row.Background(t.SurfaceHover)
	}
	row.OnClick(func() {
		st.manageGroup = g.ID
		st.managePage = 0
		a.reloadManage()
	})
	row.Children(func() {
		ui.Text(c, groupName(g)).FontSize(12).TextColor(ink).Grow(1).SingleLine().Ellipsis("…")
		ui.Textf(c, "%d", st.counts[g.ID]).FontSize(10.5).TextColor(t.TextMuted)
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

func (a *App) manageSourcesPane(c *ui.Context) {
	st := &a.lib
	t := c.Theme()
	head := T("manage.allVideosPrefix") + strconv.FormatInt(st.counts[data.GroupAllID], 10) + T("frag.readOnlySuffix")
	if g := a.groupByID(st.manageGroup); g != nil && !g.System {
		head = T("manage.checkToJoinPrefix") + g.Name + T("frag.rq")
	}
	ui.Column(c).FillHeight().MinWidth(0).Children(func() {
		ui.Row(c).Height(26).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, head).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
			searchInput(c, &st.manageKeyword, T("library.search"), a.noteManageSearch)
			ui.Button(c, T("manage.addSource")).Height(24).Padding(0, 10).Radius(2).FontSize(12).
				Cursor(ui.CursorPointer).OnClick(func() { a.openSourceEditorInManage("") })
		})
		ui.Box(c).Height(6)
		ui.Box(c).Grow(1).FillWidth().Border(1, t.Border).Radius(2).
			Background(t.Background).Clip().Children(func() {
			ui.Scroll(c).Fill().FillWidth().Children(func() {
				ui.Column(c).Padding(2, 2).Children(func() {
					if len(st.manageRows) == 0 {
						empty := T("manage.noSources")
						if st.manageKeyword != "" {
							empty = T("manage.noMatch")
						}
						ui.Row(c).FillWidth().Padding(18, 10).Justify(ui.Center).Children(func() {
							ui.Text(c, empty).FontSize(11.5).TextColor(t.TextMuted)
						})
						return
					}
					for _, s := range st.manageRows {
						a.manageSourceRow(c, s)
					}
				})
			})
		})
		a.pager(c, st.manageTotal, st.managePage+1, st.manageSize, managePageSizes,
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

func (a *App) manageSourceRow(c *ui.Context, s data.MediaSource) {
	st := &a.lib
	t := c.Theme()
	row := ui.Row(c).FillWidth().Height(23).Padding(0, 8).Gap(8).AlignItems(ui.Center)
	if row.Hovered() {
		row = row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		if st.manageGroup != "" {
			checked := st.manageMember[s.ID]
			if ui.Checkbox(c, &checked, "").Cursor(ui.CursorPointer).Changed() {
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
		ui.Text(c, s.Name).FontSize(12).TextColor(t.Text).
			MaxWidthPercent(34).SingleLine().Ellipsis("…")
		ui.Text(c, sourceAddress(s)).FontSize(11).TextColor(t.TextMuted).
			Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
		a.gmMini(c, T("common.edit"), false, func() { a.openSourceEditorInManage(s.ID) })
		a.gmMini(c, T("manage.copy"), false, func() { a.beginTransferInManage(s.ID, true) })
		if a.manageGroupMovable(st.manageGroup) {
			a.gmMini(c, T("manage.move"), false, func() { a.beginTransferInManage(s.ID, false) })
		}
		a.gmMini(c, T("common.delete"), true, func() { a.askDeleteSourceInManage(s.ID) })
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
func (a *App) manageTransferView(c *ui.Context) {
	st := &a.lib
	if st.manageTransferID == "" {
		return
	}
	t := c.Theme()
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
	dialogCard(c, closeFn, 360, func() {
		ui.Column(c).FillWidth().Children(func() {
			dialogHeader(c, title, src.Name, 360, closeFn)
			ui.Column(c).FillWidth().Padding(14, 16).Gap(6).Children(func() {
				fieldLabel(c, T("library.group"))
				if len(targets) == 0 {
					ui.Text(c, T("manage.noOtherGroups")).FontSize(11.5).TextColor(t.TextMuted)
				} else {
					if compactSelect(c, &selected, names, 260).Changed() {
						for i, name := range names {
							if name == selected {
								st.manageTransferGroup = targets[i].ID
								break
							}
						}
					}
				}
			})
			dialogFooter(c, func() {
				dialogButton(c, T("common.cancel"), closeFn)
				ok := dialogPrimaryButton(c, T("common.ok"), a.confirmTransferInManage)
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
func (a *App) gmMini(c *ui.Context, label string, danger bool, fn func()) ui.Element {
	t := c.Theme()
	ink := t.TextMuted
	e := ui.ButtonBase(c).Height(19).Padding(0, 6).Center().Radius(2).Border(1, t.Border).
		Label(label).Cursor(ui.CursorPointer)
	e = e.OnClick(fn)
	if e.Hovered() {
		e = e.Background(t.SurfaceHover)
		if danger {
			ink = colors(c).danger
		} else {
			ink = t.Accent
		}
	}
	e.Children(func() { ui.Text(c, label).FontSize(10.5).TextColor(ink) })
	return e
}

// renderLibraryDialogs draws the dialogs the panel can open. They are built
// after the wall so an overlay always sits above it. 分组管理 is a peer window
// now, so it no longer scrims the wall.
func (a *App) renderLibraryDialogs(c *ui.Context) {
	st := &a.lib
	if st.lib == nil {
		return
	}
	if st.importOpen {
		a.importView(c)
	}
	if st.groupOpen && !st.groupOnPeer {
		a.groupEditorView(c)
	}
	if st.editorOpen && !st.editorOnPeer {
		a.sourceEditorView(c)
	}
}
