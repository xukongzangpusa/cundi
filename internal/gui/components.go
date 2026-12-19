// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// icon renders one embedded line icon tinted with color. currentColor in the SVG
// follows the element's text color.
func icon(name string, size float32, color style.Color) ui.Element {
	s := icons[name]
	if s == nil {
		s = icons["close"]
	}
	return ui.Icon(s).Style(style.Width(size), style.Height(size), style.TextColor(color))
}

type actKind int

const (
	actPlain  actKind = iota
	actDanger         // red on hover, delete
)

// actionIcon is the prototype's 26×26 iconified action with a hover tooltip.
func actionIcon(name, tip string, kind actKind, disabled bool, fn func()) ui.Element {
	p := colors()
	col := style.Palette.TextMuted
	if kind == actDanger {
		col = p.danger
	}
	e := ui.ButtonBase().Style(style.Width(26), style.Height(26), style.Align(style.Center), style.Justify(style.Center), style.Radius(6), style.Cursor(style.CursorPointer)).
		Tooltip(tip).Disabled(disabled).OnClick(fn)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if e.Hovered() && !disabled {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		e = e.Background(colors().wash)
	}
	if disabled {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		e = e.Style(ui.LiveOpacity(0.45))
	}
	return e.Children(func() { icon(name, 15, col) })
}

// tag is a neutral outlined label for protocols and node products.
func tag(text string) ui.Element {
	// TODO(mygo 1.0): .Background(colors().surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Text(text).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Padding(1, 6), style.Radius(4), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Background(colors().surface2))
}

func dot(color style.Color, size float32) ui.Element {
	return ui.Box().Style(style.Width(size), style.Height(size), style.Radius(999), style.Background(color))
}

// toolbarSep is the gap between two groups of toolbar controls: groups read by
// distance, not by lines.
func toolbarSep() {
	ui.Box().Style(style.Width(6))
}

// sidedSurface is a flush panel that meets the picture on a bare colour edge:
// no outer card, no rounded corners and no hairline. The line the prototype
// drew there read as a grey seam pressed against the black stage, so every
// appearance now lets the panel's own fill make the edge, as 影院 always did.
func sidedSurface(width float32, build func()) ui.Element {
	// The panels share the title and toolbar fill so the panel and the frame read
	// as one surface around the picture.
	fill := style.Palette.Background
	row := ui.Row().Style(style.Height(style.Fill)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.Background(fill)).Children(build)
	})
	if width > 0 {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		row = row.Width(width)
	}
	return row
}

// emptyState is the placeholder a panel shows when it has nothing to list.
func emptyState(text string) ui.Element {
	return ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(40)).Children(func() {
		// TODO(mygo 1.0): .TextColor(colors().placeholder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(style.FontSize(13), style.TextColor(colors().placeholder))
	})
}

// searchInput is the prototype's .search field: a 24px box with a hairline, a
// 2px corner and no chrome beyond that, so the play list keeps its flat look.
func searchInput(value *string, placeholder string, onChange func()) ui.Element {
	// The panels paint the chrome fill, so fields step up to the surface tone to
	// stay visible.
	fill := style.Palette.Surface
	var input ui.Element
	// TODO(mygo 1.0): .Radius(ctrlRadius(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Style(style.Grow(1), style.Height(24), style.Padding(0, 6), style.Radius(ctrlRadius(2)), style.Align(style.Center), style.Justify(style.Center), style.Background(fill), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border)).Children(func() {
		input = ui.TextInputBase(value).Placeholder(placeholder).Search().Style(style.Width(style.Fill), style.FontSize(12))
	})
	if input.Focused() {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		box.Border(1, style.Palette.Accent)
	}
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if input.Changed() && onChange != nil {
		onChange()
	}
	return box
}

// pager is the prototype's .gm-pager: 上一页 · page / pages · 下一页 · 共 N 条,
// then 每页 [size] 条 pushed to the right.
func (a *App) pager(total int64, page, size int, sizes []int, onPage, onSize func(int)) ui.Element {
	c := ui.Current()
	pages := int((total + int64(size) - 1) / int64(size))
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	pageBtn := func(label string, disabled bool, fn func()) ui.Element {
		e := ui.ButtonBase().Style(style.Height(22), style.Padding(0, 8), style.Align(style.Center), style.Justify(style.Center), style.Radius(3), style.BorderWidth(1), style.BorderColor(style.Palette.Border))
		if disabled {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			e = e.Disabled(true).Style(ui.LiveOpacity(0.35))
		} else {
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			e = e.Cursor(style.CursorPointer).OnClick(fn)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if e.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				e = e.Background(style.Palette.SurfaceHover)
			}
		}
		return e.Children(func() {
			ui.Text(label).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted))
		})
	}
	opts := make([]string, len(sizes))
	for i, s := range sizes {
		opts[i] = strconv.Itoa(s)
	}
	cur := strconv.Itoa(size)
	return ui.Row().Style(style.Width(style.Fill), style.Padding(4, 0, 0, 0), style.Gap(6), style.Align(style.Center)).Children(func() {
		pageBtn(T("common.prevPage"), page <= 1, func() { onPage(page - 1) })
		ui.Textf("%d / %d", page, pages).Style(style.FontSize(11.5), style.TextColor(style.Palette.Accent), style.FontWeight(style.Bold))
		pageBtn(T("common.nextPage"), page >= pages, func() { onPage(page + 1) })
		ui.Textf(T("common.totalItems"), total).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted))
		ui.Spacer()
		ui.Text(T("common.perPage")).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted))
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("pager-size")
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if compactSelect(&cur, opts, 64).Changed() {
			n, _ := strconv.Atoi(cur)
			if n > 0 {
				onSize(n)
			}
		}
		ui.Text(T("common.rowsUnit")).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted))
	})
}

// ctrlRadius is the corner a control takes: the appearance rounds controls more
// than the old dense layouts did.
func ctrlRadius(base float32) float32 {
	if base < 6 {
		return 6
	}
	return base
}

// popoverSurface styles a PopoverBase panel the way the prototype draws its
// .dropdown: its own surface, a hairline, a 3px corner and one drop shadow. It
// deliberately does not use Popover, whose themed panel leaves a padded frame of
// the window background around the menu.
func popoverSurface(minWidth float32, build func()) func(ui.Element) {
	// The prototype's drop-down: a near-opaque pane of the panel surface, one
	// hairline, an 8px corner and a deep shadow that lifts it off the stage.
	radius, pad, blur := float32(8), float32(4), float32(32)
	return func(panel ui.Element) {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		panel.MinWidth(minWidth).Padding(pad, 0).Radius(radius).Background(style.Palette.Surface.Alpha(0.92)).
			Border(1, style.Palette.Border).Shadow(0, 12, blur, 0, style.RGBA(0, 0, 0, 0.4))
		panel.Children(build)
	}
}

// dialogCard styles DialogBase's panel as a surface card. onClose tears down the
// persistent state that opened the dialog: it runs both for the backdrop (whose
// Clicked is polled during the build) and for the header/footer buttons (whose
// OnClick fires after the build, so a build-local flag would already be reset).
// The backdrop closes only on a press and release both on it, so dragging out of
// the panel never dismisses it.
func dialogCard(onClose func(), width float32, build func()) ui.Element {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, h := c.Size()
	// Dialogs are flat sheets: a 10px corner, one hairline and a wide shadow over
	// a deep scrim, as the prototype's auxiliary windows read.
	radius, backdrop, blur := float32(10), style.RGBA(0, 0, 0, 0.5), float32(40)
	open := true
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	el := ui.DialogBase(&open, func(backdropEl, panel ui.Element) {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		backdropEl.Background(backdrop)
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxHeight is an attribute now: put s.MaxHeight(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Width(width).MaxWidth(w-40).MaxHeight(h-40).
			Background(style.Palette.Surface).Border(1, style.Palette.Border).Radius(radius).
			Shadow(0, 16, blur, 0, style.RGBA(0, 0, 0, 0.4)).Clip()
		build()
	})
	if !open {
		onClose()
	}
	return el
}

// dialogHeight caps a fixed-height dialog to the viewport. At 适中/更大 zoom the
// logical window gets shorter, and without this cap the footer would be cut off.
func dialogHeight(max float32) float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, h := c.Size()
	if h-40 < max {
		return h - 40
	}
	return max
}

// dialogHeader is the shared dialog masthead: a 14.5px title with an optional
// one line explanation under it, the close button on the right and one hairline
// before the body. It sits on the panel surface instead of a tinted band, which
// keeps the card looking like one piece.
func dialogHeader(title, sub string, width float32, onClose func()) {
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Padding(10, 14), style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
				ui.Text(title).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(style.Palette.Text), style.SingleLine(true), style.Ellipsis("…"))
				if sub != "" {
					ui.Text(sub).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				}
			})
			actionIcon("close", T("common.close"), actPlain, false, onClose)
		})
	})
}

// dialogFooter is the shared action strip: a slightly recessed band and one
// right-aligned row, so every dialog ends the same way. Callers add a Spacer to
// push a secondary action to the left. The footer separates by its own fill.
func dialogFooter(build func()) {
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(style.Palette.Border))
		ui.Row().Style(style.Width(style.Fill), style.Padding(8, 14), style.Gap(8), style.Align(style.Center), style.Justify(style.End), style.Background(style.Palette.
			Background)).Children(build)
	})
}

// dialogButton is the dialog's secondary action: the same 26px height, 3px
// corner and 12px label as the main window's buttons, so a dialog does not look
// like a different application.
func dialogButton(label string, fn func()) ui.Element {
	// TODO(mygo 1.0): .Radius(ctrlRadius(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Button(label).Style(style.Height(26), style.Padding(0, 12), style.Radius(ctrlRadius(3)), style.FontSize(12), style.Cursor(style.CursorPointer)).OnClick(fn)
}

// dialogPrimaryButton is the dialog's main action, styled like dialogButton.
func dialogPrimaryButton(label string, fn func()) ui.Element {
	// TODO(mygo 1.0): .Radius(ctrlRadius(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.PrimaryButton(label).Style(style.Height(26), style.Padding(0, 12), style.Radius(ctrlRadius(3)), style.FontSize(12), style.Cursor(style.CursorPointer)).OnClick(fn)
}

// dangerButton is the destructive action of a confirmation: a filled danger
// face with a white label, so it never reads like the neutral primary button.
func dangerButton(label string, fn func()) ui.Element {
	// TODO(mygo 1.0): .Radius(ctrlRadius(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(colors().danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Style(style.Height(26), style.Padding(0, 12), style.Radius(ctrlRadius(3)), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.Background(colors().danger)).OnClick(fn)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		b = b.Style(ui.LiveOpacity(0.9))
	}
	return b.Children(func() {
		ui.Text(label).Style(style.FontSize(12), style.TextColor(style.Hex("#ffffff")))
	})
}

// dialogInput is the dialog's single-line field: a flat 26px box with a
// hairline, the same shape as the main window's search field, instead of the
// theme's tall rounded control.
func dialogInput(value *string, placeholder string, onSubmit func()) ui.Element {
	var input ui.Element
	// TODO(mygo 1.0): .Radius(ctrlRadius(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Style(style.Width(style.Fill), style.Height(26), style.Padding(0, 8), style.Radius(ctrlRadius(2)), style.Align(style.Center), style.Justify(style.Center), style.Background(style.Palette.
		Background), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border))
	box.Children(func() {
		input = ui.TextInputBase(value).Placeholder(placeholder).Style(style.Width(style.Fill), style.FontSize(12))
		if onSubmit != nil {
			input = input.OnSubmit(onSubmit)
		}
	})
	if input.Focused() {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		box.Border(1, style.Palette.Accent)
	}
	return box
}

// dialogTextArea is dialogInput's multi-line form, with the same hairline box
// so pasted addresses do not look like a different widget set.
func dialogTextArea(value *string, placeholder string, height float32) ui.Element {
	// TODO(mygo 1.0): .Radius(ctrlRadius(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Style(style.Width(style.Fill), style.Height(height), style.Padding(8, 10), style.Radius(ctrlRadius(8)), style.Background(style.Palette.
		Background), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border))
	box.Children(func() {
		ui.TextAreaBase(value).Placeholder(placeholder).Style(style.Width(style.Fill), style.Height(style.Fill), style.FontSize(12))
	})
	return box
}

// compactSelect is the dialog's drop-down: a 24px closed face matching
// dialogInput, and a popup of the app's own menu rows — a hairline pane, 28px
// rows and a wash under the pointer — so a choice never shows as a white accent
// pill. Width is the trigger's width.
func compactSelect(value *string, options []string, width float32) ui.Element {
	p := colors()
	sel := ui.SelectBase(value)
	// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
	trigger := sel.Trigger.Width(width).Height(24).Padding(0, 8).Radius(ctrlRadius(2)).
		Background(style.Palette.Background).Border(1, style.Palette.Border).Cursor(style.CursorPointer)
	if trigger.Hovered() {
		trigger = trigger.Background(p.surface2)
	}
	trigger.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Text(*value).Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"))
			icon("down", 11, style.Palette.TextMuted)
		})
	})
	sel.Popup(func(panel ui.Element) {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		panel.MinWidth(width).Padding(4, 0).Radius(8).
			Background(style.Palette.Surface.Alpha(0.96)).Border(1, style.Palette.Border).
			Shadow(0, 12, 32, 0, style.RGBA(0, 0, 0, 0.4))
		ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(260)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
				for _, opt := range options {
					opt := opt
					// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
					item := sel.Item(opt).FillWidth().Height(28).Padding(0, 10).Radius(6).
						Cursor(style.CursorPointer)
					ink := style.Palette.Text
					switch {
					case item.Highlighted():
						item = item.Background(p.wash)
					case opt == *value:
						ink = style.Palette.Accent
					}
					item.Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
							ui.Text(opt).Style(style.FontSize(12), style.TextColor(ink), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"))
							if opt == *value {
								icon("check", 11, style.Palette.Accent)
							}
						})
					})
				}
			})
		})
	})
	return trigger
}

// dialogSection is a recessed group of related fields inside a dialog body.
func dialogSection(build func()) ui.Element {
	// TODO(mygo 1.0): .Radius(gapRadius()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Padding(10, 12), style.Radius(gapRadius()), style.Background(style.Palette.
		Background), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border)).Children(build)
}

// gapRadius is the corner of a recessed group inside a dialog.
func gapRadius() float32 {
	return 10
}

// dialogField is one label/value row inside a dialogSection.
func dialogField(label string, build func()) ui.Element {
	return ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Text(label).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Width(64))
		build()
	})
}
