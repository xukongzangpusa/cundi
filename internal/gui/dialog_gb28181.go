// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/data"
	"github.com/xukongzangpusa/cundi/internal/gbsip"
	"github.com/xukongzangpusa/cundi/internal/pull"
)

// gbState drives 打开 GB28181 流: the device to invite, the protocol it must send
// with, and the local address the operator lets the stream arrive on.
type gbState struct {
	open       bool
	deviceIP   string
	devicePort string
	deviceID   string
	channelID  string
	transport  string
	recvIPs    []string
	recvIP     string
	recvPort   string
	err        string
}

// openGB28181Stream shows the dialog with the defaults an operator expects: the
// standard SIP port, UDP media, an automatic port, and the local address the OS
// would use to reach that device.
func (a *App) openGB28181Stream() {
	st := &a.gb
	st.open = true
	st.err = ""
	if st.devicePort == "" {
		st.devicePort = "5060"
	}
	if st.recvPort == "" {
		st.recvPort = "0"
	}
	if st.transport == "" {
		st.transport = "UDP"
	}
	st.recvIPs = gbsip.LocalIPv4s()
	if dev := net.ParseIP(st.deviceIP); dev != nil && dev.IsLoopback() {
		// The device runs on this machine: its stream can only come back to the
		// loopback address, and a LAN address in the SDP would receive nothing.
		st.recvIPs = []string{"127.0.0.1"}
		st.recvIP = "127.0.0.1"
	} else {
		if suggested := gbsip.DefaultLocalIP(st.deviceIP); suggested != "" && !containsString(st.recvIPs, suggested) {
			st.recvIPs = append([]string{suggested}, st.recvIPs...)
		}
		if st.recvIP == "" || !containsString(st.recvIPs, st.recvIP) {
			if len(st.recvIPs) > 0 {
				st.recvIP = st.recvIPs[0]
			} else {
				st.recvIP = ""
			}
		}
	}
	a.invalidate()
}

func (a *App) closeGB28181Stream() {
	a.gb.open = false
	a.gb.err = ""
	a.invalidate()
}

// gbStreamView is the form: four device fields, the media transport, and the two
// receive fields whose port 0 means "let the system choose".
func (a *App) gbStreamView() {
	st := &a.gb

	a.dialogCard(a.closeGB28181Stream, 540, func() {
		ui.Column().Children(func() {
			dialogHeader(T("gb.title"), T("gb.subtitle"), 540, a.closeGB28181Stream)
			ui.Column().Style(style.Padding(14, 16), style.Gap(10)).Children(func() {
				dialogField(T("gb.deviceIp"), func() {
					a.dialogInput(&st.deviceIP, T("gb.deviceIpExample"), a.applyGB28181Stream)
				})
				dialogField(T("gb.devicePort"), func() {
					a.dialogInput(&st.devicePort, T("gb.devicePortExample"), a.applyGB28181Stream)
				})
				dialogField(T("gb.deviceId"), func() {
					a.dialogInput(&st.deviceID, T("gb.idExample"), a.applyGB28181Stream)
				})
				dialogField(T("gb.channelId"), func() {
					a.dialogInput(&st.channelID, T("gb.idExample"), a.applyGB28181Stream)
				})
				// The two drop-downs sit under their labels, as 打开网络流 lays out
				// its group choice: a select beside a fixed-width label is wider than
				// the row and draws outside the card.
				fieldLabel(T("gb.transport"))
				a.compactSelect(&st.transport, []string{"UDP", "TCP"}, 120)
				fieldLabel(T("gb.recvIp"))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(st.recvIPs) == 0 {
					// TODO(mygo 1.0): .TextColor(colors().danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(T("gb.noRecvIp")).Style(style.FontSize(11.5), style.TextColor(colors().danger))
				} else {
					a.compactSelect(&st.recvIP, st.recvIPs, 220)
				}
				dialogField(T("gb.recvPort"), func() {
					a.dialogInput(&st.recvPort, "0", a.applyGB28181Stream)
				})
				ui.Text(T("gb.recvPortHint")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Width(500))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if st.err != "" {
					// TODO(mygo 1.0): .TextColor(colors().danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(st.err).Style(style.FontSize(12), style.TextColor(colors().danger))
				}
			})
			dialogFooter(func() {
				dialogButton(T("common.cancel"), a.closeGB28181Stream)
				dialogPrimaryButton(T("common.play"), a.applyGB28181Stream)
			})
		})
	})
}

// applyGB28181Stream validates the form, remembers it for the next start, and
// plays the session in the selected window. The session also joins the library,
// so a device that is watched again is one double click away and a restart can
// play it without opening this form at all.
func (a *App) applyGB28181Stream() {
	st := &a.gb
	st.err = ""
	cfg, problem := gbConfigFromForm(st)
	if problem != "" {
		st.err = problem
		a.invalidate()
		return
	}
	raw := cfg.URL()
	st.open = false
	// The form is what 播放 used, so it is what the next start reopens with.
	a.prefsDirty, a.prefsAt = true, time.Now()

	if a.lib.lib != nil {
		ctx := context.Background()
		src, err := a.lib.lib.FindByAddress(ctx, raw, "")
		if err == nil {
			a.playGBSource(src)
			return
		}
		src = data.MediaSource{Name: "GB28181 " + cfg.ChannelID, URL: raw, Kind: sourceKind(raw)}
		if err := a.lib.lib.CreateSource(ctx, &src); err != nil {
			a.toast(err.Error())
			a.playGB28181Stream(raw, cfg.ChannelID)
			return
		}
		a.playGBSource(src)
		a.afterLibraryChange()
		a.toast(T("gb.added"))
		return
	}
	a.playGB28181Stream(raw, cfg.ChannelID)
}

// playGBSource starts a library row in the selected window.
func (a *App) playGBSource(src data.MediaSource) {
	i := a.playerPage.active
	if i < 0 || i >= a.playerPage.split {
		i = 0
	}
	a.startCellSource(i, src)
	a.selectPlayerCell(i)
	a.persistWallSlots()
}

// gbConfigFromForm reads the typed fields into a session config and names the
// first field it refuses, in the language on screen.
func gbConfigFromForm(st *gbState) (gbsip.Config, string) {
	cfg := gbsip.Config{
		DeviceIP:  strings.TrimSpace(st.deviceIP),
		DeviceID:  strings.TrimSpace(st.deviceID),
		ChannelID: strings.TrimSpace(st.channelID),
		Transport: strings.ToLower(strings.TrimSpace(st.transport)),
		RecvIP:    strings.TrimSpace(st.recvIP),
	}
	if ip := net.ParseIP(cfg.DeviceIP); ip == nil || ip.To4() == nil {
		return cfg, T("gb.errDeviceIp")
	}
	port, err := strconv.Atoi(strings.TrimSpace(st.devicePort))
	if err != nil || port < 1 || port > 65535 {
		return cfg, T("gb.errDevicePort")
	}
	cfg.DevicePort = port
	if cfg.DeviceID == "" {
		return cfg, T("gb.errDeviceId")
	}
	if cfg.ChannelID == "" {
		return cfg, T("gb.errChannelId")
	}
	if ip := net.ParseIP(cfg.RecvIP); ip == nil || ip.To4() == nil {
		return cfg, T("gb.errRecvIp")
	}
	if dev := net.ParseIP(cfg.DeviceIP); dev != nil && dev.IsLoopback() && !net.ParseIP(cfg.RecvIP).IsLoopback() {
		return cfg, T("gb.errLoopback")
	}
	recvPort, err := strconv.Atoi(strings.TrimSpace(st.recvPort))
	if err != nil || recvPort < 0 || recvPort > 65535 {
		return cfg, T("gb.errRecvPort")
	}
	cfg.RecvPort = recvPort
	if cfg.Transport != gbsip.TransportUDP && cfg.Transport != gbsip.TransportTCP {
		return cfg, T("gb.errTransport")
	}
	return cfg, ""
}

// playGB28181Stream puts the session on the selected window. The row is not a
// library source: a GB28181 session is invited each time it plays, so it lives in
// the cell rather than in the saved list.
func (a *App) playGB28181Stream(raw, channel string) {
	i := a.playerPage.active
	if i < 0 || i >= a.playerPage.split {
		i = 0
	}
	a.stopPlayerCell(i)
	cell := &a.playerPage.cells[i]
	cell.addr = raw
	cell.sourceID, cell.sourceName, cell.sourceAddr = "", "GB28181 "+channel, ""
	// A new address invalidates the old picture: a failed invite must not leave
	// the previous stream's snapshot in the window.
	cell.snap = nil
	cell.proto = pull.ProtoGB28181
	cell.local = false
	a.selectPlayerCell(i)
	a.playPlayerCell(i)
}

// containsString reports whether v is already in list.
func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
