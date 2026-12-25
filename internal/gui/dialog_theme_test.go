// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNamedThemeCatalogAndContrast(t *testing.T) {
	counts := map[string]int{}
	seen := map[string]bool{}
	for _, opt := range themeModes {
		counts[opt.group]++
		if seen[opt.value] {
			t.Fatalf("duplicate theme id %q", opt.value)
		}
		seen[opt.value] = true
		if normalTheme(opt.value) != opt.value {
			t.Errorf("normalTheme(%q) = %q", opt.value, normalTheme(opt.value))
		}
	}
	if counts[themeGroupDefault] != 3 || counts[themeGroupDark] != 12 || counts[themeGroupLight] != 11 {
		t.Fatalf("group counts = %v, want default 3, dark 12, light 11", counts)
	}

	wantPalettes := map[string]bool{
		"one-dark": true, "dracula": true, "nord": true, "tokyo-night": true,
		"catppuccin-mocha": true, "monokai": true, "gruvbox-dark": true, "ink-night": true,
		"github-light": false, "one-light": false, "solarized-light": false, "catppuccin-latte": false,
		"gruvbox-light": false, "rose-pine-dawn": false, "ayu-light": false, "everforest-light": false,
		"celadon": false, "ink-wash": false,
	}
	for id, dark := range wantPalettes {
		l, ok := namedLooks[id]
		if !ok || l.light == dark {
			t.Errorf("%s missing or light = %v, want dark = %v", id, l.light, dark)
			continue
		}
		if got := contrastRatio(l.text, l.surface); got < 4.5 {
			t.Errorf("%s text contrast on surface = %.2f, want >= 4.5", id, got)
		}
		if got := contrastRatio(l.textMuted, l.surface); got < 4.5 {
			t.Errorf("%s muted contrast on surface = %.2f, want >= 4.5", id, got)
		}
		if got := contrastRatio(l.accentText, l.accent); got < 4.5 {
			t.Errorf("%s accent text contrast = %.2f, want >= 4.5", id, got)
		}
		s0, s1, s2 := luminanceOf(l.surface), luminanceOf(l.surfaceHover), luminanceOf(l.surfacePressed)
		if dark && !(s0 < s1 && s1 < s2) {
			t.Errorf("%s dark surface ramp does not climb: %v %v %v", id, s0, s1, s2)
		}
		if !dark && !(s0 > s1 && s1 > s2) {
			t.Errorf("%s light surface ramp does not deepen on hover/press: %v %v %v", id, s0, s1, s2)
		}
		if luminanceOf(l.stage) >= luminanceOf(l.bg) {
			t.Errorf("%s empty stage %s is not recessed below canvas %s", id, l.stage, l.bg)
		}
	}
	if normalTheme("neon") != "cinema" || normalTheme(" DARK ") != "cinema" || normalTheme("light") != "cinema-light" {
		t.Fatal("legacy or unknown theme canonicalisation regressed")
	}
}

func TestAppearanceMenuAndThemePickerFlow(t *testing.T) {
	setTestLang(t, langZh)
	l := newLibraryApp(t)
	items := l.styleEntries()
	more := findMenuItem(items, "更多主题…")
	if more == nil || more.onClick == nil || more.checked || more.shortcut != "" {
		t.Fatalf("更多主题 entry = %+v", more)
	}
	for _, label := range []string{"跟随系统", "深色", "浅色"} {
		it := findMenuItem(items, label)
		if it == nil || len(it.children) != 0 {
			t.Fatalf("default quick item %q missing: %+v", label, it)
		}
	}
	if findMenuItem(items, "One Dark") != nil {
		t.Fatal("named themes should not crowd the drop-down")
	}

	more.onClick()
	if !l.themeOpen || l.themeDraft != "cinema" {
		t.Fatalf("dialog open state = %v, draft %q", l.themeOpen, l.themeDraft)
	}
	tt := ui.NewTester(l.View, 1400, 900)
	tt.Frame()
	for _, want := range []string{"选择主题", "默认主题", "深色主题", "浅色主题", "确定", "取消"} {
		if !tt.HasText(want) {
			t.Errorf("theme picker missing %q\ntexts: %v", want, tt.Texts())
		}
	}

	// Filter to dark themes, then click the Nord card through real layout hit testing.
	if err := tt.Click("深色主题 12"); err != nil {
		t.Fatalf("click dark filter: %v", err)
	}
	tt.Frame()
	if l.themeFilter != themeGroupDark || !tt.HasText("Tokyo Night") || tt.HasText("GitHub Light") {
		t.Fatalf("dark filter did not limit cards (filter %q)\ntexts: %v", l.themeFilter, tt.Texts())
	}
	r, ok := tt.Find("Nord")
	if !ok {
		t.Fatalf("Nord card not visible\ntexts: %v", tt.Texts())
	}
	tt.ClickAt(pt(r.X+r.W/2, r.Y+r.H/2))
	tt.Frame()
	if l.themeDraft != "nord" || l.effectiveMode() != "nord" {
		t.Fatalf("Nord preview = draft %q, effective %q", l.themeDraft, l.effectiveMode())
	}
	if l.themePref != "cinema" || l.themeMode() != "cinema" || l.cfg.UI.Theme != "cinema" {
		t.Fatalf("preview mutated committed theme: %q / %q / %q", l.themePref, l.themeMode(), l.cfg.UI.Theme)
	}
	shot(t, tt, "theme-picker-nord")

	// Esc restores the committed palette without writing preferences.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if l.themeOpen || l.effectiveMode() != "cinema" || l.themePref != "cinema" {
		t.Fatalf("Esc cancel left open=%v effective=%q pref=%q", l.themeOpen, l.effectiveMode(), l.themePref)
	}

	// A backdrop click goes through dialogCard's close watch and also reverts preview.
	l.openThemeDialog()
	l.previewThemeMode("everforest-light")
	tt.Frame()
	tt.ClickAt(pt(8, 350))
	tt.Frame()
	if l.themeOpen || l.effectiveMode() != "cinema" || l.themePref != "cinema" {
		t.Fatalf("backdrop cancel left open=%v effective=%q pref=%q", l.themeOpen, l.effectiveMode(), l.themePref)
	}

	// Confirming a draft commits it, updates the More row's hint/tick, and survives restart.
	l.openThemeDialog()
	l.previewThemeMode("dracula")
	l.confirmThemeDialog()
	if l.themeOpen || l.themePref != "dracula" || l.effectiveMode() != "dracula" || l.dark != true {
		t.Fatalf("confirmed theme = open %v, pref %q, effective %q, dark %v", l.themeOpen, l.themePref, l.effectiveMode(), l.dark)
	}
	more = findMenuItem(l.styleEntries(), "更多主题…")
	if more == nil || !more.checked || more.shortcut != "Dracula" {
		t.Fatalf("More row after Dracula = %+v", more)
	}
	restarted := l.restart(t)
	t.Cleanup(restarted.Stop)
	if restarted.themePref != "dracula" || restarted.effectiveMode() != "dracula" {
		t.Fatalf("restart theme = %q/%q, want dracula", restarted.themePref, restarted.effectiveMode())
	}
}

func TestThemePickerCardsButtonsAndScales(t *testing.T) {
	setTestLang(t, langZh)
	l := newLibraryApp(t)
	l.openThemeDialog()
	l.setThemeFilter(themeGroupLight)
	tt := ui.NewTester(l.View, 1100, 720)
	tt.Frame()
	r, ok := tt.Find("GitHub Light")
	if !ok {
		t.Fatalf("GitHub Light card missing\ntexts: %v", tt.Texts())
	}
	tt.ClickAt(pt(r.X+r.W/2, r.Y+r.H/2))
	tt.Frame()
	if l.themeDraft != "github-light" || !lookFor(l.effectiveMode()).light {
		t.Fatalf("card preview draft = %q, effective = %q", l.themeDraft, l.effectiveMode())
	}
	shot(t, tt, "theme-picker-light")
	if err := tt.Click("确定"); err != nil {
		t.Fatalf("click confirm: %v", err)
	}
	tt.Frame()
	if l.themeOpen || l.themePref != "github-light" {
		t.Fatalf("confirm button left open=%v pref=%q", l.themeOpen, l.themePref)
	}

	// Large interface zoom shortens the logical viewport; header and footer must both survive.
	l.setScale("large")
	l.openThemeDialog()
	big := ui.NewTester(l.View, 1000, 700)
	big.Frame()
	for _, want := range []string{"选择主题", "取消", "确定"} {
		if !big.HasText(want) {
			t.Fatalf("large scale picker missing %q\ntexts: %v", want, big.Texts())
		}
	}
	shot(t, big, "theme-picker-large-scale")
	if err := big.Click("取消"); err != nil {
		t.Fatalf("click cancel at large scale: %v", err)
	}
	big.Frame()
	if l.themeOpen || l.themePref != "github-light" {
		t.Fatalf("cancel button committed unexpectedly: open=%v pref=%q", l.themeOpen, l.themePref)
	}

	setTestLang(t, langEn)
	l.openThemeDialog()
	en := ui.NewTester(l.View, 1200, 800)
	en.Frame()
	for _, want := range []string{"Choose a Theme", "Dark Themes", "Light Themes", "Dracula", "OK", "Cancel"} {
		if !en.HasText(want) {
			t.Errorf("English picker missing %q", want)
		}
	}
}
