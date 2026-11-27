// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"strconv"
	"time"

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

func (a *App) streamInfoView(c *ui.Context) {
	st := &a.streamInfo
	t := c.Theme()
	dialogCard(c, a.closeStreamInfo, 780, func() {
		ui.Column(c).Height(dialogHeight(c, 540)).Children(func() {
			dialogHeader(c, T("info.title"), T("info.subtitle"), 780, a.closeStreamInfo)
			ui.Row(c).Grow(1).FillWidth().Gap(12).Padding(12, 14).Children(func() {
				a.streamInfoList(c)
				// The detail pane scrolls: at 适中/更大 the logical window is
				// shorter, and every field must stay reachable. The right gutter
				// keeps the content clear of the overlay scroll bar. Selectable
				// lets the operator drag over any field — value, label or log
				// line — and copy it from the menu, the way an inspector's text
				// is taken away.
				ui.Scroll(c).Grow(1).FillHeight().Children(func() {
					ui.Column(c).FillWidth().Padding(0, 14, 0, 0).Selectable().
						Children(func() { a.streamInfoDetail(c) })
				})
			})
			dialogFooter(c, func() {
				ui.Checkbox(c, &st.auto, T("info.autoRefresh")).FontSize(12).
					Cursor(ui.CursorPointer)
				ui.Textf(c, T("info.updatedAt"), st.updated.Format("15:04:05")).
					FontSize(11).TextColor(t.TextMuted)
				ui.Spacer(c)
				dialogButton(c, T("common.refresh"), func() {
					st.updated = time.Now()
					a.invalidate()
				})
				dialogPrimaryButton(c, T("common.close"), a.closeStreamInfo)
			})
		})
	})
	// Refresh once a second, but only while the dialog is visible and the box is
	// ticked; the pass that refreshes schedules the next one.
	if st.open && st.auto {
		if wait := time.Until(st.updated.Add(time.Second)); wait > 0 {
			c.After(wait)
		} else {
			st.updated = time.Now()
			a.invalidate()
		}
	}
}

func (a *App) streamInfoList(c *ui.Context) {
	st := &a.streamInfo
	t := c.Theme()
	p := colors(c)
	ui.Column(c).Width(190).FillHeight().Background(p.surface2).Radius(0).
		Border(1, t.Border).Clip().Children(func() {
		ui.Scroll(c).Fill().FillWidth().Children(func() {
			ui.Column(c).Padding(4).Gap(1).Children(func() {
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
					row := ui.Row(c).FillWidth().Padding(4, 6).Gap(6).Radius(6).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					bg := ui.Transparent
					switch {
					case i == st.cell:
						bg = p.soft
					case row.Hovered():
						bg = t.SurfacePressed
					}
					row.Background(bg).
						OnClick(func() { st.cell = i; st.updated = time.Now(); a.invalidate() }).
						Children(func() {
							ui.Box(c).Size(7, 7).Radius(999).Background(ink)
							ui.Text(c, a.cellName(i)).FontSize(12).TextColor(t.Text).
								Grow(1).SingleLine().Ellipsis("…")
							ui.Textf(c, "%d", i+1).FontSize(11).TextColor(p.placeholder)
						})
				}
			})
		})
	})
}

func (a *App) streamInfoDetail(c *ui.Context) {
	st := &a.streamInfo
	cell := &a.playerPage.cells[st.cell]
	var info player.Info
	if cell.stream != nil {
		info = cell.stream.Info()
	}
	a.infoSection(c, T("info.video"), [][2]string{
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
	a.infoSection(c, T("info.audio"), audio)
	a.infoSection(c, T("info.stream"), [][2]string{
		{T("info.windowName"), a.cellName(st.cell)},
		{T("import.streamUrls"), orText(cell.addr, T("info.notConfigured"))},
		{T("info.protocol"), protocolText(cell.addr)},
		{T("info.status"), stateLabel(cell.state)},
		{T("info.container"), orDash(info.Container)},
		{T("info.audioOutput"), audioOutputLabel(a, cell)},
	})
	a.infoSection(c, T("info.log"), nil)
	a.streamLogs(c, cell)
}

// infoSection is one titled table of key/value rows; a nil rows slice draws only
// the title, which the log section follows. IINA's inspector keeps roomy rows
// with a hairline between them, so the eye scans one attribute at a time; the
// whole pane is Selectable, so any value is a drag and a right-click away from
// the clipboard.
func (a *App) infoSection(c *ui.Context, title string, rows [][2]string) {
	t := c.Theme()
	hair := ui.RGBA(255, 255, 255, 0.06)
	if !t.Dark {
		hair = ui.RGBA(0, 0, 0, 0.06)
	}
	ui.Text(c, title).Bold().FontSize(13).TextColor(t.Text).Padding(5, 0)
	for idx, row := range rows {
		idx, row := idx, row
		ui.Column(c).FillWidth().Children(func() {
			ui.Row(c).FillWidth().Gap(8).Height(24).AlignItems(ui.Center).Children(func() {
				ui.Text(c, row[0]).FontSize(12).TextColor(t.TextMuted).Width(84)
				ui.Text(c, row[1]).FontSize(12).TextColor(t.Text).Grow(1).
					SingleLine().Ellipsis("…").Tooltip(row[1])
			})
			if idx < len(rows)-1 {
				ui.Box(c).Height(1).FillWidth().Background(hair)
			}
		})
	}
}

// streamLogs is the window's real log ring, oldest first, in a monospace-looking
// block with a colored level dot.
func (a *App) streamLogs(c *ui.Context, cell *playerCell) {
	t := c.Theme()
	p := colors(c)
	ui.Box(c).FillWidth().Height(94).Background(p.surface2).Radius(0).
		Border(1, t.Border).Clip().Children(func() {
		if len(cell.logs) == 0 {
			ui.Box(c).Fill().Center().Children(func() {
				ui.Text(c, T("info.noLog")).FontSize(12).TextColor(p.placeholder)
			})
			return
		}
		ui.Scroll(c).Fill().FillWidth().Children(func() {
			// The right gutter keeps the text clear of this box's own overlay
			// scroll bar.
			ui.Column(c).Padding(4, 14, 4, 8).Gap(1).Children(func() {
				for _, l := range cell.logs {
					ink := t.TextMuted
					if l.Level == eventWarn {
						ink = p.warning
					} else if l.Level == eventError {
						ink = p.danger
					}
					ui.Textf(c, "%s  %s", l.Clock, l.Text).
						FontSize(11).TextColor(ink).SingleLine().Ellipsis("…").Tooltip(l.Text)
				}
			})
		})
	})
}
