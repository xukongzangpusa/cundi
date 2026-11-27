// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/data"
)

// A layout is a named snapshot of the wall: the split, the group it belongs to
// and the source in each slot. Loading one restores exactly that arrangement
// without touching the library, which is what a monitoring desk switches between
// at shift change.

// refreshLayouts reloads the saved snapshots the menu lists.
func (a *App) refreshLayouts() {
	if a.lib.lib == nil {
		return
	}
	list, err := a.lib.lib.ListLayouts(context.Background())
	if err != nil {
		a.log.Warn("list layouts", "err", err)
		return
	}
	a.layouts = list
}

// openLayoutSave asks for a name and snapshots the wall.
func (a *App) openLayoutSave() {
	a.layoutSaveOpen = true
	a.layoutName = T("layouts.prefix") + time.Now().Format("01-02 15:04")
	a.layoutErr = ""
	a.invalidate()
}

func (a *App) closeLayoutSave() {
	a.layoutSaveOpen = false
	a.invalidate()
}

func (a *App) layoutSaveView(c *ui.Context) {
	t := c.Theme()
	dialogCard(c, a.closeLayoutSave, 420, func() {
		ui.Column(c).Children(func() {
			dialogHeader(c, T("layouts.save"), T("layouts.saveSub"), 420, a.closeLayoutSave)
			ui.Column(c).Padding(14).Gap(10).Children(func() {
				ui.Text(c, T("layouts.saveDesc")).
					FontSize(12).TextColor(t.TextMuted).Wrap()
				dialogInput(c, &a.layoutName, T("layouts.name"), a.saveCurrentLayout)
				if a.layoutErr != "" {
					ui.Text(c, a.layoutErr).FontSize(12).TextColor(colors(c).danger).Wrap()
				}
			})
			dialogFooter(c, func() {
				dialogButton(c, T("common.cancel"), a.closeLayoutSave)
				dialogPrimaryButton(c, T("common.save"), a.saveCurrentLayout)
			})
		})
	})
}

// saveCurrentLayout writes the snapshot and refreshes the menu.
func (a *App) saveCurrentLayout() {
	name := strings.TrimSpace(a.layoutName)
	if name == "" {
		a.layoutErr = T("err.layoutName")
		return
	}
	if a.lib.lib == nil {
		a.layoutErr = T("err.noLayoutStore")
		return
	}
	st := &a.playerPage
	slots := make([]string, st.split)
	for i := 0; i < st.split; i++ {
		slots[i] = st.cells[i].sourceID
	}
	l, err := a.lib.lib.CreateLayout(context.Background(), name, st.split, a.lib.groupID, slots)
	if err != nil {
		a.layoutErr = message(err)
		return
	}
	a.layouts = append([]data.Layout{l}, a.layouts...)
	a.layoutSaveOpen = false
	a.refreshMenu()
	a.invalidate()
	a.toast(T("layouts.savedPrefix") + l.Name + T("frag.rq"))
}

// openLayoutManage lists the saved snapshots so the operator can prune them.
func (a *App) openLayoutManage() {
	a.layoutManageOpen = true
	a.refreshLayouts()
	a.invalidate()
}

func (a *App) closeLayoutManage() {
	a.layoutManageOpen = false
	a.invalidate()
}

func (a *App) layoutManageView(c *ui.Context) {
	t := c.Theme()
	dialogCard(c, a.closeLayoutManage, 460, func() {
		ui.Column(c).Height(dialogHeight(c, 420)).Children(func() {
			dialogHeader(c, T("layouts.manage"), T("layouts.manageSub"), 460, a.closeLayoutManage)
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(10, 14).Children(func() {
					if len(a.layouts) == 0 {
						ui.Row(c).FillWidth().Padding(14, 12).Justify(ui.Center).Children(func() {
							ui.Text(c, T("menu.noLayouts")).FontSize(12).TextColor(t.TextMuted)
						})
						return
					}
					for _, l := range a.layouts {
						l := l
						a.layoutManageRow(c, l)
					}
				})
			})
			dialogFooter(c, func() {
				dialogPrimaryButton(c, T("common.ok"), a.closeLayoutManage)
			})
		})
	})
}

func (a *App) layoutManageRow(c *ui.Context, l data.Layout) {
	t := c.Theme()
	row := ui.Row(c).FillWidth().Height(26).Padding(0, 8).Gap(8).AlignItems(ui.Center).Radius(2)
	if row.Hovered() {
		row = row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Text(c, l.Name).FontSize(12).TextColor(t.Text).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
		ui.Textf(c, T("menu.splitN"), l.Split).FontSize(10.5).TextColor(t.TextMuted)
		// Every scene stays reachable here even when the 媒体 menu lists only the
		// newest few, so the manager loads as well as prunes.
		a.gmMini(c, T("common.load"), false, func() {
			a.closeLayoutManage()
			a.loadLayoutByID(l.ID)
		})
		a.gmMini(c, T("common.delete"), true, func() { a.askDeleteLayout(l.ID, l.Name) })
	})
}

// askDeleteLayout asks before removing the snapshot; the wall it describes keeps
// playing, since a scene is only a remembered arrangement.
func (a *App) askDeleteLayout(id, name string) {
	a.lib.confirmOpen = true
	a.lib.confirmOnPeer = false
	a.lib.confirmKind = "layout"
	a.lib.confirmID = id
	a.lib.confirmName = name
	a.invalidate()
}

// loadLayoutByID restores one snapshot, switching to its group first so the play
// list and the menu agree with the wall.
func (a *App) loadLayoutByID(id string) {
	if a.lib.lib == nil {
		return
	}
	l, slots, err := a.lib.lib.GetLayout(context.Background(), id)
	if err != nil {
		a.toast(T("err.loadLayout") + message(err))
		return
	}
	a.applyLayout(l, slots)
	a.toast(T("layouts.loadedPrefix") + l.Name + T("frag.rq"))
}

// applyLayout clears the wall, sets the snapshot's split and rebinds each slot.
func (a *App) applyLayout(l data.Layout, slots []string) {
	st := &a.playerPage
	split := 4
	for _, n := range playerSplits {
		if n == l.Split {
			split = n
			break
		}
	}
	for i := 0; i < len(st.cells); i++ {
		a.stopPlayerCell(i)
		cell := &st.cells[i]
		cell.addr, cell.proto = "", ""
		cell.sourceID, cell.sourceName, cell.sourceAddr = "", "", ""
	}
	st.split, st.active, st.audioFocus = split, 0, -1
	if g := a.groupByID(l.GroupID); g != nil {
		a.lib.groupID = g.ID
		a.lib.sources = a.groupSources(g.ID, a.lib.keyword)
	}
	for i := 0; i < split && i < len(slots); i++ {
		if slots[i] == "" {
			continue
		}
		if src, err := a.lib.lib.GetSource(context.Background(), slots[i]); err == nil {
			a.bindCellSource(i, src)
		}
	}
	focus := -1
	for i := 0; i < split; i++ {
		if st.cells[i].sourceID != "" {
			focus = i
			break
		}
	}
	st.audioFocus = focus
	a.playerFocusAudio()
	a.savePrefs()
	a.refreshMenu()
	a.invalidate()
}
