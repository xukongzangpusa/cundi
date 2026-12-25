// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/buildinfo"
	"github.com/xukongzangpusa/cundi/internal/data"
	"github.com/xukongzangpusa/cundi/pkg/conf"
)

// restart rebuilds the player on the same sqlite file, which is what a restart
// does: preferences, groups and layouts must all come back from the database.
func (l *libraryApp) restart(t *testing.T) *App {
	t.Helper()
	return newTestPlayer(conf.DefaultPlayer(), Store{
		Sources:  data.NewSourceDAO(l.db),
		Groups:   data.NewGroupDAO(l.db),
		Settings: data.NewSettingDAO(l.db),
		Layouts:  data.NewLayoutDAO(l.db),
	})
}

// TestInterfaceScale checks the three 外观 sizes: choosing 更大 zooms the whole
// view, ticks its menu entry and survives a restart.
func TestInterfaceScale(t *testing.T) {
	l := newLibraryApp(t)
	l.setScale("large")
	if got := l.zoomFactor(); got != 1.3 {
		t.Fatalf("zoom = %v, want 1.3", got)
	}
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("播放列表") {
		t.Fatalf("scaled view lost the play list\ntexts: %v", tt.Texts())
	}
	shot(t, tt, "scale-large")
	labels := map[string]bool{}
	checked := false
	for _, grp := range l.menuBar() {
		for _, it := range grp.items {
			if it.label == "更小" || it.label == "适中" || it.label == "更大" {
				labels[it.label] = true
			}
			if it.label == "更大" {
				checked = it.checked
			}
		}
	}
	if len(labels) != 3 || !checked {
		t.Fatalf("scale menu = %v, 更大 ticked = %v", labels, checked)
	}
	r := l.restart(t)
	if r.scale != "large" || r.zoomFactor() != 1.3 {
		t.Fatalf("restarted scale = %q (%v), want large (1.3)", r.scale, r.zoomFactor())
	}
}

// TestCustomScale checks the 自定义 level: its percentage drives SetZoom, the
// menu shows it ticked with the value, and a restart restores it.
func TestCustomScale(t *testing.T) {
	l := newLibraryApp(t)
	l.scale, l.scaleCustom = "custom", 130
	l.savePrefs()
	tt := ui.NewTester(l.View, 1120, 700)
	tt.Frame()
	if got := l.zoomFactor(); got != 1.3 {
		t.Fatalf("custom zoom = %v, want 1.3", got)
	}
	checked, hint := false, ""
	for _, grp := range l.menuBar() {
		for _, it := range grp.items {
			if it.label == "自定义…" {
				checked, hint = it.checked, it.shortcut
			}
		}
	}
	if !checked || hint != "130%" {
		t.Fatalf("自定义 entry checked = %v, hint = %q", checked, hint)
	}
	l.openScaleDialog()
	tt.Frame()
	if !tt.HasText("自定义界面缩放") || !tt.HasText("应用") {
		t.Fatalf("custom dialog missing\ntexts: %v", tt.Texts())
	}
	shot(t, tt, "scale-custom")
	l.closeScaleDialog()
	r := l.restart(t)
	if r.scale != "custom" || r.zoomFactor() != 1.3 || r.scaleCustom != 130 {
		t.Fatalf("restarted custom = %q %.0f%%", r.scale, r.scaleCustom)
	}
}

// TestRememberViewSwitch covers 外观 → 记住布局与外观 and 回到默认. With the switch
// on (the default) a start restores the stored view; switching it off puts the
// configured defaults back at once and keeps them on the next start; 回到默认
// restores them without touching the switch.
func TestRememberViewSwitch(t *testing.T) {
	l := newLibraryApp(t)
	style := l.menuBar()[3].items
	entry := findMenuItem(style, "记住布局与外观")
	if entry == nil || !entry.checked || entry.onClick == nil {
		t.Fatalf("记住布局与外观 = %+v", entry)
	}
	if reset := findMenuItem(style, "回到默认"); reset == nil || reset.disabled || reset.onClick == nil {
		t.Fatal("回到默认 is not live")
	}

	l.setPlayerSplit(9)
	l.setThemeMode("cinema-light")
	l.setScale("large")
	l.lib.width = 360
	l.toggleRemember()
	if l.remember {
		t.Fatal("switch stayed on")
	}
	if l.playerPage.split != defaultPlayerSplit ||
		l.themeMode() != "cinema" || l.scale != "normal" {
		t.Fatalf("defaults = split %d, %s, %s",
			l.playerPage.split, l.themeMode(), l.scale)
	}
	if !l.toolbarVisible || l.treeVisible.Peek() || !l.cfg.UI.TreeRight {
		t.Fatalf("panels = toolbar %v, tree %v, right %v",
			l.toolbarVisible, l.treeVisible.Peek(), l.cfg.UI.TreeRight)
	}
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	shot(t, tt, "remember-off")

	restarted := l.restart(t)
	t.Cleanup(restarted.Stop)
	if restarted.remember {
		t.Fatal("restart turned memorising back on")
	}
	if restarted.playerPage.split != defaultPlayerSplit || restarted.scale != "normal" {
		t.Fatalf("restart = split %d, %s", restarted.playerPage.split, restarted.scale)
	}

	// Turning the switch back on and hitting 回到默认 works without a restart.
	restarted.toggleRemember()
	restarted.setThemeMode("cinema-light")
	restarted.setScale("large")
	restarted.setPlayerSplit(16)
	restarted.resetDefaultView()
	if restarted.playerPage.split != defaultPlayerSplit ||
		restarted.themeMode() != "cinema" || restarted.scale != "normal" {
		t.Fatalf("回到默认 left split %d, %s, %s",
			restarted.playerPage.split, restarted.themeMode(), restarted.scale)
	}
}

// TestDefaultTheme: the profile ships with the 深色 look.
func TestDefaultTheme(t *testing.T) {
	l := newLibraryApp(t)
	if l.themeMode() != "cinema" || l.effectiveMode() != "cinema" {
		t.Fatalf("appearance = %s/%s, want cinema", l.themeMode(), l.effectiveMode())
	}
	if l.WindowBackground() == "" {
		t.Fatal("window background is empty; the first paint would flash")
	}
}

// TestColorLooks: 朱漆/黑金/松石/漆黑/纸面 resolve to their own tokens,
// read as their own light-or-dark to the switches, and survive a canonicalizing
// round trip.
func TestColorLooks(t *testing.T) {
	for _, name := range []string{"red", "yellow", "cyan", "lacquer", "paper"} {
		if got := normalTheme(name); got != name {
			t.Fatalf("normalTheme(%s) = %s", name, got)
		}
		l := lookFor(name)
		if l.accent == looks["cinema"].accent || l.bg == "" {
			t.Fatalf("%s look not resolved: %+v", name, l)
		}
		a := newLibraryApp(t)
		a.setThemeMode(name)
		if a.themeMode() != name || a.effectiveMode() != name || a.dark != darkMode(name) {
			t.Fatalf("%s: mode %s effective %s dark %v", name, a.themeMode(), a.effectiveMode(), a.dark)
		}
		if a.cfg.UI.Theme != name {
			t.Fatalf("%s: prefs stored %s", name, a.cfg.UI.Theme)
		}
	}
}

// TestColourLooksShareOneHue guards what makes a dyed window read as lacquer
// instead of as paint. A hue spread over a window goes muddy the moment it is
// mixed with neutral grey, so the three looks are built the other way round:
// every dark surface sits on one hue, the ramp climbs in brightness rather than
// wandering in colour, and the stage is the canvas recessed a step darker. Break
// any of those and the window stops reading as one object.
func TestColourLooksShareOneHue(t *testing.T) {
	surfaces := []struct{ field, hex string }{}
	for _, name := range []string{"red", "yellow", "cyan"} {
		l := lookFor(name)
		if !l.tinted() {
			t.Fatalf("%s does not sign itself, so nothing tells it from 深色", name)
		}
		if l.stage == "" || l.bar == "" {
			t.Fatalf("%s has no stage or no chrome strip: the dye stops at the panel edge", name)
		}
		surfaces = surfaces[:0]
		surfaces = append(surfaces,
			struct{ field, hex string }{"bar", l.bar},
			struct{ field, hex string }{"stage", l.stage},
			struct{ field, hex string }{"bg", l.bg},
			struct{ field, hex string }{"surface", l.surface},
			struct{ field, hex string }{"surfaceHover", l.surfaceHover},
			struct{ field, hex string }{"surfacePressed", l.surfacePressed},
		)
		base := hueOf(l.bg)
		for _, s := range surfaces {
			if d := hueGap(hueOf(s.hex), base); d > 8 {
				t.Errorf("%s %s = %s sits %.0f° off the canvas hue %.0f°: two pigments, not one",
					name, s.field, s.hex, d, base)
			}
		}
		// A selection is an accent wash mixed over a panel, so it is allowed to
		// lean toward the pigment; it is only checked for not being a foreign hue.
		selHex := fmt.Sprintf("#%02x%02x%02x", l.sel.R, l.sel.G, l.sel.B)
		if d := hueGap(hueOf(selHex), base); d > 20 && hueGap(hueOf(selHex), hueOf(l.accent)) > 20 {
			t.Errorf("%s selection = %s belongs to neither the canvas nor the accent", name, selHex)
		}
		// The ramp has to climb: a pressed face darker than its rest state reads
		// as a hole rather than a press.
		ramp := []struct{ field, hex string }{
			{"bg", l.bg}, {"surface", l.surface},
			{"surfaceHover", l.surfaceHover}, {"surfacePressed", l.surfacePressed},
		}
		for i := 1; i < len(ramp); i++ {
			if luminance(ramp[i].hex) <= luminance(ramp[i-1].hex) {
				t.Errorf("%s %s = %s is not lighter than %s = %s",
					name, ramp[i].field, ramp[i].hex, ramp[i-1].field, ramp[i-1].hex)
			}
		}
		if luminance(l.stage) >= luminance(l.bg) {
			t.Errorf("%s stage = %s is not recessed below the canvas %s", name, l.stage, l.bg)
		}
		// A panel lifted past this stops being chrome and becomes a coloured slab.
		if lum := luminance(l.surface); lum > 0.16 {
			t.Errorf("%s surface = %s, luminance %.3f: a panel this light is a slab", name, l.surface, lum)
		}
		if chroma(l.accent) < 90 {
			t.Errorf("%s accent = %s is too grey to be the look's one pigment", name, l.accent)
		}
		if l.danger == l.accent {
			t.Errorf("%s paints danger and accent the same, so a failure reads as a control", name)
		}
	}
	if l := lookFor("cinema"); l.tinted() || l.stage != "" || l.bar != "" {
		t.Error("深色 must stay uncoloured: no dye, no stage, no strip")
	}
	// 浅色 is still the light appearance: it says so in the data, so the parts
	// that only ask light or dark do not have to read its name. It paints paper
	// on its empty stage — the one appearance whose slot is not black — but it
	// stays uncoloured and unframed.
	light := lookFor("cinema-light")
	if !light.light || light.tinted() || light.bar != "" {
		t.Errorf("浅色 = %+v: want a light look with no colour flag and no strip", light)
	}
	if light.stage == "" {
		t.Error("浅色 has no stage: an empty window would paint a black hole in a white frame")
	} else {
		if lum := luminance(light.stage); lum < 0.5 {
			t.Errorf("浅色 stage = %s, luminance %.3f: paper cannot be this dark", light.stage, lum)
		}
		if luminance(light.stage) >= luminance(light.bg) {
			t.Errorf("浅色 stage = %s is not recessed below the canvas %s", light.stage, light.bg)
		}
	}
}

// TestAddedLooks pins the two appearances the proposal added: 漆黑 a dark
// lacquer with a gold pigment, 纸面 a light paper with a bronze one. Both
// carry the wash, track, tick and watermark tokens the dock and the corner
// brackets read, so the new chrome works on them as on the five older looks.
func TestAddedLooks(t *testing.T) {
	lac := lookFor("lacquer")
	if lac.light || !lac.tinted() || lac.stage == "" {
		t.Errorf("漆黑 = %+v: want a dark tinted look with a recessed stage", lac)
	}
	if chroma(lac.accent) < 90 {
		t.Errorf("漆黑 accent = %s is too grey for lacquer gold", lac.accent)
	}
	pap := lookFor("paper")
	if !pap.light || pap.stage == "" {
		t.Errorf("纸面 = %+v: want a light look with a paper stage", pap)
	}
	if luminance(pap.stage) < 0.5 || luminance(pap.stage) >= luminance(pap.bg) {
		t.Errorf("纸面 stage = %s: paper must stay light and recessed", pap.stage)
	}
	for name, l := range map[string]look{"lacquer": lac, "paper": pap} {
		if l.sel.A == 0 || l.trkbg.A == 0 || l.tick.A == 0 || l.wm <= 0 {
			t.Errorf("%s misses the dock/bracket tokens: %+v", name, l)
		}
		if normalTheme(name) != name {
			t.Errorf("%s does not survive normalTheme", name)
		}
	}
}

// chroma is the distance between a colour's strongest and weakest channel, 0 for
// a neutral grey. It is the cheap way to ask whether a dark canvas has a cast.
func chroma(hex string) int {
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); err != nil {
		return 0
	}
	hi, lo := max(r, g, b), min(r, g, b)
	return hi - lo
}

// hueOf is a #rrggbb colour's hue in degrees, 0 red through 360.
func hueOf(hex string) float64 {
	var r, g, b float64
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); err != nil {
		return 0
	}
	hi, lo := max(r, g, b), min(r, g, b)
	if hi == lo {
		return 0
	}
	d := hi - lo
	var h float64
	switch hi {
	case r:
		h = (g - b) / d
		if h < 0 {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60
}

// hueGap is the distance between two hues on the colour wheel, 0 to 180.
func hueGap(a, b float64) float64 {
	d := math.Abs(a - b)
	if d > 180 {
		d = 360 - d
	}
	return d
}

// luminance is the perceived brightness of a #rrggbb colour, 0 black to 1 white.
func luminance(hex string) float64 {
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); err != nil {
		return 1
	}
	return (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255
}

// TestPreferencesSurviveRestart: split, appearance, panel visibility, width, side
// and tree state are all written to AppSetting and read back by the next start.
func TestPreferencesSurviveRestart(t *testing.T) {
	l := newLibraryApp(t)
	l.setPlayerSplit(9)
	l.playerPage.active = 5
	l.setThemeMode("cinema-light")
	l.lib.width = 360
	l.lib.open[data.GroupAllID] = false
	l.lib.open[data.GroupRecentID] = false
	l.toggleBareMode()
	l.savePrefs()
	// Headless (no window) flushPrefs writes on the next view pass.
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()

	restarted := l.restart(t)
	t.Cleanup(restarted.Stop)
	if restarted.playerPage.split != 9 {
		t.Errorf("split = %d, want 9", restarted.playerPage.split)
	}
	if restarted.playerPage.active != 5 {
		t.Errorf("picked window = %d, want 5", restarted.playerPage.active)
	}
	if restarted.themePref != "cinema-light" || restarted.effectiveMode() != "cinema-light" {
		t.Errorf("theme = %s/%s, want cinema-light", restarted.themePref, restarted.effectiveMode())
	}
	if !restarted.cfg.UI.TreeRight {
		t.Error("play list came back on the left, want the fixed right side")
	}
	if restarted.lib.width != 360 {
		t.Errorf("panel width = %v, want 360", restarted.lib.width)
	}
	if restarted.lib.open[data.GroupAllID] {
		t.Error("tree open state was not restored")
	}
	if restarted.lib.open[data.GroupRecentID] {
		// Only the seeded default may be forced open; a stored false must stick.
		t.Error("recent group defaulted open over the stored state")
	}
	if !restarted.bareMode {
		t.Error("播放模式 did not come back after a restart")
	}
}

// TestWatermarkAppearsOnPlaceholders: a slot without a picture shows the brand
// mark, and it shrinks as the grid gets denser.
func TestWatermarkAppearsOnPlaceholders(t *testing.T) {
	a := playerPage()
	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("Cundi") {
		t.Fatalf("no watermark on the empty wall\ntexts: %v", tt.Texts())
	}
	if watermarkSize(1) <= watermarkSize(64) {
		t.Error("watermark does not shrink with the split")
	}
	if watermarkSize(4) != 56 || watermarkSize(64) != 13 {
		t.Errorf("watermark sizes = %v/%v, want 56/13", watermarkSize(4), watermarkSize(64))
	}
}

// TestAppearanceRepaintsPanelsAndPanelsResize: the play list open paints the
// two-column layout (wall, list) — the events stand in 流信息's own window — and
// the draggable divider keeps the panel inside its clamps.
func TestAppearanceRepaintsPanelsAndPanelsResize(t *testing.T) {
	l := newLibraryApp(t)
	l.addEvent(eventWarn, 0, "窗口 1 · 大堂：开始第 1 次重连")
	l.lib.width = 300

	tt := ui.NewTester(l.View, 1400, 900)
	tt.Frame()
	for _, want := range []string{"播放列表", "全部", "Cundi"} {
		if !tt.HasText(want) {
			t.Errorf("two-column layout missing %q", want)
		}
	}
	if tt.HasText("开始第 1 次重连") {
		t.Error("the wall still draws the event ring beside the pictures")
	}
	shot(t, tt, "theme-cinema")

	ev := ui.NewTester(l.infoWindowView, 820, 600)
	l.streamInfo.tab = infoTabEvents
	ev.Frame()
	for _, want := range []string{"事件", "开始第 1 次重连"} {
		if !ev.HasText(want) {
			t.Errorf("流信息 event tab missing %q", want)
		}
	}
	shot(t, ev, "theme-cinema-events")

	if got := clampPanelWidth(50); got != panelMinWidth {
		t.Errorf("clamp(50) = %v, want %v", got, panelMinWidth)
	}
	if got := clampPanelWidth(999); got != panelMaxWidth {
		t.Errorf("clamp(999) = %v, want %v", got, panelMaxWidth)
	}
}

// TestInspectorPeersRepaintEveryLook: 分组管理 and 流信息 are peer windows now,
// so every built-in appearance must paint them from its own tokens — the band,
// the panes and the refresh strip — without falling back to a dialog scrim.
func TestInspectorPeersRepaintEveryLook(t *testing.T) {
	for _, opt := range themeModes {
		name := opt.value
		l := newLibraryApp(t)
		l.setThemeMode(name)
		l.openManage()
		l.openStreamInfo(0)

		mt := ui.NewTester(l.manageWindowView, 880, 640)
		mt.Frame()
		for _, want := range []string{"分组管理", "全部视频源"} {
			if !mt.HasText(want) {
				t.Errorf("%s manage window missing %q\ntexts: %v", name, want, mt.Texts())
			}
		}
		it := ui.NewTester(l.infoWindowView, 820, 600)
		it.Frame()
		for _, want := range []string{"流信息", "自动刷新", "视频"} {
			if !it.HasText(want) {
				t.Errorf("%s info window missing %q\ntexts: %v", name, want, it.Texts())
			}
		}
	}
}

// TestHelpContactAboutDialogs: the three static dialogs list the real shortcuts
// and the product's contact details.
func TestHelpContactAboutDialogs(t *testing.T) {
	l := newLibraryApp(t)
	tt := ui.NewTester(l.View, 1400, 900)

	l.helpOpen = true
	l.refreshAll()
	tt.Frame()
	for _, want := range []string{"使用说明", "声音只有一个出口", "Ctrl + L", "Ctrl + I", "F1", "右键", "快捷键"} {
		if !tt.HasText(want) {
			t.Errorf("help missing %q", want)
		}
	}
	shot(t, tt, "help")
	l.helpOpen = false

	l.contactOpen = true
	l.refreshAll()
	tt.Frame()
	// 联系我们 carries one address and one WeChat, nothing else: the website and
	// the phone number it used to list were placeholders nobody could reach.
	for _, want := range []string{"联系我们", "Cundi 播放器", "459685578@qq.com", "xukongzangpusa141319", "微信"} {
		if !tt.HasText(want) {
			t.Errorf("contact missing %q", want)
		}
	}
	for _, gone := range []string{"www.cundi.com", "support@cundi.com", "400-000-0000", "v0.3"} {
		if tt.HasText(gone) {
			t.Errorf("contact still shows %q", gone)
		}
	}
	l.contactOpen = false

	l.aboutOpen = true
	l.refreshAll()
	tt.Frame()
	for _, want := range []string{"关于 Cundi 播放器", buildinfo.String(), "xukongzangpusa", "459685578@qq.com"} {
		if !tt.HasText(want) {
			t.Errorf("about missing %q", want)
		}
	}
	shot(t, tt, "about")
}

// TestLayoutSaveAndLoad: a snapshot keeps the split and each slot's source, and
// loading it restores both even after the wall changed.
func TestLayoutSaveAndLoad(t *testing.T) {
	l := newLibraryApp(t)
	a := l.addSource(t, "大堂", "http://127.0.0.1/a.flv")
	b := l.addSource(t, "车库", "http://127.0.0.1/b.flv")
	l.reloadLibrary()
	l.setPlayerSplit(9)
	l.playerPage.cells[0].sourceID = a.ID
	l.playerPage.cells[5].sourceID = b.ID
	l.openLayoutSave()
	l.layoutName = "夜班"
	l.saveCurrentLayout()
	if len(l.layouts) != 1 || l.layouts[0].Name != "夜班" {
		t.Fatalf("layouts = %+v, want one named 夜班", l.layouts)
	}

	// Move the wall away from the snapshot.
	l.setPlayerSplit(1)
	l.playerPage.cells[0].sourceID = ""
	l.loadLayoutByID(l.layouts[0].ID)
	if l.playerPage.split != 9 {
		t.Errorf("split = %d after load, want 9", l.playerPage.split)
	}
	if l.playerPage.cells[0].sourceID != a.ID || l.playerPage.cells[5].sourceID != b.ID {
		t.Errorf("slots = %q/%q, want the saved sources",
			l.playerPage.cells[0].sourceID, l.playerPage.cells[5].sourceID)
	}

	restarted := l.restart(t)
	t.Cleanup(restarted.Stop)
	if len(restarted.layouts) == 0 {
		t.Fatal("restarted player lost its layouts")
	}
}

// TestLayoutDelete: the scene manager removes a snapshot only; the wall and the
// sources it points at stay as they are.
func TestLayoutDelete(t *testing.T) {
	l := newLibraryApp(t)
	a := l.addSource(t, "大堂", "http://127.0.0.1/a.flv")
	l.reloadLibrary()
	l.setPlayerSplit(4)
	l.playerPage.cells[0].sourceID = a.ID
	l.openLayoutSave()
	l.layoutName = "白班"
	l.saveCurrentLayout()
	if len(l.layouts) != 1 {
		t.Fatalf("layouts = %+v, want one saved", l.layouts)
	}

	l.openLayoutManage()
	tt := ui.NewTester(l.View, 900, 600)
	tt.Frame()
	shot(t, tt, "layouts-manage")
	l.askDeleteLayout(l.layouts[0].ID, "白班")
	l.confirmDelete()
	if len(l.layouts) != 0 {
		t.Fatalf("layouts = %+v, want none after delete", l.layouts)
	}
	if l.playerPage.cells[0].sourceID != a.ID {
		t.Errorf("deleting a scene changed the wall")
	}
}

// TestLayoutMenuListsThreeScenes: the 媒体 menu lists the newest three scenes and
// folds the rest into one row that opens 管理场景, so a long list never pushes
// the drop-down past the window.
func TestLayoutMenuListsThreeScenes(t *testing.T) {
	l := newLibraryApp(t)
	for i := 1; i <= 5; i++ {
		l.openLayoutSave()
		l.layoutName = fmt.Sprintf("场景%d", i)
		l.saveCurrentLayout()
	}
	var scenes []string
	more := ""
	for _, e := range l.mediaEntries() {
		if e.heading || e.separator {
			continue
		}
		switch {
		case strings.HasPrefix(e.label, "场景"):
			scenes = append(scenes, e.label)
		case strings.Contains(e.label, "还有"):
			more = e.label
		}
	}
	if len(scenes) != menuSceneLimit {
		t.Fatalf("menu lists %d scenes %v, want %d", len(scenes), scenes, menuSceneLimit)
	}
	if more != "还有 2 个场景…" {
		t.Fatalf("overflow row = %q, want 还有 2 个场景…", more)
	}
}

// TestLayoutManageLoadsScene: 管理场景 can load as well as prune, which is how a
// scene older than the menu's three stays reachable.
func TestLayoutManageLoadsScene(t *testing.T) {
	l := newLibraryApp(t)
	l.setPlayerSplit(4)
	l.openLayoutSave()
	l.layoutName = "早班"
	l.saveCurrentLayout()
	l.setPlayerSplit(9)
	l.openLayoutSave()
	l.layoutName = "夜班"
	l.saveCurrentLayout()

	l.setPlayerSplit(1)
	l.openLayoutManage()
	tt := ui.NewTester(l.View, 900, 600)
	tt.Frame()
	row, ok := tt.Find("夜班")
	if !ok {
		t.Fatalf("the saved scene is not listed: %v", tt.Texts())
	}
	// The row's 加载 sits beside its name; clicking that one must restore the
	// newest scene, the 9-split one.
	load, found := ui.Rect{}, false
	for _, in := range tt.AccessAll() {
		if in.Name == "加载" && in.Bounds.Y+in.Bounds.H > row.Y && in.Bounds.Y < row.Y+row.H {
			load, found = in.Bounds, true
			break
		}
	}
	if !found {
		t.Fatalf("the 夜班 row has no 加载 button (row %+v)", row)
	}
	tt.ClickAt(pt(load.X+load.W/2, load.Y+load.H/2))
	tt.Frame()
	if l.layoutManageOpen {
		t.Fatal("the manager stayed open after loading a scene")
	}
	if l.playerPage.split != 9 {
		t.Fatalf("split = %d after loading 夜班, want 9", l.playerPage.split)
	}
}

// TestAppIconIsPNG: the shell icon is a decodable PNG the window can set.
func TestAppIconIsPNG(t *testing.T) {
	raw := AppIcon()
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode icon: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 48 || b.Dy() != 48 {
		t.Errorf("icon = %v, want 48x48", b)
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Error("icon corner is opaque; want a transparent emblem")
	}
	if _, _, _, a := img.At(24, 8).RGBA(); a == 0 {
		t.Error("icon mark is transparent")
	}
}

// TestCarouselIntervalLivesInManager: the rotation switch and pause live in
// 轮播管理, not in a drop-down, so the deleted 视频 menu leaves no duplicate.
func TestCarouselIntervalLivesInManager(t *testing.T) {
	l := newLibraryApp(t)
	for _, g := range l.menuBar() {
		for _, it := range g.items {
			if it.label == T("menu.carouselInterval") || it.label == T("menu.startCarousel") ||
				it.label == T("menu.stopCarousel") {
				t.Fatalf("%s still sits in the %s menu", it.label, g.label)
			}
			for _, sec := range patrolIntervals {
				if it.label == strconv.Itoa(sec)+" 秒" {
					t.Fatalf("interval %s still sits in the %s menu", it.label, g.label)
				}
			}
		}
	}
	l.openCarousel()
	tt := ui.NewTester(l.carouselWindowView, 560, 640)
	tt.Frame()
	for _, sec := range patrolIntervals {
		if !tt.HasText(strconv.Itoa(sec) + " 秒") {
			t.Errorf("轮播管理 missing the %d s interval\ntexts: %v", sec, tt.Texts())
		}
	}
	l.setPatrolInterval(60)
	if got := l.patrolSeconds(); got != 60 {
		t.Errorf("patrol seconds = %d, want 60", got)
	}
}

// TestMenuHelpAndLayoutEnabled: the new menu entries are live rather than
// placeholders.
func TestMenuHelpAndLayoutEnabled(t *testing.T) {
	l := newLibraryApp(t)
	menu := l.menuBar()
	layout := findMenuItem(menu[0].items, "保存场景…")
	if layout == nil || layout.disabled || layout.onClick == nil {
		t.Fatal("保存场景… is not live")
	}
	for _, label := range []string{"使用说明与快捷键", "联系我们", "关于 Cundi 播放器"} {
		it := findMenuItem(menu[5].items, label)
		if it == nil || it.disabled || it.onClick == nil {
			t.Errorf("%s is not live", label)
		}
	}
	// 语言 is its own top-level family beside 外观: every row switches the
	// interface language for real.
	for _, label := range []string{"跟随系统", "简体中文", "English"} {
		it := findMenuItem(menu[4].items, label)
		if it == nil || it.disabled || it.onClick == nil {
			t.Errorf("language row %s is not live", label)
		}
	}
}

// TestDefaultAppearanceDarkMigratesLegacySystem: earlier builds defaulted to
// system and wrote "theme":"system" on unrelated preference saves. A fresh
// profile or one carrying that unmarked legacy value opens in 深色, while an
// explicit 跟随系统 choice still follows the OS after a restart.
func TestDefaultAppearanceDarkMigratesLegacySystem(t *testing.T) {
	l := newLibraryApp(t)
	// Seed exactly what an older build persisted when nothing was chosen.
	if _, err := data.NewSettingDAO(l.db).Save(context.Background(), `{"theme":"system","treeVisible":true}`); err != nil {
		t.Fatalf("seed legacy prefs: %v", err)
	}
	r := l.restart(t)
	t.Cleanup(r.Stop)
	if r.themeMode() != "cinema" || r.effectiveMode() != "cinema" || r.themePref != "cinema" || !r.dark {
		t.Fatalf("legacy system prefs should open in dark: mode=%q effective=%q pref=%q dark=%v",
			r.themeMode(), r.effectiveMode(), r.themePref, r.dark)
	}

	// A YAML seed of system with no stored preference also resolves to 深色.
	freshDB := newLibraryApp(t)
	cfg := conf.DefaultPlayer()
	cfg.UI.Theme = "system"
	seeded := newTestPlayer(cfg, Store{
		Sources:  data.NewSourceDAO(freshDB.db),
		Groups:   data.NewGroupDAO(freshDB.db),
		Settings: data.NewSettingDAO(freshDB.db),
	})
	t.Cleanup(seeded.Stop)
	if seeded.themePref != "cinema" {
		t.Fatalf("config seed system = themePref %q, want cinema", seeded.themePref)
	}

	// Explicit choice through the menu / picker survives restarts.
	r.setThemeMode("system")
	r.flushPrefs()
	explicit := l.restart(t)
	t.Cleanup(explicit.Stop)
	if explicit.themePref != "system" || !explicit.themeExplicit {
		t.Fatalf("explicit system lost across restart: pref=%q explicit=%v", explicit.themePref, explicit.themeExplicit)
	}

	// Theme picker confirmation of 跟随系统 is explicit too.
	l.themeOpen = true
	l.themeDraft = "system"
	l.confirmThemeDialog()
	l.flushPrefs()
	fromPicker := l.restart(t)
	t.Cleanup(fromPicker.Stop)
	if fromPicker.themePref != "system" {
		t.Fatalf("picker system pref = %q, want system", fromPicker.themePref)
	}

	// 回到默认 restores 深色 and persists that on restart.
	fromPicker.applyDefaultView()
	fromPicker.savePrefs()
	fromPicker.flushPrefs()
	backToDefault := l.restart(t)
	t.Cleanup(backToDefault.Stop)
	if backToDefault.themeMode() != "cinema" || backToDefault.themePref != "cinema" {
		t.Fatalf("reset default appearance = %q/%q, want cinema", backToDefault.themeMode(), backToDefault.themePref)
	}
}
