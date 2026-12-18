// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"testing"

	"github.com/xukongzangpusa/cundi/internal/gbsip"
)

func gbFormOK() *gbState {
	return &gbState{
		deviceIP:   "192.168.1.64",
		devicePort: "5060",
		deviceID:   "34020000001320000001",
		channelID:  "34020000001310000001",
		transport:  "UDP",
		recvIP:     "192.168.1.10",
		recvPort:   "0",
	}
}

func TestGBFormReadsValidInput(t *testing.T) {
	st := gbFormOK()
	st.transport = "TCP"
	cfg, problem := gbConfigFromForm(st)
	if problem != "" {
		t.Fatalf("valid form refused: %s", problem)
	}
	if cfg.DevicePort != 5060 || cfg.RecvPort != 0 {
		t.Fatalf("ports = %+v", cfg)
	}
	// The dialog offers UDP/TCP in capitals; the session config speaks lowercase.
	if cfg.Transport != gbsip.TransportTCP {
		t.Fatalf("transport = %q", cfg.Transport)
	}
	url := cfg.URL()
	if got, err := gbsip.ParseURL(url); err != nil || got != cfg {
		t.Fatalf("URL round trip = %+v, %v", got, err)
	}
}

func TestGBFormNamesTheBadField(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*gbState)
		want   string
	}{
		{"device ip", func(s *gbState) { s.deviceIP = "300.1.1.1" }, T("gb.errDeviceIp")},
		{"device port", func(s *gbState) { s.devicePort = "70000" }, T("gb.errDevicePort")},
		{"device id", func(s *gbState) { s.deviceID = " " }, T("gb.errDeviceId")},
		{"channel id", func(s *gbState) { s.channelID = "" }, T("gb.errChannelId")},
		{"receive ip", func(s *gbState) { s.recvIP = "" }, T("gb.errRecvIp")},
		{"receive port", func(s *gbState) { s.recvPort = "-1" }, T("gb.errRecvPort")},
		{"transport", func(s *gbState) { s.transport = "sctp" }, T("gb.errTransport")},
	}
	for _, c := range cases {
		st := gbFormOK()
		c.mutate(st)
		if _, problem := gbConfigFromForm(st); problem != c.want {
			t.Errorf("%s: problem = %q, want %q", c.name, problem, c.want)
		}
	}
}
