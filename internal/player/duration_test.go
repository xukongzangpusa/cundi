// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package player

import (
	"testing"
	"time"
)

// A packet capture is handed over as a pipe, so the demuxer has no duration to
// read; the caller measured the length from the RTP timestamps and states it.
// Duration must answer with that length, otherwise the transport bar takes the
// recording for a live stream and shows no clock.
func TestWithDurationStandsInForAPipe(t *testing.T) {
	s, err := newStream(WithDuration(5560 * time.Millisecond))
	if err != nil {
		t.Fatalf("newStream: %v", err)
	}
	if got := s.Duration(); got != 5560*time.Millisecond {
		t.Fatalf("Duration = %v, want 5.56s", got)
	}
}

// A stated length of zero must not look like a measurement; Duration falls back
// to the container, which reports nothing for a pipe.
func TestWithZeroDurationStaysUnknown(t *testing.T) {
	s, err := newStream(WithDuration(0))
	if err != nil {
		t.Fatalf("newStream: %v", err)
	}
	if got := s.Duration(); got != 0 {
		t.Fatalf("Duration = %v, want 0", got)
	}
}
