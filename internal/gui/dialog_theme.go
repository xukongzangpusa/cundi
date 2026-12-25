// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const themeDialogWidth = float32(780)

// openThemeDialog opens the grouped picker. Previewing writes only themeDraft;
// themePref and the stored preferences change on 确定 alone.
func (a *App) openThemeDialog() {
	if a.themeOpen {
		return
	}
	a.themeOpen = true
	a.themeDraft = normalTheme(a.themePref)
	a.themeFilter = "all"
	a.touchDialogs()
}

// closeThemeDialog cancels the dialog and drops any unconfirmed preview.
func (a *App) closeThemeDialog() {
	if !a.themeOpen {
		return
	}
	a.themeOpen = false
	a.themeDraft = ""
	a.themeFilter = ""
	a.syncTheme()
	a.refreshMenu()
	a.refreshAll()
}

func (a *App) confirmThemeDialog() {
	if !a.themeOpen {
		return
	}
	chosen := normalTheme(a.themeDraft)
	a.themeOpen = false
	a.themeDraft = ""
	a.themeFilter = ""
	a.setThemeMode(chosen)
	a.touchDialogs()
}

func (a *App) previewThemeMode(id string) {
	if !a.themeOpen || !knownThemeMode(id) || a.themeDraft == id {
		return
	}
	a.themeDraft = id
	a.syncTheme()
	a.refreshAll()
}

func (a *App) setThemeFilter(group string) {
	if group != "all" && group != themeGroupDefault && group != themeGroupDark && group != themeGroupLight {
		return
	}
	if a.themeFilter == group {
		return
	}
	a.themeFilter = group
	a.touchDialogs()
}

func optionsInThemeGroup(group string) []themeOption {
	out := make([]themeOption, 0, len(themeModes))
	for _, opt := range themeModes {
		if group == "all" || opt.group == group {
			out = append(out, opt)
		}
	}
	return out
}

func themeTagFor(id string, l look) string {
	if id == "system" {
		return T("theme.tagAuto")
	}
	if l.light {
		return T("theme.tagLight")
	}
	return T("theme.tagDark")
}

// themePickerView lays out three groups of two-column preview cards inside a
// scroll view. Each card previews the look's own tokens rather than borrowing
// the currently active Palette, so neighbouring palettes can be compared side
// by side.
func (a *App) themePickerView() {
	a.dialogCard(a.closeThemeDialog, themeDialogWidth, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(dialogHeight(620))).Children(func() {
			dialogHeader(T("theme.pickerTitle"), T("theme.pickerHint"), themeDialogWidth, a.closeThemeDialog)
			a.themeFilterBar()
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(2, 14, 14, 14), s.Gap(14)).Children(func() {
					for _, group := range []string{themeGroupDefault, themeGroupDark, themeGroupLight} {
						if a.themeFilter != "all" && a.themeFilter != group {
							continue
						}
						a.themeGroupSection(group)
					}
				})
			})
			dialogFooter(func() {
				chosen := a.themeDraft
				if chosen == "" {
					chosen = a.themePref
				}
				l := lookFor(chosen)
				ui.Text(themeOptionTitle(chosen)+"  ·  "+themeTagFor(chosen, l)).
					Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
				dialogButton(T("common.cancel"), a.closeThemeDialog)
				dialogPrimaryButton(T("common.ok"), a.confirmThemeDialog)
			})
		})
	})
}

func (a *App) themeFilterBar() {
	filters := []struct{ key, labelID string }{
		{"all", "theme.filterAll"},
		{themeGroupDefault, "theme.groupDefault"},
		{themeGroupDark, "theme.groupDark"},
		{themeGroupLight, "theme.groupLight"},
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 14, 8, 14), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
		for _, f := range filters {
			f := f
			count := len(optionsInThemeGroup(f.key))
			label := T(f.labelID) + " " + strconv.Itoa(count)
			active := a.themeFilter == f.key
			bg, ink := s.Palette.Background, s.Palette.TextMuted
			border := s.Palette.Border
			if active {
				bg, ink, border = colors().wash, s.Palette.Accent, s.Palette.Accent
			}
			ui.ButtonBase().Label(label).Style(
				s.Height(26), s.Padding(0, 10), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
				s.Cursor(s.CursorPointer), s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
				s.Hover(s.Background(colors().wash)),
			).OnClick(func() { a.setThemeFilter(f.key) }).Children(func() {
				ui.Text(label).Style(s.FontSize(11.5), s.TextColor(ink), s.SingleLine(true))
			})
		}
	})
}

func (a *App) themeGroupSection(group string) {
	opts := optionsInThemeGroup(group)
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(24), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T(themeLabelID(group))).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(s.Palette.Text))
			ui.Text(strconv.Itoa(len(opts))).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Box().Style(s.Grow(1), s.Height(1), s.Background(s.Palette.Border))
		})
		for i := 0; i < len(opts); i += 2 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
				a.themeCard(opts[i])
				if i+1 < len(opts) {
					a.themeCard(opts[i+1])
				} else {
					ui.Box().Style(s.Basis(0), s.Grow(1))
				}
			})
		}
	})
}

func (a *App) themeCard(opt themeOption) {
	id := opt.value
	l := lookFor(id)
	if id == "system" {
		// 跟随系统 previews the desktop's current side rather than looking dark by accident.
		l = looks["cinema-light"]
		if a.dark {
			l = looks["cinema"]
		}
	}
	selected := a.themeDraft == id
	title := themeOptionTitle(id)
	tag := themeTagFor(id, l)
	label := title + " " + tag

	bg, edge := s.Palette.Background, s.Palette.Border
	if selected {
		bg, edge = colors().wash, s.Palette.Accent
	}
	ui.ButtonBase().Label(label).Style(
		s.Basis(0), s.Grow(1), s.MinWidth(0), s.Height(78), s.Padding(8), s.Gap(10), s.Align(s.Center),
		s.Radius(8), s.Background(bg), s.BorderWidth(1), s.BorderColor(edge),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(colors().wash)),
	).OnClick(func() { a.previewThemeMode(id) }).Children(func() {
		themeMiniPreview(l, 104)
		ui.Column().Style(s.Basis(0), s.Grow(1), s.MinWidth(0), s.Gap(7)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center)).Children(func() {
				if selected {
					ui.Text("✓").Style(s.Width(12), s.FontSize(12), s.FontWeight(700), s.TextColor(s.Palette.Accent))
				}
				ui.Text(title).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
				ui.Row().Style(s.Padding(1, 5), s.Radius(4), s.Background(s.Palette.SurfacePressed)).Children(func() {
					ui.Text(tag).Style(s.FontSize(9.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})
			})
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				for _, c := range []s.Color{s.Hex(l.accent), s.Hex(l.success), s.Hex(l.warning), s.Hex(l.danger)} {
					ui.Box().Style(s.Width(22), s.Height(5), s.Radius(2), s.Background(c))
				}
			})
		})
	})
}

// themeMiniPreview draws a tiny menu strip, play list and 2×2 wall from one
// look's own tokens. Only the wall's letterbox uses the look's recessed stage;
// this is a preview swatch, so its cells are painted with that look's surfaces.
func themeMiniPreview(l look, width float32) ui.Element {
	strip := l.bar
	if strip == "" {
		strip = l.surface
	}
	stage := l.stage
	if stage == "" {
		stage = "#000000"
	}
	tile := func(fill s.Color, selected bool) {
		attrs := []s.Attr{s.Basis(0), s.Grow(1), s.Height(s.Fill), s.Radius(2), s.Background(fill)}
		if selected {
			attrs = append(attrs, s.BorderWidth(1), s.BorderColor(s.Hex(l.accent)))
		}
		ui.Box().Style(attrs...)
	}
	return ui.Box().Style(
		s.Width(width), s.Height(54), s.Radius(6), s.Overflow(s.Clip),
		s.Background(s.Hex(l.bg)), s.BorderWidth(1), s.BorderColor(l.hair),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(8), s.Background(s.Hex(strip))).Children(func() {
				ui.Box().Style(s.Width(18), s.Height(s.Fill), s.Background(s.Hex(l.accent).Alpha(0.85)))
			})
			ui.Row().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
				ui.Box().Style(s.Width(16), s.Height(s.Fill), s.Background(s.Hex(l.surface)))
				ui.Column().Style(s.Basis(0), s.Grow(1), s.Height(s.Fill), s.Padding(4), s.Gap(3), s.Background(s.Hex(stage))).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Gap(3)).Children(func() {
						tile(s.Hex(l.accent).Alpha(0.34), true)
						tile(s.Hex(l.surfaceHover), false)
					})
					ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Gap(3)).Children(func() {
						tile(s.Hex(l.surfacePressed), false)
						tile(s.Hex(l.surfaceHover), false)
					})
				})
			})
		})
	})
}
