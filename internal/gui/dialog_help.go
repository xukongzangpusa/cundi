// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/buildinfo"
)

// The three static dialogs under 帮助. They describe what this build really
// does: the shortcut list matches playerShortcuts, and the wall's one sound
// outlet is stated the same way the cell buttons state it.

// renderStaticDialogs draws the help, contact and about dialogs, plus the layout
// save prompt and the scene manager, all of which can be opened from the menu.
func (a *App) renderStaticDialogs(c *ui.Context) {
	if a.gb.open {
		a.gbStreamView(c)
	}
	if a.layoutSaveOpen {
		a.layoutSaveView(c)
	}
	if a.layoutManageOpen {
		a.layoutManageView(c)
	}
	if a.helpOpen {
		a.helpView(c)
	}
	if a.contactOpen {
		a.contactView(c)
	}
	if a.aboutOpen {
		a.aboutView(c)
	}
	if a.scaleOpen {
		a.scaleView(c)
	}
	if a.recordDirOpen {
		a.recordDirView(c)
	}
	if a.seekStepOpen {
		a.seekStepView(c)
	}
}

func (a *App) helpView(c *ui.Context) {
	t := c.Theme()
	side := T("layout.right")
	if !a.cfg.UI.TreeRight {
		side = T("layout.left")
	}
	dialogCard(c, func() { a.helpOpen = false; a.invalidate() }, 640, func() {
		ui.Column(c).Height(dialogHeight(c, 620)).Children(func() {
			dialogHeader(c, T("help.title"), T("help.subtitle"), 640, func() { a.helpOpen = false; a.invalidate() })
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(14).Gap(12).Children(func() {
					bullets := []string{
						T("help.audioOutlet"),
						T("help.eventPanel"),
						T("help.shrinkKeepsStreams"),
						T("help.dragCastPrefix") + side + T("help.dragCastBody"),
						T("help.localControls"),
					}
					for _, line := range bullets {
						ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
							ui.Text(c, "·").FontSize(12).TextColor(t.Accent)
							ui.Text(c, line).FontSize(12).TextColor(t.Text).Grow(1).Wrap()
						})
					}
					ui.Box(c).Height(1).FillWidth().Background(t.Border)
					ui.Text(c, T("help.shortcuts")).Bold().FontSize(13).TextColor(t.Text).Padding(4, 0)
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
					ui.Column(c).Gap(2).Children(func() {
						for _, k := range keys {
							ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
								ui.Text(c, k[0]).FontSize(11).TextColor(t.Text).Width(78).
									Padding(2, 6).Radius(4).Border(1, t.Border).Background(t.SurfaceHover)
								ui.Text(c, k[1]).FontSize(12).TextColor(t.TextMuted).Grow(1)
							})
						}
					})
				})
			})
			dialogFooter(c, func() {
				dialogPrimaryButton(c, T("common.ok"), func() { a.helpOpen = false; a.invalidate() })
			})
		})
	})
}

func (a *App) contactView(c *ui.Context) {
	t := c.Theme()
	rows := [][2]string{
		{T("about.product"), T("about.productName")},
		{T("about.email"), "459685578@qq.com"},
		{T("about.wechat"), "xukongzangpusa141319"},
	}
	dialogCard(c, func() { a.contactOpen = false; a.invalidate() }, 460, func() {
		ui.Column(c).Children(func() {
			dialogHeader(c, T("about.contact"), T("about.feedbackHint"), 460, func() { a.contactOpen = false; a.invalidate() })
			ui.Column(c).Padding(14).Children(func() {
				dialogSection(c, func() {
					for _, row := range rows {
						ui.Row(c).Gap(8).Children(func() {
							ui.Text(c, row[0]).FontSize(12).TextColor(t.TextMuted).Width(48)
							ui.Text(c, row[1]).FontSize(12).TextColor(t.Text).Grow(1)
						})
					}
				})
			})
			dialogFooter(c, func() {
				dialogPrimaryButton(c, T("common.ok"), func() { a.contactOpen = false; a.invalidate() })
			})
		})
	})
}

func (a *App) aboutView(c *ui.Context) {
	t := c.Theme()
	rows := [][2]string{
		{T("about.product"), T("about.productName")},
		{T("about.version"), T("about.taglinePrefix") + buildinfo.String()},
		{T("about.author"), "xukongzangpusa"},
		{T("about.email"), "459685578@qq.com"},
	}
	dialogCard(c, func() { a.aboutOpen = false; a.invalidate() }, 420, func() {
		ui.Column(c).Children(func() {
			dialogHeader(c, T("about.title"), T("about.desc"), 420, func() { a.aboutOpen = false; a.invalidate() })
			ui.Column(c).Padding(14).Children(func() {
				dialogSection(c, func() {
					for _, row := range rows {
						ui.Row(c).Gap(8).Children(func() {
							ui.Text(c, row[0]).FontSize(12).TextColor(t.TextMuted).Width(48)
							ui.Text(c, row[1]).FontSize(12).TextColor(t.Text).Grow(1)
						})
					}
				})
			})
			dialogFooter(c, func() {
				dialogPrimaryButton(c, T("common.ok"), func() { a.aboutOpen = false; a.invalidate() })
			})
		})
	})
}
