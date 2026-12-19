// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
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
func (a *App) seekStepView() {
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
	dialogCard(a.closeSeekStep, 280, func() {
		ui.Column().Children(func() {
			dialogHeader(T("menu.seekStep"), T("menu.seekStepHint"), 280, a.closeSeekStep)
			ui.Column().Style(s.Padding(18, 16), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Justify(s.Center), s.Align(s.Center), s.Gap(6)).Children(func() {
					nudge := func(label, tip string, delta int) {
						btn := ui.ButtonBase().Style(s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Cursor(s.CursorPointer)).Tooltip(tip)
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if btn.Hovered() {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							btn = btn.Background(s.Palette.SurfaceHover)
						}
						btn.OnClick(func() { bump(delta) }).Children(func() {
							ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						})
					}
					nudge("−", T("menu.decreaseSecond"), -1)
					field := ui.Box().Style(s.Width(76), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Radius(3), s.Background(s.Palette.
						Background))
					field.Children(func() {
						// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.seekStepInput in a *ui.Signal and pass it
						input := ui.TextInputBase(&a.seekStepInput).
							OnSubmit(a.saveSeekStep).Style(s.Width(s.Fill), s.Height(20), s.TextAlign(s.Center), s.FontSize(12))

						// The box draws the look, so it also draws the focus ring.
						if input.Focused() {
							// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
							field.Border(1, s.Palette.Accent)
						} else {
							// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
							field.Border(1, s.Palette.Border)
						}
					})
					nudge("+", T("menu.increaseSecond"), 1)
					ui.Text(T("common.secondsUnit")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.seekStepErr != "" {
					// TODO(mygo 1.0): .TextColor(colors().danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(a.seekStepErr).Style(s.FontSize(11), s.TextColor(colors().danger))
				} else {
					ui.Text(T("menu.secondsRange")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
			})
			dialogFooter(func() {
				dialogButton(T("common.cancel"), a.closeSeekStep)
				dialogPrimaryButton(T("common.apply"), a.saveSeekStep)
			})
		})
	})
}
