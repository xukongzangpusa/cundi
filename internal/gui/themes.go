// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
)

// Theme groups keep the long theme list out of the drop-down itself: the menu
// only exposes the three default choices and a single 更多主题… entry, while the
// picker dialog organises everything else into these three buckets.
const (
	themeGroupDefault = "default"
	themeGroupDark    = "dark"
	themeGroupLight   = "light"
)

type themeOption struct {
	value   string
	labelID string // non-empty for Cundi's own localised names
	name    string // public palette names stay in English in both languages
	icon    string
	group   string
}

// themeModes is ordered for display: 默认主题 → 深色主题 → 浅色主题. Cundi's
// original coloured skins stay selectable alongside the named palettes, so no
// stored preference is orphaned when the menu is shortened.
var themeModes = []themeOption{
	{value: "system", labelID: "theme.followSystem", icon: "monitor", group: themeGroupDefault},
	{value: "cinema", labelID: "theme.dark", icon: "moon", group: themeGroupDefault},
	{value: "cinema-light", labelID: "theme.light", icon: "sun", group: themeGroupDefault},

	{value: "red", labelID: "theme.red", icon: "lacquer", group: themeGroupDark},
	{value: "yellow", labelID: "theme.gold", icon: "ingot", group: themeGroupDark},
	{value: "cyan", labelID: "theme.cyan", icon: "gem", group: themeGroupDark},
	{value: "lacquer", labelID: "theme.lacquer", icon: "lacquerbox", group: themeGroupDark},
	{value: "one-dark", name: "One Dark", icon: "moon", group: themeGroupDark},
	{value: "dracula", name: "Dracula", icon: "moon", group: themeGroupDark},
	{value: "nord", name: "Nord", icon: "moon", group: themeGroupDark},
	{value: "tokyo-night", name: "Tokyo Night", icon: "moon", group: themeGroupDark},
	{value: "catppuccin-mocha", name: "Catppuccin Mocha", icon: "moon", group: themeGroupDark},
	{value: "monokai", name: "Monokai", icon: "moon", group: themeGroupDark},
	{value: "gruvbox-dark", name: "Gruvbox Dark", icon: "moon", group: themeGroupDark},
	{value: "ink-night", name: "Ink Night", icon: "moon", group: themeGroupDark},

	{value: "paper", labelID: "theme.paper", icon: "paper", group: themeGroupLight},
	{value: "github-light", name: "GitHub Light", icon: "sun", group: themeGroupLight},
	{value: "one-light", name: "One Light", icon: "sun", group: themeGroupLight},
	{value: "solarized-light", name: "Solarized Light", icon: "sun", group: themeGroupLight},
	{value: "catppuccin-latte", name: "Catppuccin Latte", icon: "sun", group: themeGroupLight},
	{value: "gruvbox-light", name: "Gruvbox Light", icon: "sun", group: themeGroupLight},
	{value: "rose-pine-dawn", name: "Rosé Pine Dawn", icon: "sun", group: themeGroupLight},
	{value: "ayu-light", name: "Ayu Light", icon: "sun", group: themeGroupLight},
	{value: "everforest-light", name: "Everforest Light", icon: "sun", group: themeGroupLight},
	{value: "celadon", name: "Celadon", icon: "sun", group: themeGroupLight},
	{value: "ink-wash", name: "Ink Wash", icon: "sun", group: themeGroupLight},
}

var themeIndex = func() map[string]themeOption {
	m := make(map[string]themeOption, len(themeModes))
	for _, opt := range themeModes {
		m[opt.value] = opt
	}
	return m
}()

func knownThemeMode(id string) bool {
	_, ok := themeIndex[id]
	return ok
}

func themeOptionFor(id string) (themeOption, bool) {
	opt, ok := themeIndex[id]
	return opt, ok
}

func themeLabelID(group string) string {
	switch group {
	case themeGroupDefault:
		return "theme.groupDefault"
	case themeGroupDark:
		return "theme.groupDark"
	case themeGroupLight:
		return "theme.groupLight"
	}
	return "theme.groupDefault"
}

func themeOptionTitle(id string) string {
	opt, ok := themeOptionFor(id)
	if !ok {
		return ""
	}
	if opt.labelID != "" {
		return T(opt.labelID)
	}
	return opt.name
}

// paletteColors holds only the colour anchors of a named palette. Surface
// states, contrast-safe secondary text, hairlines and tracks are derived below
// for Cundi's own window chrome; no editor-token model is involved.
type paletteColors struct {
	canvas  string // window background
	panel   string // cards and panels; lighter than canvas on dark looks
	strip   string // title strip tint
	text    string
	muted   string
	accent  string
	success string
	warning string
	danger  string
}

// The colour values come from the public colour specifications of the named
// palettes (One Dark, Dracula, Nord, Tokyo Night, Catppuccin, Monokai, Gruvbox,
// GitHub, Solarized, Rosé Pine, Ayu and Everforest). All mapping and derivation
// code here is written specifically for Cundi's look structure.
var namedThemePalettes = map[string]paletteColors{
	"one-dark": {
		canvas: "#282c34", panel: "#2d323b", strip: "#21252b",
		text: "#abb2bf", muted: "#7f848e", accent: "#61afef",
		success: "#98c379", warning: "#e5c07b", danger: "#e06c75",
	},
	"dracula": {
		canvas: "#282a36", panel: "#313442", strip: "#21222c",
		text: "#f2f2ec", muted: "#7e8ab8", accent: "#bd93f9",
		success: "#55e67d", warning: "#ffb86c", danger: "#ff6b6b",
	},
	"nord": {
		canvas: "#2e3440", panel: "#373e4d", strip: "#272c36",
		text: "#d8dee9", muted: "#8696b0", accent: "#88c0d0",
		success: "#a3be8c", warning: "#ebcb8b", danger: "#bf616a",
	},
	"tokyo-night": {
		canvas: "#1a1b26", panel: "#222433", strip: "#15161e",
		text: "#c0caf5", muted: "#7982a9", accent: "#7aa2f7",
		success: "#9ece6a", warning: "#e0af68", danger: "#f7768e",
	},
	"catppuccin-mocha": {
		canvas: "#1e1e2e", panel: "#2a2b3d", strip: "#181825",
		text: "#cdd6f4", muted: "#a6adc8", accent: "#cba6f7",
		success: "#a6e3a1", warning: "#f9e2af", danger: "#f38ba8",
	},
	"monokai": {
		canvas: "#272822", panel: "#2e2f28", strip: "#1e1f1c",
		text: "#f2f2eb", muted: "#90908a", accent: "#dfbd56",
		success: "#a3dc39", warning: "#e6db74", danger: "#f83a7e",
	},
	"gruvbox-dark": {
		canvas: "#282828", panel: "#343130", strip: "#1d2021",
		text: "#ebdbb2", muted: "#a89984", accent: "#fabd2f",
		success: "#b8bb26", warning: "#fabd2f", danger: "#ea5843",
	},
	"ink-night": {
		canvas: "#1f201d", panel: "#292a26", strip: "#181916",
		text: "#e3dccb", muted: "#a09a8c", accent: "#c97a68",
		success: "#8fa37b", warning: "#c9a36a", danger: "#d46a5a",
	},

	// Light palettes pass a quiet canvas tint and a brighter panel paper, which
	// matches Cundi's light chrome (recessed canvas, lifted cards).
	"github-light": {
		canvas: "#f6f8fa", panel: "#ffffff", strip: "#eef2f6",
		text: "#1f2328", muted: "#636c76", accent: "#0969da",
		success: "#1a7f37", warning: "#9a6700", danger: "#cf222e",
	},
	"one-light": {
		canvas: "#f0f1f3", panel: "#fafafa", strip: "#e9ebee",
		text: "#383a42", muted: "#696c77", accent: "#3267dc",
		success: "#3b873a", warning: "#9a6700", danger: "#d6453a",
	},
	"solarized-light": {
		canvas: "#f2ecda", panel: "#fdf6e3", strip: "#eae3ce",
		text: "#52676e", muted: "#6f8287", accent: "#1d70b0",
		success: "#6a8000", warning: "#9e7600", danger: "#c92c29",
	},
	"catppuccin-latte": {
		canvas: "#e6e9ef", panel: "#eff1f5", strip: "#e1e5ec",
		text: "#4c4f69", muted: "#6c6f85", accent: "#6a44c9",
		success: "#2e8520", warning: "#b96d0d", danger: "#c4143c",
	},
	"gruvbox-light": {
		canvas: "#f2e5bc", panel: "#fbf1c7", strip: "#ebdbb2",
		text: "#3c3836", muted: "#7c6f64", accent: "#af3a03",
		success: "#62620a", warning: "#96600a", danger: "#9d0006",
	},
	"rose-pine-dawn": {
		canvas: "#f2e9e1", panel: "#faf4ed", strip: "#ede3da",
		text: "#575279", muted: "#797593", accent: "#286983",
		success: "#3e7c87", warning: "#a86410", danger: "#b4546c",
	},
	"ayu-light": {
		canvas: "#f2f3f5", panel: "#fafafa", strip: "#eceef1",
		text: "#525c68", muted: "#747e8a", accent: "#b8510b",
		success: "#5b8200", warning: "#b96d0d", danger: "#c9424a",
	},
	"everforest-light": {
		canvas: "#eeead8", panel: "#f7f3e3", strip: "#e7e3cf",
		text: "#536068", muted: "#6d7970", accent: "#577820",
		success: "#5b7808", warning: "#a86c0e", danger: "#c44340",
	},
	"celadon": {
		canvas: "#e1ebeb", panel: "#eaf1f1", strip: "#dae6e7",
		text: "#2e4c4c", muted: "#5b7373", accent: "#2e6f73",
		success: "#477352", warning: "#9c7300", danger: "#ad4b42",
	},
	"ink-wash": {
		canvas: "#eae3d3", panel: "#f4efe4", strip: "#e5dec9",
		text: "#2b2a26", muted: "#6e675c", accent: "#a4423a",
		success: "#567352", warning: "#9c7122", danger: "#b03a2e",
	},
}

var namedLooks = func() map[string]look {
	out := make(map[string]look, len(namedThemePalettes))
	for id, p := range namedThemePalettes {
		l := makeNamedLook(p)
		out[id] = l
	}
	return out
}()

func makeNamedLook(p paletteColors) look {
	light := luminanceOf(p.canvas) > 0.45

	hoverMix, pressMix := float32(0.07), float32(0.14)
	selAlpha, trackAlpha := float32(0.20), float32(0.20)
	stage := mixHex(p.canvas, "#000000", 0.24)
	if light {
		hoverMix, pressMix = 0.055, 0.11
		selAlpha, trackAlpha = 0.16, 0.17
		stage = mixHex(p.canvas, p.text, 0.06)
	}

	accentHover := mixHex(p.accent, "#ffffff", 0.12)
	accentPressed := mixHex(p.accent, "#000000", 0.16)
	if light {
		accentHover = mixHex(p.accent, "#000000", 0.08)
		accentPressed = mixHex(p.accent, "#000000", 0.18)
	}

	muted := ensureContrast(p.muted, p.panel, p.text, 4.5)
	return look{
		bg: p.canvas, surface: p.panel,
		surfaceHover: mixHex(p.panel, p.text, hoverMix), surfacePressed: mixHex(p.panel, p.text, pressMix),
		text: p.text, textMuted: muted,
		accent: p.accent, accentHover: accentHover, accentPressed: accentPressed, accentText: bestInkOn(p.accent),
		warning: p.warning, danger: p.danger, success: p.success,
		hair:  s.Hex(p.text).Alpha(0.10),
		sel:   s.Hex(p.accent).Alpha(selAlpha),
		trkbg: s.Hex(p.text).Alpha(trackAlpha),
		tick:  s.Hex(p.accent),
		wm:    0.08,
		bar:   p.strip, stage: stage,
		light: light,
	}
}

func mixHex(from, to string, t float32) string {
	c := s.Hex(from).Mix(s.Hex(to), t)
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

func luminanceOf(hex string) float64 {
	c := s.Hex(hex)
	channel := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

func contrastRatio(a, b string) float64 {
	la, lb := luminanceOf(a), luminanceOf(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// ensureContrast nudges a secondary colour toward the main ink until it reaches
// the requested WCAG contrast against its panel, keeping the hue close to the
// palette's own muted tone.
func ensureContrast(fg, bg, toward string, minRatio float64) string {
	out := fg
	for i := 0; i < 32 && contrastRatio(out, bg) < minRatio; i++ {
		out = mixHex(out, toward, 0.08)
	}
	return out
}

func bestInkOn(bg string) string {
	dark, white := "#101218", "#ffffff"
	if contrastRatio(dark, bg) >= contrastRatio(white, bg) {
		return dark
	}
	return white
}
