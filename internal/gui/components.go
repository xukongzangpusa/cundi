// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// icon renders one embedded line icon tinted with color. currentColor in the SVG
// follows the element's text color.
func icon(c *ui.Context, name string, size float32, color ui.Color) ui.Element {
	s := icons[name]
	if s == nil {
		s = icons["close"]
	}
	return ui.Icon(c, s).Size(size, size).TextColor(color)
}

type actKind int

const (
	actPlain  actKind = iota
	actDanger         // red on hover, delete
)

// actionIcon is the prototype's 26×26 iconified action with a hover tooltip.
func actionIcon(c *ui.Context, name, tip string, kind actKind, disabled bool, fn func()) ui.Element {
	p := colors(c)
	col := c.Theme().TextMuted
	if kind == actDanger {
		col = p.danger
	}
	e := ui.ButtonBase(c).Size(26, 26).Center().Radius(6).Cursor(ui.CursorPointer).
		Tooltip(tip).Disabled(disabled).OnClick(fn)
	if e.Hovered() && !disabled {
		e = e.Background(colors(c).wash)
	}
	if disabled {
		e = e.Opacity(0.45)
	}
	return e.Children(func() { icon(c, name, 15, col) })
}

// tag is a neutral outlined label for protocols and node products.
func tag(c *ui.Context, text string) ui.Element {
	t := c.Theme()
	return ui.Text(c, text).FontSize(11).TextColor(t.TextMuted).
		Padding(1, 6).Radius(4).Border(1, t.Border).Background(colors(c).surface2)
}

func dot(c *ui.Context, color ui.Color, size float32) ui.Element {
	return ui.Box(c).Size(size, size).Radius(999).Background(color)
}

// toolbarSep is the gap between two groups of toolbar controls: groups read by
// distance, not by lines.
func toolbarSep(c *ui.Context) {
	ui.Box(c).Width(6)
}

// sidedSurface is a flush panel that meets the picture on a bare colour edge:
// no outer card, no rounded corners and no hairline. The line the prototype
// drew there read as a grey seam pressed against the black stage, so every
// appearance now lets the panel's own fill make the edge, as 影院 always did.
func sidedSurface(c *ui.Context, width float32, build func()) ui.Element {
	// The panels share the title and toolbar fill so the panel and the frame read
	// as one surface around the picture.
	fill := c.Theme().Background
	row := ui.Row(c).FillHeight().Children(func() {
		ui.Column(c).Grow(1).FillHeight().Background(fill).Children(build)
	})
	if width > 0 {
		row = row.Width(width)
	}
	return row
}

// emptyState is the placeholder a panel shows when it has nothing to list.
func emptyState(c *ui.Context, text string) ui.Element {
	return ui.Column(c).Fill().Center().Gap(8).Padding(40).Children(func() {
		ui.Text(c, text).FontSize(13).TextColor(colors(c).placeholder)
	})
}

// searchInput is the prototype's .search field: a 24px box with a hairline, a
// 2px corner and no chrome beyond that, so the play list keeps its flat look.
func searchInput(c *ui.Context, value *string, placeholder string, onChange func()) ui.Element {
	t := c.Theme()
	// The panels paint the chrome fill, so fields step up to the surface tone to
	// stay visible.
	fill := t.Surface
	var input ui.Element
	box := ui.Box(c).Grow(1).Height(24).Padding(0, 6).Radius(ctrlRadius(c, 2)).Center().
		Background(fill).Border(1, t.Border).Children(func() {
		input = ui.TextInputBase(c, value).Placeholder(placeholder).FillWidth().FontSize(12).Search()
	})
	if input.Focused() {
		box.Border(1, t.Accent)
	}
	if input.Changed() && onChange != nil {
		onChange()
	}
	return box
}

// pager is the prototype's .gm-pager: 上一页 · page / pages · 下一页 · 共 N 条,
// then 每页 [size] 条 pushed to the right.
func (a *App) pager(c *ui.Context, total int64, page, size int, sizes []int, onPage, onSize func(int)) ui.Element {
	t := c.Theme()
	pages := int((total + int64(size) - 1) / int64(size))
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	pageBtn := func(label string, disabled bool, fn func()) ui.Element {
		e := ui.ButtonBase(c).Height(22).Padding(0, 8).Center().Radius(3).Border(1, t.Border)
		if disabled {
			e = e.Disabled(true).Opacity(0.35)
		} else {
			e = e.Cursor(ui.CursorPointer).OnClick(fn)
			if e.Hovered() {
				e = e.Background(t.SurfaceHover)
			}
		}
		return e.Children(func() {
			ui.Text(c, label).FontSize(11.5).TextColor(t.TextMuted)
		})
	}
	opts := make([]string, len(sizes))
	for i, s := range sizes {
		opts[i] = strconv.Itoa(s)
	}
	cur := strconv.Itoa(size)
	return ui.Row(c).FillWidth().Padding(4, 0, 0, 0).Gap(6).AlignItems(ui.Center).Children(func() {
		pageBtn(T("common.prevPage"), page <= 1, func() { onPage(page - 1) })
		ui.Textf(c, "%d / %d", page, pages).FontSize(11.5).TextColor(t.Accent).Bold()
		pageBtn(T("common.nextPage"), page >= pages, func() { onPage(page + 1) })
		ui.Textf(c, T("common.totalItems"), total).FontSize(11.5).TextColor(t.TextMuted)
		ui.Spacer(c)
		ui.Text(c, T("common.perPage")).FontSize(11.5).TextColor(t.TextMuted)
		c.Key("pager-size")
		if compactSelect(c, &cur, opts, 64).Changed() {
			n, _ := strconv.Atoi(cur)
			if n > 0 {
				onSize(n)
			}
		}
		ui.Text(c, T("common.rowsUnit")).FontSize(11.5).TextColor(t.TextMuted)
	})
}

// ctrlRadius is the corner a control takes: the appearance rounds controls more
// than the old dense layouts did.
func ctrlRadius(_ *ui.Context, base float32) float32 {
	if base < 6 {
		return 6
	}
	return base
}

// popoverSurface styles a PopoverBase panel the way the prototype draws its
// .dropdown: its own surface, a hairline, a 3px corner and one drop shadow. It
// deliberately does not use Popover, whose themed panel leaves a padded frame of
// the window background around the menu.
func popoverSurface(c *ui.Context, minWidth float32, build func()) func(ui.Element) {
	t := c.Theme()
	// The prototype's drop-down: a near-opaque pane of the panel surface, one
	// hairline, an 8px corner and a deep shadow that lifts it off the stage.
	radius, pad, blur := float32(8), float32(4), float32(32)
	return func(panel ui.Element) {
		panel.MinWidth(minWidth).Padding(pad, 0).Radius(radius).Background(t.Surface.Alpha(0.92)).
			Border(1, t.Border).Shadow(0, 12, blur, 0, ui.RGBA(0, 0, 0, 0.4))
		panel.Children(build)
	}
}

// dialogCard styles DialogBase's panel as a surface card. onClose tears down the
// persistent state that opened the dialog: it runs both for the backdrop (whose
// Clicked is polled during the build) and for the header/footer buttons (whose
// OnClick fires after the build, so a build-local flag would already be reset).
// The backdrop closes only on a press and release both on it, so dragging out of
// the panel never dismisses it.
func dialogCard(c *ui.Context, onClose func(), width float32, build func()) ui.Element {
	t := c.Theme()
	w, h := c.Size()
	// Dialogs are flat sheets: a 10px corner, one hairline and a wide shadow over
	// a deep scrim, as the prototype's auxiliary windows read.
	radius, backdrop, blur := float32(10), ui.RGBA(0, 0, 0, 0.5), float32(40)
	open := true
	el := ui.DialogBase(c, &open, func(backdropEl, panel ui.Element) {
		backdropEl.Background(backdrop)
		panel.Width(width).MaxWidth(w-40).MaxHeight(h-40).
			Background(t.Surface).Border(1, t.Border).Radius(radius).
			Shadow(0, 16, blur, 0, ui.RGBA(0, 0, 0, 0.4)).Clip()
		build()
	})
	if !open {
		onClose()
	}
	return el
}

// dialogHeight caps a fixed-height dialog to the viewport. At 适中/更大 zoom the
// logical window gets shorter, and without this cap the footer would be cut off.
func dialogHeight(c *ui.Context, max float32) float32 {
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
func dialogHeader(c *ui.Context, title, sub string, width float32, onClose func()) {
	t := c.Theme()
	ui.Column(c).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Padding(10, 14).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, title).FontSize(13.5).FontWeight(600).TextColor(t.Text).
					SingleLine().Ellipsis("…")
				if sub != "" {
					ui.Text(c, sub).FontSize(11.5).TextColor(t.TextMuted).
						SingleLine().Ellipsis("…")
				}
			})
			actionIcon(c, "close", T("common.close"), actPlain, false, onClose)
		})
	})
}

// dialogFooter is the shared action strip: a slightly recessed band and one
// right-aligned row, so every dialog ends the same way. Callers add a Spacer to
// push a secondary action to the left. The footer separates by its own fill.
func dialogFooter(c *ui.Context, build func()) {
	t := c.Theme()
	ui.Column(c).FillWidth().Children(func() {
		ui.Box(c).Height(1).FillWidth().Background(t.Border)
		ui.Row(c).FillWidth().Padding(8, 14).Gap(8).AlignItems(ui.Center).
			Justify(ui.End).Background(t.Background).Children(build)
	})
}

// dialogButton is the dialog's secondary action: the same 26px height, 3px
// corner and 12px label as the main window's buttons, so a dialog does not look
// like a different application.
func dialogButton(c *ui.Context, label string, fn func()) ui.Element {
	return ui.Button(c, label).Height(26).Padding(0, 12).Radius(ctrlRadius(c, 3)).
		FontSize(12).Cursor(ui.CursorPointer).OnClick(fn)
}

// dialogPrimaryButton is the dialog's main action, styled like dialogButton.
func dialogPrimaryButton(c *ui.Context, label string, fn func()) ui.Element {
	return ui.PrimaryButton(c, label).Height(26).Padding(0, 12).Radius(ctrlRadius(c, 3)).
		FontSize(12).Cursor(ui.CursorPointer).OnClick(fn)
}

// dangerButton is the destructive action of a confirmation: a filled danger
// face with a white label, so it never reads like the neutral primary button.
func dangerButton(c *ui.Context, label string, fn func()) ui.Element {
	b := ui.ButtonBase(c).Height(26).Padding(0, 12).Radius(ctrlRadius(c, 3)).Center().
		Cursor(ui.CursorPointer).Background(colors(c).danger).OnClick(fn)
	if b.Hovered() {
		b = b.Opacity(0.9)
	}
	return b.Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(ui.Hex("#ffffff"))
	})
}

// dialogInput is the dialog's single-line field: a flat 26px box with a
// hairline, the same shape as the main window's search field, instead of the
// theme's tall rounded control.
func dialogInput(c *ui.Context, value *string, placeholder string, onSubmit func()) ui.Element {
	t := c.Theme()
	var input ui.Element
	box := ui.Box(c).FillWidth().Height(26).Padding(0, 8).Radius(ctrlRadius(c, 2)).Center().
		Background(t.Background).Border(1, t.Border)
	box.Children(func() {
		input = ui.TextInputBase(c, value).Placeholder(placeholder).FillWidth().
			FontSize(12)
		if onSubmit != nil {
			input = input.OnSubmit(onSubmit)
		}
	})
	if input.Focused() {
		box.Border(1, t.Accent)
	}
	return box
}

// dialogTextArea is dialogInput's multi-line form, with the same hairline box
// so pasted addresses do not look like a different widget set.
func dialogTextArea(c *ui.Context, value *string, placeholder string, height float32) ui.Element {
	t := c.Theme()
	box := ui.Box(c).FillWidth().Height(height).Padding(8, 10).Radius(ctrlRadius(c, 8)).
		Background(t.Background).Border(1, t.Border)
	box.Children(func() {
		ui.TextAreaBase(c, value).Placeholder(placeholder).Fill().FontSize(12)
	})
	return box
}

// compactSelect is the dialog's drop-down: a 24px closed face matching
// dialogInput, and a popup of the app's own menu rows — a hairline pane, 28px
// rows and a wash under the pointer — so a choice never shows as a white accent
// pill. Width is the trigger's width.
func compactSelect(c *ui.Context, value *string, options []string, width float32) ui.Element {
	t := c.Theme()
	p := colors(c)
	sel := ui.SelectBase(c, value)
	trigger := sel.Trigger.Width(width).Height(24).Padding(0, 8).Radius(ctrlRadius(c, 2)).
		Background(t.Background).Border(1, t.Border).Cursor(ui.CursorPointer)
	if trigger.Hovered() {
		trigger = trigger.Background(p.surface2)
	}
	trigger.Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, *value).FontSize(12).TextColor(t.Text).Grow(1).SingleLine().Ellipsis("…")
			icon(c, "down", 11, t.TextMuted)
		})
	})
	sel.Popup(func(panel ui.Element) {
		panel.MinWidth(width).Padding(4, 0).Radius(8).
			Background(t.Surface.Alpha(0.96)).Border(1, t.Border).
			Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.4))
		ui.Scroll(c).FillWidth().MaxHeight(260).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for _, opt := range options {
					opt := opt
					item := sel.Item(opt).FillWidth().Height(28).Padding(0, 10).Radius(6).
						Cursor(ui.CursorPointer)
					ink := t.Text
					switch {
					case item.Highlighted():
						item = item.Background(p.wash)
					case opt == *value:
						ink = t.Accent
					}
					item.Children(func() {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, opt).FontSize(12).TextColor(ink).Grow(1).SingleLine().Ellipsis("…")
							if opt == *value {
								icon(c, "check", 11, t.Accent)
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
func dialogSection(c *ui.Context, build func()) ui.Element {
	t := c.Theme()
	return ui.Column(c).FillWidth().Gap(8).Padding(10, 12).Radius(gapRadius(c)).
		Background(t.Background).Border(1, t.Border).Children(build)
}

// gapRadius is the corner of a recessed group inside a dialog.
func gapRadius(_ *ui.Context) float32 {
	return 10
}

// dialogField is one label/value row inside a dialogSection.
func dialogField(c *ui.Context, label string, build func()) ui.Element {
	t := c.Theme()
	return ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(t.TextMuted).Width(64)
		build()
	})
}
