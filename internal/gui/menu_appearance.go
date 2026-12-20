// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import "strconv"

func (a *App) styleEntries() []menuEntry {
	mode := a.themeMode()
	// The two view switches sit on top: they act on the whole appearance, so the
	// colour and size pickers below read as their detail.
	items := []menuEntry{
		iconOn(a.entry(T("menu.remember"), "", a.remember, false, a.toggleRemember), "pin"),
		entryIcon("refresh", T("menu.resetDefaults"), "", a.resetDefaultView),
		menuSep(),
		heading(T("menu.appearance")),
	}
	for _, m := range themeModes {
		m := m
		items = append(items, iconOn(a.entry(T(m.labelID), "", mode == m.value, false, func() {
			a.setThemeMode(m.value)
		}), m.icon))
	}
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

// themeMode is what the style menu ticks: the stored preference, so 跟随系统
// stays ticked while the resolved mode may be light or dark.
func (a *App) themeMode() string {
	for _, m := range themeModes {
		if m.value == a.themePref {
			return m.value
		}
	}
	return "system"
}

// effectiveMode is the mode actually painted: a following-system preference
// resolves through the OS appearance the view read this pass, and the three
// colour looks paint themselves as chosen.
func (a *App) effectiveMode() string {
	switch a.themePref {
	case "cinema", "cinema-light", "red", "yellow", "cyan", "lacquer", "paper":
		return a.themePref
	}
	if a.dark {
		return "cinema"
	}
	return "cinema-light"
}

func (a *App) setThemeMode(mode string) {
	valid := false
	for _, m := range themeModes {
		if m.value == mode {
			valid = true
			break
		}
	}
	if !valid {
		return
	}
	a.themePref = mode
	a.themeManual = mode != "system"
	if mode != "system" {
		// Every appearance but 浅色 is a dark canvas, and it reads as dark to the
		// parts that only ask light or dark, as 多画面全屏's exit hint does.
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
