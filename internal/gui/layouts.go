// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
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

func (a *App) layoutSaveView() {
	dialogCard(a.closeLayoutSave, 420, func() {
		ui.Column().Children(func() {
			dialogHeader(T("layouts.save"), T("layouts.saveSub"), 420, a.closeLayoutSave)
			ui.Column().Style(s.Padding(14), s.Gap(10)).Children(func() {
				ui.Text(T("layouts.saveDesc")).
					Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				dialogInput(&a.layoutName, T("layouts.name"), a.saveCurrentLayout)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.layoutErr != "" {
					// TODO(mygo 1.0): .TextColor(colors().danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(a.layoutErr).Style(s.FontSize(12), s.TextColor(colors().danger))
				}
			})
			dialogFooter(func() {
				dialogButton(T("common.cancel"), a.closeLayoutSave)
				dialogPrimaryButton(T("common.save"), a.saveCurrentLayout)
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

func (a *App) layoutManageView() {
	dialogCard(a.closeLayoutManage, 460, func() {
		ui.Column().Style(s.Height(dialogHeight(420))).Children(func() {
			dialogHeader(T("layouts.manage"), T("layouts.manageSub"), 460, a.closeLayoutManage)
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(a.layouts) == 0 {
						ui.Row().Style(s.Width(s.Fill), s.Padding(14, 12), s.Justify(s.Center)).Children(func() {
							ui.Text(T("menu.noLayouts")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					for _, l := range a.layouts {
						l := l
						a.layoutManageRow(l)
					}
				})
			})
			dialogFooter(func() {
				dialogPrimaryButton(T("common.ok"), a.closeLayoutManage)
			})
		})
	})
}

func (a *App) layoutManageRow(l data.Layout) {
	row := ui.Row().Style(s.Width(s.Fill), s.Height(26), s.Padding(0, 8), s.Gap(8), s.Align(s.Center), s.Radius(2))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row = row.Background(s.Palette.SurfaceHover)
	}
	row.Children(func() {
		ui.Text(l.Name).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
		ui.Textf(T("menu.splitN"), l.Split).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
		// Every scene stays reachable here even when the 媒体 menu lists only the
		// newest few, so the manager loads as well as prunes.
		a.gmMini(T("common.load"), false, func() {
			a.closeLayoutManage()
			a.loadLayoutByID(l.ID)
		})
		a.gmMini(T("common.delete"), true, func() { a.askDeleteLayout(l.ID, l.Name) })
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
