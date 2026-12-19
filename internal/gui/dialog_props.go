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

	"github.com/xukongzangpusa/cundi/internal/player"
	"github.com/xukongzangpusa/cundi/internal/pull"
)

// ---- 窗口属性 ----

func (a *App) openProps(cell int) {
	if cell < 0 || cell >= a.playerPage.split {
		cell = a.playerPage.active
	}
	a.propsOpen = true
	a.propsCell = cell
	a.invalidate()
}

func (a *App) closeProps() {
	a.propsOpen = false
	a.invalidate()
}

func (a *App) propsView() {
	cell := &a.playerPage.cells[a.propsCell]
	rows := [][2]string{
		{T("info.windowIndex"), "#" + strconv.Itoa(a.propsCell+1)},
		{T("info.channelName"), orText(a.cellName(a.propsCell), "—")},
		{T("import.streamUrls"), orText(cell.addr, T("info.notConfigured"))},
		{T("info.protocol"), protocolText(cell.addr)},
		{T("info.status"), stateLabel(cell.state)},
		{T("info.decoding"), decodeUseLabel(cell)},
		{T("info.audio"), audioOutputLabel(a, cell)},
	}
	a.dialogCard(a.closeProps, 420, func() {
		ui.Column().Children(func() {
			dialogHeader(T("info.windowProps"), T("info.windowPropsSub"), 420, a.closeProps)
			ui.Column().Style(s.Padding(14), s.Gap(10)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, row := range rows {
					ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
						ui.Text(row[0]).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(74))
						ui.Text(row[1]).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1))
					})
				}
			})
			dialogFooter(func() {
				dialogPrimaryButton(T("common.close"), a.closeProps)
			})
		})
	})
}

// ---- value formatting: real data only, 未提供 when FFmpeg has none ----

func orDash(v string) string {
	if v == "" {
		return T("info.notProvided")
	}
	return v
}

func orText(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

// codecLabel maps FFmpeg's short codec name to the name an operator recognises,
// keeping the profile the container reported. An unknown codec shows its real
// FFmpeg name instead of a guess.
func codecLabel(codec, profile string) string {
	if codec == "" {
		return T("info.notProvided")
	}
	name := codec
	switch strings.ToLower(codec) {
	case "h264":
		name = "H.264 / AVC"
	case "hevc":
		name = "H.265 / HEVC"
	case "mpeg4":
		name = "MPEG-4"
	case "mjpeg":
		name = "MJPEG"
	case "aac":
		name = "AAC"
	case "mp3":
		name = "MP3"
	case "pcm_alaw":
		name = "G.711A"
	case "pcm_mulaw":
		name = "G.711U"
	case "adpcm_g726", "g726":
		name = "G.726"
	case "opus":
		name = "Opus"
	}
	if profile != "" {
		return name + T("frag.lparen") + profile + T("frag.rparen")
	}
	return name
}

func resolutionLabel(w, h int) string {
	if w <= 0 || h <= 0 {
		return T("info.notProvided")
	}
	return strconv.Itoa(w) + "×" + strconv.Itoa(h)
}

func frameRateLabel(fps float64) string {
	if fps <= 0 {
		return T("info.notProvided")
	}
	return strconv.FormatFloat(fps, 'f', 2, 64) + " fps"
}

func sampleRateLabel(rate int) string {
	if rate <= 0 {
		return T("info.notProvided")
	}
	return strconv.FormatFloat(float64(rate)/1000, 'f', -1, 64) + " kHz"
}

func channelLabel(a player.TrackInfo) string {
	if a.Channels <= 0 {
		return T("info.notProvided")
	}
	if a.Layout != "" {
		return a.Layout + T("frag.lparen") + strconv.Itoa(a.Channels) + T("frag.channelsParen")
	}
	return strconv.Itoa(a.Channels) + T("frag.channels")
}

func bitrateLabel(bps int64) string {
	if bps <= 0 {
		return T("info.notProvided")
	}
	if bps >= 1_000_000 {
		return strconv.FormatFloat(float64(bps)/1_000_000, 'f', 2, 64) + " Mbps"
	}
	return strconv.Itoa(int(bps/1000)) + " kbps"
}

// protocolText names a window's transport, marking one this build refuses.
func protocolText(addr string) string {
	if strings.TrimSpace(addr) == "" {
		return T("info.notConfigured")
	}
	if isLocalAddress(addr) {
		return T("info.localFile")
	}
	proto := pull.Detect(addr)
	if proto == "" {
		return T("info.unrecognized")
	}
	label := protocolLabel(proto)
	if !pull.Supported(proto) {
		return label + T("info.unsupportedParen")
	}
	return label
}

func decodeUseLabel(cell *playerCell) string {
	switch cell.state {
	case cellPlaying, cellLoading, cellReconnecting:
		return T("info.inUse")
	default:
		return T("info.notInUse")
	}
}

func audioOutputLabel(a *App, cell *playerCell) string {
	if !a.playerPage.audioOn || !cell.audio {
		return T("player.mute")
	}
	return T("player.soundOn")
}
