// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import "strconv"

func (a *App) styleEntries() []menuEntry {
	mode := a.themeMode()
	items := []menuEntry{
		iconOn(a.entry(T("menu.remember"), "", a.remember, false, a.toggleRemember), "pin"),
		entryIcon("refresh", T("menu.resetDefaults"), "", a.resetDefaultView),
		menuSep(),
		heading(T("theme.menuLabel")),
	}
	// Keep the drop-down short: only the three defaults are listed inline. All
	// named and coloured palettes live in one picker with previews and groups.
	for _, m := range themeModes {
		if m.group != themeGroupDefault {
			continue
		}
		m := m
		label := themeOptionTitle(m.value)
		items = append(items, iconOn(a.entry(label, "", mode == m.value, false, func() {
			a.setThemeMode(m.value)
		}), m.icon))
	}
	moreHint := ""
	moreChecked := false
	if opt, ok := themeOptionFor(mode); ok && opt.group != themeGroupDefault {
		moreHint = themeOptionTitle(mode)
		moreChecked = true
	}
	items = append(items, iconOn(a.entry(T("theme.more"), moreHint, moreChecked, false, a.openThemeDialog), "palette"))
	items = append(items, menuSep(), heading(T("menu.interfaceScale")))
	for _, m := range scaleModes {
		m := m
		items = append(items, a.entry(T(m.labelID), "", a.scale == m.value, false, func() {
			a.setScale(m.value)
		}))
	}
	hint := ""
	if a.scale == "custom" {
		hint = strconv.Itoa(int(a.scaleCustom+0.5)) + "%"
	}
	items = append(items, iconOn(a.entry(T("menu.custom"), hint, a.scale == "custom", false, a.openScaleDialog), "edit"))
	return items
}

// themeMode is what the style menu ticks: the committed preference, not an
// unconfirmed preview inside the theme picker.
func (a *App) themeMode() string {
	if knownThemeMode(a.themePref) {
		return a.themePref
	}
	return "cinema"
}

// effectiveMode is the mode currently painted. While the theme dialog is open
// a preview draft takes precedence without touching themePref or preferences.
func (a *App) effectiveMode() string {
	pref := a.themePref
	if a.themeOpen && knownThemeMode(a.themeDraft) {
		pref = a.themeDraft
	}
	if pref != "system" && knownThemeMode(pref) {
		return pref
	}
	if a.dark {
		return "cinema"
	}
	return "cinema-light"
}

func (a *App) setThemeMode(mode string) {
	switch mode {
	case "light":
		mode = "cinema-light"
	case "dark", "black":
		mode = "cinema"
	}
	if !knownThemeMode(mode) {
		return
	}
	a.themePref = mode
	a.themeManual = mode != "system"
	a.themeExplicit = true
	if mode != "system" {
		a.dark = darkMode(mode)
	}
	a.cfg.UI.Theme = mode
	a.savePrefs()
	a.syncTheme()
	a.refreshMenu()
	a.refreshAll()
}

// zoomFactor is the current interface scale; unknown values fall back to 适中.
func (a *App) zoomFactor() float32 {
	if a.scale == "custom" {
		p := a.scaleCustom
		if p < 80 {
			p = 80
		}
		if p > 200 {
			p = 200
		}
		return p / 100
	}
	for _, m := range scaleModes {
		if m.value == a.scale {
			return m.factor
		}
	}
	return 1.15
}

// setScale picks one of the three interface sizes. The view hands the factor to
// SetZoom, which rebuilds the frame at the new size.
func (a *App) setScale(value string) {
	for _, m := range scaleModes {
		if m.value != value {
			continue
		}
		a.scale = value
		a.savePrefs()
		a.refreshMenu()
		a.zoom.Set(a.zoomFactor())
		a.refreshAll()
		return
	}
}
