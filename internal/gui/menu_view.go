// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"strconv"
	"time"

	"github.com/egoist/mygo"

	"github.com/xukongzangpusa/cundi/pkg/conf"
)

// viewEntries is the 视图 menu: split, panels, focus and patrol.
func (a *App) viewEntries() []menuEntry {
	// 播放模式 leads the menu: it is the one switch an operator reaches for
	// while watching, not a layout tweak buried at the bottom.
	items := make([]menuEntry, 0, len(playerSplits)+12)
	items = append(items,
		iconOn(a.entry(T("menu.playerMode"), "Ctrl+Shift+P", a.bareMode, false, a.toggleBareMode), "player"),
		menuSep(),
		heading(T("menu.split")),
	)
	for _, n := range playerSplits {
		n := n
		items = append(items, a.entry(strconv.Itoa(n)+T("frag.splitSuffix"), strconv.Itoa(indexOfSplit(n)+1), a.playerPage.split == n, false, func() {
			a.setPlayerSplit(n)
		}))
	}
	return append(items,
		menuSep(),
		iconOn(a.entry(T("library.playlist"), "", a.treeVisible.Peek(), false, a.toggleTreeVisible), "list"),
	)
}

// indexOfSplit is the 1-based shortcut digit the prototype prints beside each
// split.
func indexOfSplit(n int) int {
	for i, v := range playerSplits {
		if v == n {
			return i
		}
	}
	return 0
}

// toggleRemember switches 记住布局与外观. Turning it off puts the configured
// appearance, size and layout back at once, and from then on a start ignores
// the stored view instead of restoring it.
func (a *App) toggleRemember() {
	a.remember = !a.remember
	if !a.remember {
		a.applyDefaultView()
		a.toast(T("msg.rememberOff"))
	} else {
		a.toast(T("msg.rememberOn"))
	}
	a.savePrefs()
	a.refreshMenu()
	a.refreshAll()
}

// resetDefaultView is the 回到默认 row: it restores the configured appearance,
// size and layout without changing whether the view is remembered.
func (a *App) resetDefaultView() {
	a.applyDefaultView()
	a.savePrefs()
	a.toast(T("msg.defaultsRestored"))
}

// DefaultWindowSize is the outer window size the build opens with, in DIPs: it
// is used when nothing is remembered and by 外观 → 回到默认.
func DefaultWindowSize() (int, int) {
	return 800, 520
}

// applyDefaultView restores the appearance, interface size and panel layout the
// build starts with. The library's contents, the selected group and the saved
// layout snapshots are not part of that view, so they stay untouched.
func (a *App) applyDefaultView() {
	d := a.defaultUI
	a.themePref = normalTheme(d.Theme)
	if a.themePref == "system" {
		a.themePref = "cinema"
	}
	a.themeManual = false
	a.themeExplicit = false
	a.dark = darkMode(a.themePref)
	a.cfg.UI.Theme = a.themePref
	a.scale = "normal"
	a.scaleCustom = defaultScaleCustom
	// The play list stays on the right; the view menu no longer moves it.
	a.cfg.UI.TreeRight = true
	a.cfg.UI.ListMode = d.ListMode
	a.cfg.UI.PatrolInterval = d.PatrolInterval
	if a.cfg.UI.PatrolInterval.D() <= 0 {
		a.cfg.UI.PatrolInterval = conf.Duration(30 * time.Second)
	}
	a.patrolLeft = a.patrolSeconds()
	a.patrolAt = time.Now()
	// 播放列表只有树形分组一种呈现，存档里的 list_mode 不再读取。
	a.lib.mode = "tree"
	a.lib.manageSize = pageSizeOption(d.PageSize)
	a.lib.width = defaultTreeWidth
	a.toolbarVisible = true
	a.treeVisible.Set(false)
	a.libWidth.Set(float32(defaultTreeWidth))
	a.resetPanel()
	if a.patrolLeftSig != nil {
		a.patrolLeftSig.Set(a.patrolLeft)
	}
	a.setPlayerSplit(defaultPlayerSplit)
	// 回到默认 is the whole view, the window's size included: forgetting the
	// remembered size is what makes the next start open at the default too.
	a.resetWindowSize()
	a.syncTheme()
	a.refreshMenu()
	a.refreshAll()
}

// resetWindowSize puts the window back to the size the build opens with, in the
// place it already stands, and forgets the remembered size. The view's own size
// is recorded again on the next frame, so the default is what is remembered.
func (a *App) resetWindowSize() {
	a.winWidth, a.winHeight = 0, 0
	w := a.win
	if w == nil || w.IsMaximized() || w.IsFullScreen() {
		return
	}
	b := w.Bounds()
	width, height := DefaultWindowSize()
	w.SetBounds(mygo.Rectangle{X: b.X, Y: b.Y, Width: width, Height: height})
}
