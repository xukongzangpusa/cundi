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
	attrs := []style.Attr{
		style.Width(26), style.Height(26), style.Align(style.Center), style.Justify(style.Center),
		style.Radius(6), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(colors().wash)),
	}
	if disabled {
		attrs = append(attrs, style.Opacity(0.45))
	}
	e := ui.ButtonBase().Style(attrs...).
		Tooltip(tip).Disabled(disabled).OnClick(fn)
	return e.Children(func() { icon(name, 15, col) })
}

// tag is a neutral outlined label for protocols and node products.
func tag(text string) ui.Element {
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
	attrs := []style.Attr{style.Height(style.Fill)}
	if width > 0 {
		attrs = append(attrs, style.Width(width))
	} else {
		attrs = append(attrs, style.Width(style.Fill))
	}
	return ui.Row().Style(attrs...).Children(func() {
		ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.Background(fill)).Children(build)
	})
}

// emptyState is the placeholder a panel shows when it has nothing to list.
func emptyState(text string) ui.Element {
	return ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(40)).Children(func() {
		ui.Text(text).Style(style.FontSize(13), style.TextColor(colors().placeholder))
	})
}

// searchInput is the prototype's .search field: a 24px box with a hairline, a
// 2px corner and no chrome beyond that, so the play list keeps its flat look.
func (a *App) searchInput(value *string, placeholder string, onChange func()) ui.Element {
	// The panels paint the chrome fill, so fields step up to the surface tone to
	// stay visible.
	fill := style.Palette.Surface
	box := ui.Box().Style(style.Grow(1), style.Height(24), style.Padding(0, 6), style.Radius(ctrlRadius(2)), style.Align(style.Center), style.Justify(style.Center), style.Background(fill), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Focused(style.BorderColor(style.Palette.Accent))).Children(func() {
		input := a.textInput(value).Placeholder(placeholder).Search().Style(style.Width(style.Fill), style.FontSize(12))
		if onChange != nil {
			input.OnChange(onChange)
		}
	})
	return box
}

// pager is the prototype's .gm-pager: 上一页 · page / pages · 下一页 · 共 N 条,
// then 每页 [size] 条 pushed to the right.
func (a *App) pager(total int64, page, size int, sizes []int, onPage, onSize func(int)) ui.Element {
	pages := int((total + int64(size) - 1) / int64(size))
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	pageBtn := func(label string, disabled bool, fn func()) ui.Element {
		attrs := []style.Attr{style.Height(22), style.Padding(0, 8), style.Align(style.Center), style.Justify(style.Center), style.Radius(3), style.BorderWidth(1), style.BorderColor(style.Palette.Border)}
		if disabled {
			attrs = append(attrs, style.Opacity(0.35))
		} else {
			attrs = append(attrs, style.Cursor(style.CursorPointer), style.Hover(style.Background(style.Palette.SurfaceHover)))
		}
		e := ui.ButtonBase().Style(attrs...).Disabled(disabled)
		if !disabled {
			e = e.OnClick(fn)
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
		a.compactSelect(&cur, opts, 64, func() {
			n, _ := strconv.Atoi(cur)
			if n > 0 {
				onSize(n)
			}
		}).Key("pager-size")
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
		panel.Style(style.MinWidth(minWidth), style.Padding(pad, 0), style.Radius(radius), style.Background(style.Palette.Surface.Alpha(0.92)),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: blur, Spread: 0, Color: style.RGBA(0, 0, 0, 0.4)}))
		panel.Children(build)
	}
}

// dialogCard styles DialogBase's panel as a surface card. onClose tears down the
// persistent state that opened the dialog: it runs both for the backdrop and
// for the header/footer buttons.
// The backdrop closes only on a press and release both on it, so dragging out of
// the panel never dismisses it.
func (a *App) dialogCard(onClose func(), width float32, build func()) ui.Element {
	c := ui.Current()
	sz := c.Size().Peek()
	w, h := sz.Width, sz.Height
	// Dialogs are flat sheets: a 10px corner, one hairline and a wide shadow over
	// a deep scrim, as the prototype's auxiliary windows read.
	radius, backdrop, blur := float32(10), style.RGBA(0, 0, 0, 0.5), float32(40)
	// Each time the dialog is made its open signal starts true; a backdrop press
	// or Escape closes the layer through it, without the app's own close path
	// having run, so the watch clears the flag that opened the dialog and the
	// dialog region drops it.
	open := ui.NewSignal(true)
	ui.Watch(open.Get, func(on, prev bool) {
		if !on && prev {
			onClose()
			a.touchDialogs()
		}
	})
	ui.DialogBase(open, func(backdropEl, panel ui.Element) {
		backdropEl.Style(style.Background(backdrop))
		panel.Style(style.Width(width), style.MaxWidth(w-40), style.MaxHeight(h-40),
			style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(radius),
			style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: blur, Spread: 0, Color: style.RGBA(0, 0, 0, 0.4)}), style.Overflow(style.Clip))
		build()
	})
	return ui.Box()
}

// dialogHeight caps a fixed-height dialog to the viewport. At 适中/更大 zoom the
// logical window gets shorter, and without this cap the footer would be cut off.
func dialogHeight(max float32) float32 {
	c := ui.Current()
	h := c.Size().Peek().Height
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
	return ui.Button(label).Style(style.Height(26), style.Padding(0, 12), style.Radius(ctrlRadius(3)), style.FontSize(12), style.Cursor(style.CursorPointer)).OnClick(fn)
}

// dialogPrimaryButton is the dialog's main action, styled like dialogButton.
func dialogPrimaryButton(label string, fn func()) ui.Element {
	return ui.PrimaryButton(label).Style(style.Height(26), style.Padding(0, 12), style.Radius(ctrlRadius(3)), style.FontSize(12), style.Cursor(style.CursorPointer)).OnClick(fn)
}

// dangerButton is the destructive action of a confirmation: a filled danger
// face with a white label, so it never reads like the neutral primary button.
func dangerButton(label string, fn func()) ui.Element {
	b := ui.ButtonBase().Style(style.Height(26), style.Padding(0, 12), style.Radius(ctrlRadius(3)), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.Background(colors().danger), style.Hover(style.Opacity(0.9))).OnClick(fn)
	return b.Children(func() {
		ui.Text(label).Style(style.FontSize(12), style.TextColor(style.Hex("#ffffff")))
	})
}

// dialogInput is the dialog's single-line field: a flat 26px box with a
// hairline, the same shape as the main window's search field, instead of the
// theme's tall rounded control.
// dialogInputSig is dialogInput that also hands back the signal the field is
// bound to, so hints beside it can follow what the operator types without
// rebuilding the dialog (which would take the focus away).
func (a *App) dialogInputSig(value *string, placeholder string, onSubmit func()) (ui.Element, *ui.Signal[string]) {
	sig := ui.NewSignal(*value)
	box := ui.Box().Style(style.Width(style.Fill), style.Height(26), style.Padding(0, 8), style.Radius(ctrlRadius(2)), style.Align(style.Center), style.Justify(style.Center), style.Background(style.Palette.
		Background), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Focused(style.BorderColor(style.Palette.Accent)))
	box.Children(func() {
		input := ui.TextInputBase(sig).Placeholder(placeholder).OnChange(func() { *value = sig.Peek() })
		if onSubmit != nil {
			input = input.OnSubmit(onSubmit)
		}
		input.Style(style.Width(style.Fill), style.FontSize(12))
	})
	return box, sig
}

func (a *App) dialogInput(value *string, placeholder string, onSubmit func()) ui.Element {
	box := ui.Box().Style(style.Width(style.Fill), style.Height(26), style.Padding(0, 8), style.Radius(ctrlRadius(2)), style.Align(style.Center), style.Justify(style.Center), style.Background(style.Palette.
		Background), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Focused(style.BorderColor(style.Palette.Accent)))
	box.Children(func() {
		input := a.textInput(value).Placeholder(placeholder)
		if onSubmit != nil {
			input = input.OnSubmit(onSubmit)
		}
		input.Style(style.Width(style.Fill), style.FontSize(12))
	})
	return box
}

// dialogTextArea is dialogInput's multi-line form, with the same hairline box
// so pasted addresses do not look like a different widget set.
func (a *App) dialogTextArea(value *string, placeholder string, height float32) ui.Element {
	box := ui.Box().Style(style.Width(style.Fill), style.Height(height), style.Padding(8, 10), style.Radius(ctrlRadius(8)), style.Background(style.Palette.
		Background), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Focused(style.BorderColor(style.Palette.Accent)))
	box.Children(func() {
		a.textArea(value).Placeholder(placeholder).Style(style.Width(style.Fill), style.Height(style.Fill), style.FontSize(12))
	})
	return box
}

// compactSelect is the dialog's drop-down: a 24px closed face matching
// dialogInput, and a popup of the app's own menu rows — a hairline pane, 28px
// rows and a wash under the pointer — so a choice never shows as a white accent
// pill. Width is the trigger's width.
func (a *App) compactSelect(value *string, options []string, width float32, onChange ...func()) ui.Element {
	p := colors()
	// The value is often a local derived from state (the pager's page size, a
	// dialog's current pick): a fresh signal seeded from it is enough. Only the
	// open state must persist across the popup's own rebuilds.
	sig := ui.NewSignal(*value)
	sel := ui.SelectBaseOpen(sig, a.keyedBool("select:"+callerKey(), false))
	trigger := sel.Trigger.Style(style.Width(width), style.Height(24), style.Padding(0, 8), style.Radius(ctrlRadius(2)),
		style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(p.surface2)))
	trigger.OnChange(func() {
		*value = sig.Peek()
		for _, fn := range onChange {
			if fn != nil {
				fn()
			}
		}
	})
	trigger.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Text(func() string { return sig.Get() }).Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"))
			icon("down", 11, style.Palette.TextMuted)
		})
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(style.MinWidth(width), style.Padding(4, 0), style.Radius(8),
			style.Background(style.Palette.Surface.Alpha(0.96)), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: 0, Color: style.RGBA(0, 0, 0, 0.4)}))
		ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(260)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
				for _, opt := range options {
					opt := opt
					chosen := func() bool { return sig.Get() == opt }
					item := sel.Item(opt).Style(style.Width(style.Fill), style.Height(28), style.Padding(0, 10), style.Radius(6),
						style.Cursor(style.CursorPointer), style.Focused(style.Background(p.wash)))
					item.Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
							ui.Text(opt).Style(style.FontSize(12), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"),
								style.Dynamic(func() style.Attr {
									if chosen() {
										return style.TextColor(style.Palette.Accent)
									}
									return style.TextColor(style.Palette.Text)
								}))
							ui.Show(chosen, func() {
								icon("check", 11, style.Palette.Accent)
							})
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
