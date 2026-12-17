// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"strings"
	"testing"
	"time"

	"github.com/xukongzangpusa/cundi/internal/capture"
)

// TestReportCaptureShowsSummaryAndProblems: opening a capture must leave a
// readable line in the event panel, not only a picture (or a black window).
func TestReportCaptureShowsSummaryAndProblems(t *testing.T) {
	l := newLibraryApp(t)
	info := &capture.Info{
		Path:       `C:\caps\cam.pcap`,
		Kind:       capture.KindPCAP,
		Packets:    1102,
		RTPPackets: 1095,
		VideoCodec: "H.264",
		AudioCodec: "G.711A",
		Duration:   10720 * time.Millisecond,
		Playable:   true,
		Problems: []capture.Problem{
			{Level: capture.LevelWarn, Code: capture.CodeGaps, Args: []any{8}},
		},
	}
	l.reportCapture(0, info)

	var joined strings.Builder
	for _, e := range l.events {
		joined.WriteString(e.Text)
		joined.WriteString("\n")
	}
	text := joined.String()
	for _, want := range []string{"cam.pcap", "pcap", "1095", "H.264 + G.711A", "8 处不连续"} {
		if !strings.Contains(text, want) {
			t.Errorf("event panel misses %q in:\n%s", want, text)
		}
	}
}

// TestReportCaptureMarksUnplayable: a capture with no RTP is an error line, so
// the panel does not read like a successful open.
func TestReportCaptureMarksUnplayable(t *testing.T) {
	l := newLibraryApp(t)
	info := &capture.Info{
		Path:       `C:\caps\sip.pcap`,
		Kind:       capture.KindPCAP,
		Packets:    42,
		UDPPackets: 42,
		Playable:   false,
		Problems: []capture.Problem{
			{Level: capture.LevelError, Code: capture.CodeNoRTP, Args: []any{42, 42, 0}},
		},
	}
	l.reportCapture(0, info)
	if len(l.events) != 2 {
		t.Fatalf("events = %d, want a summary and one finding", len(l.events))
	}
	if l.events[0].Level != eventError || l.events[1].Level != eventError {
		t.Fatalf("levels = %v/%v, want both error", l.events[0].Level, l.events[1].Level)
	}
	if !strings.Contains(l.events[1].Text, "没有 RTP 媒体流") {
		t.Errorf("finding = %q", l.events[1].Text)
	}
}
