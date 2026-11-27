// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

// langEntries is the 语言 menu's own list, a top-level family beside 外观: the
// language is how the interface reads, not how it is painted. 跟随系统 means the
// OS decides until the operator names a language.
func (a *App) langEntries() []menuEntry {
	items := make([]menuEntry, 0, len(langModes))
	for _, m := range langModes {
		m := m
		items = append(items, a.entry(T(m.labelID), "", a.langMode() == m.value, false, func() {
			a.setLangMode(m.value)
		}))
	}
	return items
}
