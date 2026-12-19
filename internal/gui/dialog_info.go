// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/player"
)

// ---- 流信息 ----

// openStreamInfo shows the stream information dialog for one window, or the
// selected window when cell is -1.
func (a *App) openStreamInfo(cell int) {
	st := &a.streamInfo
	if cell < 0 || cell >= a.playerPage.split {
		cell = a.playerPage.active
	}
	st.open = true
	st.cell = cell
	st.auto = true
	st.updated = time.Now()
	a.invalidate()
}

func (a *App) closeStreamInfo() {
	a.streamInfo.open = false
	a.invalidate()
}

func (a *App) streamInfoView() {
	c := ui.Current()
	st := &a.streamInfo

	dialogCard(a.closeStreamInfo, 780, func() {
		ui.Column().Style(s.Height(dialogHeight(540))).Children(func() {
			dialogHeader(T("info.title"), T("info.subtitle"), 780, a.closeStreamInfo)
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Gap(12), s.Padding(12, 14)).Children(func() {
				a.streamInfoList()
				// The detail pane scrolls: at 适中/更大 the logical window is
				// shorter, and every field must stay reachable. The right gutter
				// keeps the content clear of the overlay scroll bar. Selectable
				// lets the operator drag over any field — value, label or log
				// line — and copy it from the menu, the way an inspector's text
				// is taken away.
				ui.ScrollView().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(0, 14, 0, 0)).Selectable().
						Children(func() { a.streamInfoDetail() })
				})
			})
			dialogFooter(func() {
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep st.auto in a *ui.Signal and pass it
				ui.Checkbox(&st.auto, T("info.autoRefresh")).Style(s.FontSize(12), s.Cursor(s.CursorPointer))
				ui.Textf(T("info.updatedAt"), st.updated.Format("15:04:05")).
					Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				ui.Spacer()
				dialogButton(T("common.refresh"), func() {
					st.updated = time.Now()
					a.invalidate()
				})
				dialogPrimaryButton(T("common.close"), a.closeStreamInfo)
			})
		})
	})
	// Refresh once a second, but only while the dialog is visible and the box is
	// ticked; the pass that refreshes schedules the next one.
	if st.open && st.auto {
		if wait := time.Until(st.updated.Add(time.Second)); wait > 0 {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(wait)
		} else {
			st.updated = time.Now()
			a.invalidate()
		}
	}
}

func (a *App) streamInfoList() {
	st := &a.streamInfo

	p := colors()
	// TODO(mygo 1.0): .Background(p.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(190), s.Height(s.Fill), s.Background(p.surface2), s.Radius(0), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Overflow(s.Clip)).Children(func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Padding(4), s.Gap(1)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i := 0; i < a.playerPage.split; i++ {
					i := i
					cell := &a.playerPage.cells[i]
					ink := p.placeholder
					switch cell.state {
					case cellPlaying:
						ink = p.success
					case cellError:
						ink = p.danger
					case cellLoading, cellReconnecting:
						ink = p.warning
					}
					// The selected row keeps its well; a row the pointer rests on
					// lights one step up from the panel, so the list answers the
					// hand the way the menus do.
					row := ui.Row().Style(s.Width(s.Fill), s.Padding(4, 6), s.Gap(6), s.Radius(6), s.Align(s.Center), s.Cursor(s.CursorPointer))
					bg := s.Transparent
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					switch {
					case i == st.cell:
						bg = p.soft
					case row.Hovered():
						bg = s.Palette.SurfacePressed
					}
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					row.Background(bg).
						OnClick(func() { st.cell = i; st.updated = time.Now(); a.invalidate() }).
						Children(func() {
							// TODO(mygo 1.0): .Background(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(s.Width(7), s.Height(7), s.Radius(999), s.Background(ink))
							ui.Text(a.cellName(i)).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
							// TODO(mygo 1.0): .TextColor(p.placeholder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("%d", i+1).Style(s.FontSize(11), s.TextColor(p.placeholder))
						})
				}
			})
		})
	})
}

func (a *App) streamInfoDetail() {
	st := &a.streamInfo
	cell := &a.playerPage.cells[st.cell]
	var info player.Info
	if cell.stream != nil {
		info = cell.stream.Info()
	}
	a.infoSection(T("info.video"), [][2]string{
		{T("info.codec"), codecLabel(info.Video.Codec, info.Video.Profile)},
		{T("info.resolution"), resolutionLabel(info.Video.Width, info.Video.Height)},
		{T("info.frameRate"), frameRateLabel(info.Video.FrameRate)},
		{T("info.bitrate"), bitrateLabel(info.Video.BitRate)},
		{T("info.pixelFormat"), orDash(info.Video.PixelFormat)},
		{T("info.decoded"), strconv.FormatUint(info.Decoded, 10) + T("frag.frames")},
	})
	audio := [][2]string{
		{T("info.codec"), codecLabel(info.Audio.Codec, "")},
		{T("info.sampleRate"), sampleRateLabel(info.Audio.SampleRate)},
		{T("info.channels"), channelLabel(info.Audio)},
		{T("info.bitrate"), bitrateLabel(info.Audio.BitRate)},
	}
	if !info.HasAudio {
		audio = [][2]string{{T("info.audioStream"), T("info.noAudio")}}
	}
	a.infoSection(T("info.audio"), audio)
	a.infoSection(T("info.stream"), [][2]string{
		{T("info.windowName"), a.cellName(st.cell)},
		{T("import.streamUrls"), orText(cell.addr, T("info.notConfigured"))},
		{T("info.protocol"), protocolText(cell.addr)},
		{T("info.status"), stateLabel(cell.state)},
		{T("info.container"), orDash(info.Container)},
		{T("info.audioOutput"), audioOutputLabel(a, cell)},
	})
	a.infoSection(T("info.log"), nil)
	a.streamLogs(cell)
}

// infoSection is one titled table of key/value rows; a nil rows slice draws only
// the title, which the log section follows. IINA's inspector keeps roomy rows
// with a hairline between them, so the eye scans one attribute at a time; the
// whole pane is Selectable, so any value is a drag and a right-click away from
// the clipboard.
func (a *App) infoSection(title string, rows [][2]string) {
	c := ui.Current()
	t := c.Theme()
	hair := s.RGBA(255, 255, 255, 0.06)
	if !t.Dark {
		hair = s.RGBA(0, 0, 0, 0.06)
	}
	ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(13), s.TextColor(s.Palette.Text), s.Padding(5, 0))
	for idx, row := range rows {
		idx, row := idx, row
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Height(24), s.Align(s.Center)).Children(func() {
				ui.Text(row[0]).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(84))
				ui.Text(row[1]).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(row[1])
			})
			if idx < len(rows)-1 {
				ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(hair))
			}
		})
	}
}

// streamLogs is the window's real log ring, oldest first, in a monospace-looking
// block with a colored level dot.
func (a *App) streamLogs(cell *playerCell) {
	p := colors()
	// TODO(mygo 1.0): .Background(p.surface2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Width(s.Fill), s.Height(94), s.Background(p.surface2), s.Radius(0), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Overflow(s.Clip)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(cell.logs) == 0 {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.placeholder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(T("info.noLog")).Style(s.FontSize(12), s.TextColor(p.placeholder))
			})
			return
		}
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			// The right gutter keeps the text clear of this box's own overlay
			// scroll bar.
			ui.Column().Style(s.Padding(4, 14, 4, 8), s.Gap(1)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, l := range cell.logs {
					ink := s.Palette.TextMuted
					if l.Level == eventWarn {
						ink = p.warning
					} else if l.Level == eventError {
						ink = p.danger
					}
					ui.Textf("%s  %s", l.Clock, l.Text).
						Style(s.FontSize(11), s.TextColor(ink), s.SingleLine(true), s.Ellipsis("…")).Tooltip(l.Text)
				}
			})
		})
	})
}
