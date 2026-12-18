// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import "fmt"

// menuSceneLimit is how many saved scenes the 媒体 menu lists inline. Beyond it
// the drop-down would grow past the window, so the rest stay in 管理场景, where
// every row can be loaded.
const menuSceneLimit = 3

// mediaEntries also carries the layout snapshots: a header and one row per saved
// layout, so the operator restores a shift layout in one click.
func (a *App) mediaEntries() []menuEntry {
	items := []menuEntry{
		entryIcon("folder", T("menu.openLocalFile"), "Ctrl+O", a.openLocalFiles),
		entryIcon("list", T("menu.openManyFiles"), "", func() { a.openImportFiles(-1) }),
		entryIcon("live", T("menu.openStream"), "Ctrl+I", func() { a.openImport(-1) }),
		entryIcon("camera", T("menu.openGB28181"), "", func() { a.openGB28181Stream() }),
		entryIcon("edit", T("menu.newStream"), "", func() { a.openSourceEditor("") }),
		entryIcon("devlist", T("menu.manage"), "", a.openManage),
		entryIcon("refresh", T("menu.carouselManage"), "", a.openCarousel),
		menuSep(),
	}
	if len(a.layouts) == 0 {
		items = append(items, heading(T("menu.loadLayout")), a.entry(T("menu.noLayouts"), "", false, true, nil))
	} else {
		items = append(items, heading(T("menu.loadLayout")))
		shown := a.layouts
		if len(shown) > menuSceneLimit {
			shown = shown[:menuSceneLimit]
		}
		for _, l := range shown {
			l := l
			items = append(items, a.entry(l.Name, "", false, false, func() { a.loadLayoutByID(l.ID) }))
		}
		if rest := len(a.layouts) - len(shown); rest > 0 {
			items = append(items, entryIcon("list", fmt.Sprintf(T("menu.moreScenes"), rest), "", a.openLayoutManage))
		}
	}
	items = append(items,
		entryIcon("list", T("menu.manageLayouts"), "", a.openLayoutManage),
		entryIcon("download", T("menu.saveLayout"), "", a.openLayoutSave),
		entryIcon("folder", T("menu.recordDir"), "", a.openRecordDirDialog),
		menuSep(),
		entryIcon("power", T("menu.quit"), "Alt+F4", func() {
			if a.win != nil {
				a.win.Close()
			}
		}),
	)
	return items
}
