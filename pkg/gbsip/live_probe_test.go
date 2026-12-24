// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gbsip

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"strconv"
	"testing"
	"time"
)

// TestProbeLiveDevice walks a real device's INVITE and reports what its RTP looks
// like on the wire: sequence gaps, out-of-order packets, payload types and where
// PS pack headers fall. It is the diagnostic behind a broken picture, and it only
// runs when GBSIP_PROBE names a session address.
//
//	GBSIP_PROBE='gb28181://192.168.1.64:5060?device=…&channel=…&recvip=…' \
//	  go test ./internal/gbsip -run TestProbeLiveDevice -v
func TestProbeLiveDevice(t *testing.T) {
	raw := os.Getenv("GBSIP_PROBE")
	if raw == "" {
		t.Skip("set GBSIP_PROBE to a gb28181:// session address to probe a live device")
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
	t.Logf("media port %d, ssrc %s", s.mediaPort, s.ssrc)

	buf := make([]byte, 65536)
	secs := 6.0
	if v := os.Getenv("GBSIP_PROBE_SECS"); v != "" {
		if f, ferr := strconv.ParseFloat(v, 64); ferr == nil && f > 0 {
			secs = f
		}
	}
	deadline := time.Now().Add(time.Duration(secs * float64(time.Second)))
	var total, rtcp, notV2, withPack, noPack, dups, reorders, gaps int
	var bytesTotal int64
	var firstSeq, lastSeq uint16
	var haveSeq bool
	ssrcs := map[uint32]int{}
	var firstPayload []byte
	var dep depacketizer
	var psBuf bytes.Buffer
	var firstPackOffsets []int
	for time.Now().Before(deadline) {
		_ = media.SetReadDeadline(deadline)
		n, _, err := media.ReadFromUDP(buf)
		if err != nil {
			break
		}
		total++
		bytesTotal += int64(n)
		if n < 12 || buf[0]>>6 != 2 {
			notV2++
			continue
		}
		pt := buf[1] & 0x7F
		if pt >= 72 && pt <= 76 {
			rtcp++
			continue
		}
		payload := buf[12:n]
		if at := bytes.Index(payload, psPackStart); at >= 0 {
			withPack++
			if len(firstPackOffsets) < 6 {
				firstPackOffsets = append(firstPackOffsets, at)
			}
		} else {
			noPack++
		}
		if firstPayload == nil {
			k := len(payload)
			if k > 24 {
				k = 24
			}
			firstPayload = append([]byte(nil), payload[:k]...)
		}
		dep.push(rtpPacket{ssrc: binary.BigEndian.Uint32(buf[8:12]), seq: binary.BigEndian.Uint16(buf[2:4]), payload: payload}, &psBuf)
		seq := binary.BigEndian.Uint16(buf[2:4])
		ssrc := binary.BigEndian.Uint32(buf[8:12])
		ssrcs[ssrc]++
		if !haveSeq {
			firstSeq, lastSeq, haveSeq = seq, seq, true
			continue
		}
		d := int16(seq - lastSeq)
		switch {
		case d == 0:
			dups++
		case d < 0:
			reorders++
		case d > 1:
			gaps++
		}
		lastSeq = seq
	}
	rate := float64(bytesTotal) * 8 / secs / 1e6
	s.bye()
	fmt.Printf("packets=%d bytes=%d (%.2f Mbps) rtcp=%d notV2=%d ssrccount=%d\n",
		total, bytesTotal, rate, rtcp, notV2, len(ssrcs))
	for ssrc, n := range ssrcs {
		fmt.Printf("  ssrc=0x%08x packets=%d\n", ssrc, n)
	}
	fmt.Printf("seq %d..%d dup=%d outOfOrder=%d gaps=%d\n", firstSeq, lastSeq, dups, reorders, gaps)
	fmt.Printf("payloads with PS pack start=%d without=%d first pack offsets=%v\n",
		withPack, noPack, firstPackOffsets)
	if out := os.Getenv("GBSIP_PROBE_OUT"); out != "" {
		if werr := os.WriteFile(out, psBuf.Bytes(), 0o644); werr != nil {
			t.Fatalf("write %s: %v", out, werr)
		}
		t.Logf("wrote %d PS bytes to %s", psBuf.Len(), out)
	}
	fmt.Printf("first payload: % x (ascii %q)\n", firstPayload, firstPayload)
	for i := 0; i < len(firstPayload) && i+2 < len(firstPayload); i++ {
		if firstPayload[i] == 0 && firstPayload[i+1] == 0 && firstPayload[i+2] == 1 {
			fmt.Printf("first payload start code at %d: %02x\n", i, firstPayload[i+3])
		}
	}
}
