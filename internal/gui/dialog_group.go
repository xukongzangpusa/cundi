// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---- group editor ----

func (a *App) openGroupEditor(id, name string, saveWall bool) {
	a.openGroupEditorAt(id, name, saveWall, false)
}

// openGroupEditorInManage opens the group editor inside 分组管理's window, so it
// covers the manager instead of appearing on the main window beneath it.
func (a *App) openGroupEditorInManage(id, name string, saveWall bool) {
	a.openGroupEditorAt(id, name, saveWall, true)
}

func (a *App) openGroupEditorAt(id, name string, saveWall, onPeer bool) {
	st := &a.lib
	st.groupOnPeer = onPeer
	st.groupOpen = true
	st.groupEditing = id
	st.groupName = name
	st.groupSaveWall = saveWall
	st.groupErr = ""
	a.invalidate()
}

func (a *App) closeGroupEditor() {
	a.lib.groupOpen = false
	a.lib.groupOnPeer = false
	a.lib.groupErr = ""
	a.invalidate()
}

func (a *App) groupEditorView() {
	st := &a.lib

	title := T("library.newGroup")
	if st.groupEditing != "" {
		title = T("library.renameGroup")
	} else if st.groupSaveWall {
		title = T("library.saveViewAsGroup")
	}
	a.dialogCard(a.closeGroupEditor, 430, func() {
		ui.Column().Children(func() {
			dialogHeader(title, "", 430, a.closeGroupEditor)
			ui.Column().Style(s.Padding(14), s.Gap(10)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if st.groupSaveWall {
					ui.Text(T("library.saveViewHint")).
						Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				}
				a.dialogInput(&st.groupName, T("library.groupName"), a.saveGroupEditor)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if st.groupErr != "" {
					// TODO(mygo 1.0): .TextColor(colors().danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(st.groupErr).Style(s.FontSize(12), s.TextColor(colors().danger))
				}
			})
			dialogFooter(func() {
				dialogButton(T("common.cancel"), a.closeGroupEditor)
				dialogPrimaryButton(T("common.save"), a.saveGroupEditor)
			})
		})
	})
}

func (a *App) saveGroupEditor() {
	st := &a.lib
	name := strings.TrimSpace(st.groupName)
	if name == "" {
		st.groupErr = T("err.needGroupName")
		return
	}
	ctx := context.Background()
	if st.groupEditing != "" {
		if err := a.lib.lib.RenameGroup(ctx, st.groupEditing, name); err != nil {
			st.groupErr = message(err)
			return
		}
		st.groupOpen = false
		st.groupOnPeer = false
		a.afterLibraryChange()
		a.toast(T("library.renamedPrefix") + name + T("frag.rq"))
		return
	}
	g, err := a.lib.lib.CreateGroup(ctx, name)
	if err != nil {
		st.groupErr = message(err)
		return
	}
	if st.groupSaveWall {
		a.persistWallSlotsTo(g.ID)
	}
	st.groupOpen = false
	st.groupOnPeer = false
	st.groupID = g.ID
	st.selected = ""
	a.afterLibraryChange()
	a.toast(T("library.createdGroupPrefix") + name + T("frag.rq"))
}

// persistWallSlotsTo writes the wall's current bindings into one group.
func (a *App) persistWallSlotsTo(groupID string) {
	slots := make([]string, len(a.playerPage.cells))
	for i := range a.playerPage.cells {
		slots[i] = a.playerPage.cells[i].sourceID
	}
	for len(slots) > 0 && slots[len(slots)-1] == "" {
		slots = slots[:len(slots)-1]
	}
	if err := a.lib.lib.ReplaceSlots(context.Background(), groupID, slots); err != nil {
		a.toast(T("err.saveGroupLayout") + message(err))
	}
}
