// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"math"

	s "github.com/egoist/mygo/style"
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
func (a *App) scaleView() {
	dialogCard(a.closeScaleDialog, 460, func() {
		ui.Column().Children(func() {
			dialogHeader(T("dlg.customScale"), T("dlg.customScaleHint"), 460, a.closeScaleDialog)
			ui.Column().Style(s.Padding(14), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Align(s.Center)).Children(func() {
					ui.Text(T("dlg.scaleFactor")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1))
					ui.Textf("%d%%", int(a.scaleCustom+0.5)).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.FontWeight(s.Bold))
				})
				v := float64(a.scaleCustom)
				// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep v in a *ui.Signal and pass it
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if ui.Slider(&v, 80, 200).Style(s.Width(s.Fill)).Changed() {
					a.scaleCustom = float32(math.Round(v))
					a.invalidate()
				}
				ui.Text(T("dlg.scaleRange")).
					Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
			dialogFooter(func() {
				dialogButton(T("common.resetDefault"), func() {
					a.scaleCustom = 115
					a.invalidate()
				})
				ui.Spacer()
				dialogButton(T("common.cancel"), a.closeScaleDialog)
				dialogPrimaryButton(T("common.apply"), a.applyScaleDialog)
			})
		})
	})
}
