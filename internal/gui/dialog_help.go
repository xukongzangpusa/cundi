// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/buildinfo"
)

// The three static dialogs under 帮助. They describe what this build really
// does: the shortcut list matches playerShortcuts, and the wall's one sound
// outlet is stated the same way the cell buttons state it.

// renderStaticDialogs draws the help, contact and about dialogs, plus the layout
// save prompt and the scene manager, all of which can be opened from the menu.
func (a *App) renderStaticDialogs() {
	if a.gb.open {
		a.gbStreamView()
	}
	if a.layoutSaveOpen {
		a.layoutSaveView()
	}
	if a.layoutManageOpen {
		a.layoutManageView()
	}
	if a.helpOpen {
		a.helpView()
	}
	if a.contactOpen {
		a.contactView()
	}
	if a.aboutOpen {
		a.aboutView()
	}
	if a.scaleOpen {
		a.scaleView()
	}
	if a.recordDirOpen {
		a.recordDirView()
	}
	if a.seekStepOpen {
		a.seekStepView()
	}
}

func (a *App) helpView() {
	side := T("layout.right")
	if !a.cfg.UI.TreeRight {
		side = T("layout.left")
	}
	a.dialogCard(func() { a.helpOpen = false; a.invalidate() }, 640, func() {
		ui.Column().Style(s.Height(dialogHeight(620))).Children(func() {
			dialogHeader(T("help.title"), T("help.subtitle"), 640, func() { a.helpOpen = false; a.invalidate() })
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(12)).Children(func() {
					bullets := []string{
						T("help.audioOutlet"),
						T("help.eventPanel"),
						T("help.shrinkKeepsStreams"),
						T("help.dragCastPrefix") + side + T("help.dragCastBody"),
						T("help.localControls"),
					}
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, line := range bullets {
						ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
							ui.Text("·").Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
							ui.Text(line).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1))
						})
					}
					ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(s.Palette.Border))
					ui.Text(T("help.shortcuts")).Style(s.FontWeight(s.Bold), s.FontSize(13), s.TextColor(s.Palette.Text), s.Padding(4, 0))
					keys := [][2]string{
						{"1 - 8", T("help.keySplit")},
						{"← / →", T("help.keyArrows")},
						{"↑ / ↓", T("help.keyUpDown")},
						{"Enter", T("help.keyEnter")},
						{"F", T("help.keyShiftEnter")},
						{"Esc", T("help.keyEsc")},
						{"M", T("help.keyM")},
						{"S", T("help.keyStop")},
						{"A", T("help.keyAudioMaster")},
						{"Ctrl + O", T("help.keyOpenLocal")},
						{"Ctrl + I", T("import.title")},
						{"Ctrl + L", T("info.title")},
						{"Ctrl + Shift + P", T("help.keyPlayerMode")},
						{T("help.doubleClick"), T("help.keyEscPlayer")},
						{"F1", T("help.menuItem")},
						{T("help.rightClick"), T("help.contextMenu")},
					}
					ui.Column().Style(s.Gap(2)).Children(func() {
						// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						for _, k := range keys {
							ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
								ui.Text(k[0]).Style(s.FontSize(11), s.TextColor(s.Palette.Text), s.Width(78), s.Padding(2, 6), s.Radius(4), s.BorderWidth(1), s.BorderColor(s.Palette.
									Border), s.Background(s.Palette.
									SurfaceHover))
								ui.Text(k[1]).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1))
							})
						}
					})
				})
			})
			dialogFooter(func() {
				dialogPrimaryButton(T("common.ok"), func() { a.helpOpen = false; a.invalidate() })
			})
		})
	})
}

func (a *App) contactView() {
	rows := [][2]string{
		{T("about.product"), T("about.productName")},
		{T("about.email"), "459685578@qq.com"},
		{T("about.wechat"), "xukongzangpusa141319"},
	}
	a.dialogCard(func() { a.contactOpen = false; a.invalidate() }, 460, func() {
		ui.Column().Children(func() {
			dialogHeader(T("about.contact"), T("about.feedbackHint"), 460, func() { a.contactOpen = false; a.invalidate() })
			ui.Column().Style(s.Padding(14)).Children(func() {
				dialogSection(func() {
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, row := range rows {
						ui.Row().Style(s.Gap(8)).Children(func() {
							ui.Text(row[0]).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(48))
							ui.Text(row[1]).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1))
						})
					}
				})
			})
			dialogFooter(func() {
				dialogPrimaryButton(T("common.ok"), func() { a.contactOpen = false; a.invalidate() })
			})
		})
	})
}

func (a *App) aboutView() {
	rows := [][2]string{
		{T("about.product"), T("about.productName")},
		{T("about.version"), buildinfo.String()},
		{T("about.author"), "xukongzangpusa"},
		{T("about.email"), "459685578@qq.com"},
	}
	a.dialogCard(func() { a.aboutOpen = false; a.invalidate() }, 420, func() {
		ui.Column().Children(func() {
			dialogHeader(T("about.title"), T("about.desc"), 420, func() { a.aboutOpen = false; a.invalidate() })
			ui.Column().Style(s.Padding(14)).Children(func() {
				dialogSection(func() {
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, row := range rows {
						ui.Row().Style(s.Gap(8)).Children(func() {
							ui.Text(row[0]).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(48))
							ui.Text(row[1]).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1))
						})
					}
				})
			})
			dialogFooter(func() {
				dialogPrimaryButton(T("common.ok"), func() { a.aboutOpen = false; a.invalidate() })
			})
		})
	})
}
