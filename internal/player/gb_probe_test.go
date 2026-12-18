// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package player

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"github.com/xukongzangpusa/cundi/internal/pull"
)

// TestProbeGB28181Decode plays a real session through the path a window uses —
// pull, then this package's demuxer and decoder, frame after frame — and reports
// how steadily pictures arrive. A gap far longer than the frame interval is what
// a viewer sees as a freeze, and a decode error is what it shows as a broken
// picture, so both are measured instead of guessed.
//
//	GB_DECODE_PROBE='gb28181://127.0.0.1:15090?device=…&channel=…&recvip=127.0.0.1&recvport=0' \
//	  go test ./internal/player -run TestProbeGB28181Decode -v
func TestProbeGB28181Decode(t *testing.T) {
	raw := os.Getenv("GB_DECODE_PROBE")
	if raw == "" {
		t.Skip("set GB_DECODE_PROBE to a gb28181:// session address")
	}
	secs := 20
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(secs+30)*time.Second)
	defer cancel()

	src, err := pull.Open(ctx, raw)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	defer src.Close()
	st, err := OpenSource(ctx, src, src.Format())
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	defer st.Close()

	deadline := time.Now().Add(time.Duration(secs) * time.Second)
	start := time.Now()
	var frames int
	var slowest time.Duration
	var slowestAt time.Duration
	last := start
	opened := time.Now()
	for time.Now().Before(deadline) {
		if _, err := st.Next(); err != nil {
			t.Fatalf("next after %d frames: %v", frames, err)
		}
		now := time.Now()
		if frames == 0 {
			t.Logf("first frame after %s", now.Sub(opened))
		}
		frames++
		if d := now.Sub(last); d > slowest {
			slowest, slowestAt = d, now.Sub(start)
		}
		last = now
	}
	info := st.Info()
	w, h := st.Size()
	t.Logf("frames=%d decoded=%d size=%dx%d codec=%s maxGap=%s at %s",
		frames, info.Decoded, w, h, info.Video.Codec, slowest, slowestAt)
}

// TestProbeLocalPSDecode runs the same decoder over a captured PS stream, so the
// picture path can be checked without the device holding a session.
//
//	GB_PS_FILE=build/probe_live.ps go test ./internal/player -run TestProbeLocalPSDecode -v
func TestProbeLocalPSDecode(t *testing.T) {
	path := os.Getenv("GB_PS_FILE")
	if path == "" {
		t.Skip("set GB_PS_FILE to a recorded PS stream")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer f.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	st, err := OpenSource(ctx, f, "mpeg")
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	defer st.Close()

	deadline := time.Now().Add(30 * time.Second)
	var frames int
	var slowest time.Duration
	last := time.Now()
	for time.Now().Before(deadline) {
		if _, err := st.Next(); err != nil {
			if err.Error() == "EOF" || errors.Is(err, io.EOF) {
				break
			}
			t.Fatalf("next after %d frames: %v", frames, err)
		}
		frames++
		if d := time.Since(last); d > slowest {
			slowest = d
		}
		last = time.Now()
	}
	info := st.Info()
	w, h := st.Size()
	t.Logf("frames=%d decoded=%d size=%dx%d codec=%s maxGap=%s",
		frames, info.Decoded, w, h, info.Video.Codec, slowest)
}
