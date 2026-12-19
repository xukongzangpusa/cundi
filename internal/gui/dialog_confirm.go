// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/data"
)

// ---- deletion ----

func (a *App) askDeleteSource(id string) {
	a.askDeleteSourceAt(id, false)
}

// askDeleteSourceInManage confirms a source delete inside 分组管理's window.
func (a *App) askDeleteSourceInManage(id string) {
	a.askDeleteSourceAt(id, true)
}

func (a *App) askDeleteSourceAt(id string, onPeer bool) {
	name := id
	if src, err := a.lib.lib.GetSource(context.Background(), id); err == nil {
		name = src.Name
	}
	a.lib.confirmOpen = true
	a.lib.confirmOnPeer = onPeer
	a.lib.confirmKind = "source"
	a.lib.confirmID = id
	a.lib.confirmName = name
	a.invalidate()
}

func (a *App) askDeleteGroup(id string) {
	a.askDeleteGroupAt(id, false)
}

// askDeleteGroupInManage confirms a group delete inside 分组管理's window.
func (a *App) askDeleteGroupInManage(id string) {
	a.askDeleteGroupAt(id, true)
}

func (a *App) askDeleteGroupAt(id string, onPeer bool) {
	name := id
	if g := a.groupByID(id); g != nil {
		name = g.Name
	}
	a.lib.confirmOpen = true
	a.lib.confirmOnPeer = onPeer
	a.lib.confirmKind = "group"
	a.lib.confirmID = id
	a.lib.confirmName = name
	a.invalidate()
}

// renderConfirm draws the confirmation in the main window; the manager draws its
// own with confirmView so the dialog covers the window that asked for it.
func (a *App) renderConfirm() {
	a.confirmView(false)
}

func (a *App) renderConfirmInManage() {
	a.confirmView(true)
}

func (a *App) confirmView(onPeer bool) {
	st := &a.lib
	if !st.confirmOpen || st.confirmOnPeer != onPeer {
		return
	}
	title, msg := T("confirm.deleteSource"), T("frag.lq")+st.confirmName+T("confirm.deleteSourceBody")
	if st.confirmKind == "group" {
		title = T("confirm.deleteGroup")
		msg = T("frag.lq") + st.confirmName + T("confirm.deleteGroupBody")
	}
	if st.confirmKind == "layout" {
		title = T("confirm.deleteLayout")
		msg = T("frag.lq") + st.confirmName + T("confirm.deleteLayoutBody")
	}
	p := colors()
	closeConfirm := a.closeConfirm
	a.dialogCard(closeConfirm, 400, func() {
		ui.Column().Children(func() {
			dialogHeader(title, "", 400, closeConfirm)
			ui.Row().Style(s.Padding(16), s.Gap(12), s.Align(s.Start)).Children(func() {
				// TODO(mygo 1.0): .Background(p.dangerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(36), s.Height(36), s.Radius(999), s.Background(p.dangerBg), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					icon("trash", 16, p.danger)
				})
				ui.Text(msg).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1))
			})
			dialogFooter(func() {
				dialogButton(T("common.cancel"), closeConfirm)
				dangerButton(T("common.delete"), a.confirmDelete)
			})
		})
	})
}

// closeConfirm drops the pending confirmation, wherever it is drawn.
func (a *App) closeConfirm() {
	st := &a.lib
	st.confirmOpen = false
	st.confirmOnPeer = false
	st.confirmID, st.confirmName, st.confirmKind = "", "", ""
	a.invalidate()
}

func (a *App) confirmDelete() {
	st := &a.lib
	st.confirmOpen = false
	st.confirmOnPeer = false
	id, name := st.confirmID, st.confirmName
	switch st.confirmKind {
	case "source":
		if err := a.lib.lib.DeleteSource(context.Background(), id); err != nil {
			a.toast(message(err))
			return
		}
		a.releaseSourceFromWall(id, st.groupID)
		a.afterLibraryChange()
		a.toastUndo(T("library.deletedPrefix")+name+T("frag.rq"), func() {
			if err := a.lib.lib.RestoreSource(context.Background(), id); err != nil {
				a.toast(message(err))
				return
			}
			a.afterLibraryChange()
			a.toast(T("library.restoredPrefix") + name + T("frag.rq"))
		})
	case "group":
		if err := a.lib.lib.DeleteGroup(context.Background(), id); err != nil {
			a.toast(message(err))
			return
		}
		// The manage window and the group editor may still point at the gone
		// group; left alone they would keep editing a row that no longer exists.
		if st.manageGroup == id {
			st.manageGroup = ""
			st.managePage = 0
		}
		if st.manageRenaming == id {
			st.manageRenaming, st.manageRename = "", ""
		}
		if st.groupOpen && st.groupEditing == id {
			a.closeGroupEditor()
		}
		a.afterLibraryChange()
		if st.groupID == id {
			// The wall was showing the deleted group's arrangement; fall back to
			// 全部 so the pictures follow the panel instead of playing on detached.
			a.selectLibraryGroup(data.GroupAllID)
		}
		a.toast(T("library.deletedGroupPrefix") + name + T("frag.rq"))
	case "layout":
		if err := a.lib.lib.DeleteLayout(context.Background(), id); err != nil {
			a.toast(message(err))
			return
		}
		a.refreshLayouts()
		a.refreshMenu()
		a.invalidate()
		a.toast(T("layouts.deletedPrefix") + name + T("frag.rq"))
	}
}
