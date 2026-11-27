// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// openScaleDialog starts the custom size at the factor the operator sees now.
func (a *App) openScaleDialog() {
	if a.scale != "custom" {
		a.scaleCustom = a.zoomFactor() * 100
	}
	a.scaleOpen = true
	a.invalidate()
}

func (a *App) closeScaleDialog() {
	a.scaleOpen = false
	a.invalidate()
}

// applyScaleDialog keeps the slider value as the custom level and persists it.
func (a *App) applyScaleDialog() {
	a.scale = "custom"
	a.scaleOpen = false
	a.savePrefs()
	a.refreshMenu()
	a.invalidate()
}

// scaleView is the 自定义 dialog: one slider from 80% to 200%, the current
// percentage and a reset to 适中. The value takes effect on 应用.
func (a *App) scaleView(c *ui.Context) {
	t := c.Theme()
	dialogCard(c, a.closeScaleDialog, 460, func() {
		ui.Column(c).Children(func() {
			dialogHeader(c, T("dlg.customScale"), T("dlg.customScaleHint"), 460, a.closeScaleDialog)
			ui.Column(c).Padding(14).Gap(10).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, T("dlg.scaleFactor")).FontSize(12).TextColor(t.TextMuted).Grow(1)
					ui.Textf(c, "%d%%", int(a.scaleCustom+0.5)).FontSize(12).TextColor(t.Text).Bold()
				})
				v := float64(a.scaleCustom)
				if ui.Slider(c, &v, 80, 200).FillWidth().Changed() {
					a.scaleCustom = float32(math.Round(v))
					a.invalidate()
				}
				ui.Text(c, T("dlg.scaleRange")).
					FontSize(11).TextColor(t.TextMuted).Wrap()
			})
			dialogFooter(c, func() {
				dialogButton(c, T("common.resetDefault"), func() {
					a.scaleCustom = 115
					a.invalidate()
				})
				ui.Spacer(c)
				dialogButton(c, T("common.cancel"), a.closeScaleDialog)
				dialogPrimaryButton(c, T("common.apply"), a.applyScaleDialog)
			})
		})
	})
}
