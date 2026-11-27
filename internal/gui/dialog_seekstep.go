// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// openSeekStep asks for a custom step.
func (a *App) openSeekStep() {
	a.seekStepOpen = true
	a.seekStepInput = strconv.Itoa(a.seekStepSeconds())
	a.seekStepErr = ""
	a.invalidate()
}

func (a *App) closeSeekStep() {
	a.seekStepOpen = false
	a.invalidate()
}

// saveSeekStep stores the typed step, in seconds.
func (a *App) saveSeekStep() {
	n, err := strconv.Atoi(strings.TrimSpace(a.seekStepInput))
	if err != nil || n < 1 || n > 3600 {
		a.seekStepErr = T("err.secondsRange")
		return
	}
	a.seekStepOpen = false
	a.setSeekStep(n)
}

// seekStepView is the custom step dialog: a small stepper field (value with −/+
// on either side), a one-line hint and a compact footer.
func (a *App) seekStepView(c *ui.Context) {
	t := c.Theme()
	bump := func(delta int) {
		n, err := strconv.Atoi(strings.TrimSpace(a.seekStepInput))
		if err != nil {
			n = a.seekStepSeconds()
		}
		n += delta
		if n < 1 {
			n = 1
		}
		if n > 3600 {
			n = 3600
		}
		a.seekStepInput = strconv.Itoa(n)
		a.seekStepErr = ""
		a.invalidate()
	}
	dialogCard(c, a.closeSeekStep, 280, func() {
		ui.Column(c).Children(func() {
			dialogHeader(c, T("menu.seekStep"), T("menu.seekStepHint"), 280, a.closeSeekStep)
			ui.Column(c).Padding(18, 16).Gap(10).Children(func() {
				ui.Row(c).Justify(ui.Center).AlignItems(ui.Center).Gap(6).Children(func() {
					nudge := func(label, tip string, delta int) {
						btn := ui.ButtonBase(c).Size(24, 24).Center().Radius(6).
							Cursor(ui.CursorPointer).Tooltip(tip)
						if btn.Hovered() {
							btn = btn.Background(t.SurfaceHover)
						}
						btn.OnClick(func() { bump(delta) }).Children(func() {
							ui.Text(c, label).FontSize(12).TextColor(t.TextMuted)
						})
					}
					nudge("−", T("menu.decreaseSecond"), -1)
					field := ui.Box(c).Width(76).Height(26).Center().Radius(3).
						Background(t.Background)
					field.Children(func() {
						input := ui.TextInputBase(c, &a.seekStepInput).FillWidth().
							Height(20).TextAlign(ui.Center).FontSize(12).
							OnSubmit(a.saveSeekStep)
						// The box draws the look, so it also draws the focus ring.
						if input.Focused() {
							field.Border(1, t.Accent)
						} else {
							field.Border(1, t.Border)
						}
					})
					nudge("+", T("menu.increaseSecond"), 1)
					ui.Text(c, T("common.secondsUnit")).FontSize(11).TextColor(t.TextMuted)
				})
				if a.seekStepErr != "" {
					ui.Text(c, a.seekStepErr).FontSize(11).TextColor(colors(c).danger).Wrap()
				} else {
					ui.Text(c, T("menu.secondsRange")).FontSize(11).TextColor(t.TextMuted)
				}
			})
			dialogFooter(c, func() {
				dialogButton(c, T("common.cancel"), a.closeSeekStep)
				dialogPrimaryButton(c, T("common.apply"), a.saveSeekStep)
			})
		})
	})
}
