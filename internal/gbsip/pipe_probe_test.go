// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gbsip

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

// TestProbePipeBackpressure plays the player's own path: the depacketizer writes
// into an io.Pipe whose reader stays away for a while, as FFmpeg does while it
// probes the stream. A pipe blocks its writer, and a blocked writer stops reading
// the socket, so the question is whether the kernel drops packets meanwhile —
// which would show as a broken picture that no reordering can repair.
//
//	GBSIP_PIPE_PROBE='gb28181://127.0.0.1:15090?device=…&channel=…&recvip=127.0.0.1&recvport=0' \
//	  go test ./internal/gbsip -run TestProbePipeBackpressure -v
func TestProbePipeBackpressure(t *testing.T) {
	raw := os.Getenv("GBSIP_PIPE_PROBE")
	if raw == "" {
		t.Skip("set GBSIP_PIPE_PROBE to a gb28181:// session address")
	}
	cfg, err := ParseURL(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	recv := net.ParseIP(cfg.RecvIP).To4()
	sip, err := net.ListenUDP("udp4", &net.UDPAddr{IP: recv})
	if err != nil {
		t.Fatalf("sip socket: %v", err)
	}
	defer sip.Close()
	media, err := net.ListenUDP("udp4", &net.UDPAddr{IP: recv, Port: cfg.RecvPort})
	if err != nil {
		t.Fatalf("media socket: %v", err)
	}
	defer media.Close()
	// The same buffer the session asks for.
	_ = media.SetReadBuffer(4 << 20)

	s := &Session{
		cfg:     cfg,
		sip:     sip,
		callID:  randomHex(12) + "@" + cfg.RecvIP,
		fromTag: randomHex(6),
		ssrc:    randomSSRC(),
		cseq:    1,
	}
	s.mediaPort = media.LocalAddr().(*net.UDPAddr).Port
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.invite(ctx, 8*time.Second); err != nil {
		t.Fatalf("invite: %v", err)
	}
	s.ack()

	idle := 4 * time.Second
	if v := os.Getenv("GBSIP_PIPE_IDLE"); v != "" {
		if d, derr := time.ParseDuration(v); derr == nil && d > 0 {
			idle = d
		}
	}
	run := idle + 8*time.Second

	pr, pw := io.Pipe()
	var dep depacketizer
	var packets, gaps int
	var last uint16
	var have bool
	var readBytes atomic.Int64
	deadline := time.Now().Add(run)
	go func() {
		defer pw.Close()
		buf := make([]byte, 65536)
		for time.Now().Before(deadline) {
			_ = media.SetReadDeadline(deadline)
			n, _, rerr := media.ReadFromUDP(buf)
			if rerr != nil {
				return
			}
			pkt, ok := splitRTP(buf[:n])
			if !ok {
				continue
			}
			packets++
			if have {
				if d := int16(pkt.seq - last); d > 1 {
					gaps += int(d - 1)
				}
			}
			have, last = true, pkt.seq
			dep.push(pkt, pw)
		}
	}()

	// FFmpeg probes before it takes frames at speed; nothing reads meanwhile.
	time.Sleep(idle)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, rerr := pr.Read(buf)
			if rerr != nil {
				return
			}
			readBytes.Add(int64(n))
			time.Sleep(20 * time.Millisecond)
		}
	}()
	<-time.After(run - idle)
	s.bye()
	fmt.Printf("idle=%s packets=%d missing=%d read=%d ps-bytes lost=%d\n",
		idle, packets, gaps, readBytes.Load(), dep.lost)
	if gaps > 0 {
		t.Logf("the socket dropped %d packets while the pipe was blocked", gaps)
	}
}
