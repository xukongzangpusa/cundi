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
	a.syncInspectorWindows()
	a.touchPlayer()
}

func (a *App) closeStreamInfo() {
	a.streamInfo.open = false
	a.syncInspectorWindows()
	a.touchPlayer()
}

func (a *App) streamInfoList() {
	st := &a.streamInfo

	ui.Column().Style(s.Width(190), s.Height(s.Fill), s.Background(func() s.Color { return colors().surface2 }), s.Radius(0), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Overflow(s.Clip)).Children(func() {
		a.scrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Padding(4), s.Gap(1)).Children(func() {
				for i := 0; i < a.playerPage.split; i++ {
					i := i
					cell := &a.playerPage.cells[i]
					ink := func() s.Color {
						pp := colors()
						switch cell.state {
						case cellPlaying:
							return pp.success
						case cellError:
							return pp.danger
						case cellLoading, cellReconnecting:
							return pp.warning
						}
						return pp.placeholder
					}
					// The selected row keeps its well; a row the pointer rests on
					// lights one step up from the panel, so the list answers the
					// hand the way the menus do.
					bg := func() s.Color {
						if i == st.cell {
							return colors().soft
						}
						return s.Transparent
					}
					ui.Row().Style(s.Width(s.Fill), s.Padding(4, 6), s.Gap(6), s.Radius(6), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Background(bg), s.Hover(s.Background(s.Palette.SurfacePressed))).
						OnClick(func() { st.cell = i; st.updated = time.Now(); a.touchPlayer() }).
						Children(func() {
							ui.Box().Style(s.Width(7), s.Height(7), s.Radius(999), s.Background(ink))
							ui.Text(a.cellName(i)).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
							ui.Textf("%d", i+1).Style(s.FontSize(11), s.TextColor(func() s.Color { return colors().placeholder }))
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
	t := ui.Untrack(c.Theme)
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
	ui.Box().Style(s.Width(s.Fill), s.Height(94), s.Background(func() s.Color { return colors().surface2 }), s.Radius(0), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Overflow(s.Clip)).Children(func() {
		ui.Show(func() bool { return len(cell.logs) == 0 }, func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(T("info.noLog")).Style(s.FontSize(12), s.TextColor(func() s.Color { return colors().placeholder }))
			})
		})
		ui.Show(func() bool { return len(cell.logs) > 0 }, func() {
			a.scrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				// The right gutter keeps the text clear of this box's own overlay
				// scroll bar.
				ui.Column().Style(s.Padding(4, 14, 4, 8), s.Gap(1)).Children(func() {
					for _, l := range cell.logs {
						l := l
						ink := func() s.Color {
							p := colors()
							switch l.Level {
							case eventWarn:
								return p.warning
							case eventError:
								return p.danger
							}
							return s.Palette.TextMuted
						}
						ui.Textf("%s  %s", l.Clock, l.Text).
							Style(s.FontSize(11), s.TextColor(ink), s.SingleLine(true), s.Ellipsis("…")).Tooltip(l.Text)
					}
				})
			})
		})
	})
}
