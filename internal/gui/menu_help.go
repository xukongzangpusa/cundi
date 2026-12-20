// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

func (a *App) helpEntries() []menuEntry {
	return []menuEntry{
		entryIcon("key", T("help.menuItem"), "F1", func() { a.helpOpen = true; a.touchDialogs() }),
		entryIcon("external", T("about.contact"), "", func() { a.contactOpen = true; a.touchDialogs() }),
		menuSep(),
		entryIcon("player", T("about.title"), "", func() { a.aboutOpen = true; a.touchDialogs() }),
	}
}
