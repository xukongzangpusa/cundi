// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"strings"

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

func (a *App) groupEditorView(c *ui.Context) {
	st := &a.lib
	t := c.Theme()
	title := T("library.newGroup")
	if st.groupEditing != "" {
		title = T("library.renameGroup")
	} else if st.groupSaveWall {
		title = T("library.saveViewAsGroup")
	}
	dialogCard(c, a.closeGroupEditor, 430, func() {
		ui.Column(c).Children(func() {
			dialogHeader(c, title, "", 430, a.closeGroupEditor)
			ui.Column(c).Padding(14).Gap(10).Children(func() {
				if st.groupSaveWall {
					ui.Text(c, T("library.saveViewHint")).
						FontSize(12).TextColor(t.TextMuted).Wrap()
				}
				dialogInput(c, &st.groupName, T("library.groupName"), a.saveGroupEditor)
				if st.groupErr != "" {
					ui.Text(c, st.groupErr).FontSize(12).TextColor(colors(c).danger)
				}
			})
			dialogFooter(c, func() {
				dialogButton(c, T("common.cancel"), a.closeGroupEditor)
				dialogPrimaryButton(c, T("common.save"), a.saveGroupEditor)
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
