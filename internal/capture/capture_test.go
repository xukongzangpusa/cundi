// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// ---- fixture builders ----

func be16(v uint16) []byte { b := make([]byte, 2); binary.BigEndian.PutUint16(b, v); return b }
func be32(v uint32) []byte { b := make([]byte, 4); binary.BigEndian.PutUint32(b, v); return b }
func le32(v uint32) []byte { b := make([]byte, 4); binary.LittleEndian.PutUint32(b, v); return b }

func ethernetUDP(sport, dport uint16, payload []byte) []byte {
	udp := make([]byte, 8, 8+len(payload))
	binary.BigEndian.PutUint16(udp[0:2], sport)
	binary.BigEndian.PutUint16(udp[2:4], dport)
	binary.BigEndian.PutUint16(udp[4:6], uint16(8+len(payload)))
	udp = append(udp, payload...)

	ip := make([]byte, 20, 20+len(udp))
	ip[0] = 0x45
	binary.BigEndian.PutUint16(ip[2:4], uint16(20+len(udp)))
	ip[8] = 64
	ip[9] = 17
	copy(ip[12:16], []byte{192, 168, 1, 10})
	copy(ip[16:20], []byte{192, 168, 1, 20})
	ip = append(ip, udp...)

	frame := make([]byte, 14, 14+len(ip))
	copy(frame[0:6], []byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0x01})
	copy(frame[6:12], []byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0x02})
	binary.BigEndian.PutUint16(frame[12:14], 0x0800)
	return append(frame, ip...)
}

func ethernetTCP(sport, dport uint16, seq uint32, flow []byte) []byte {
	tcp := make([]byte, 20, 20+len(flow))
	binary.BigEndian.PutUint16(tcp[0:2], sport)
	binary.BigEndian.PutUint16(tcp[2:4], dport)
	binary.BigEndian.PutUint32(tcp[4:8], seq)
	tcp[12] = 5 << 4
	tcp = append(tcp, flow...)

	ip := make([]byte, 20, 20+len(tcp))
	ip[0] = 0x45
	binary.BigEndian.PutUint16(ip[2:4], uint16(20+len(tcp)))
	ip[8] = 64
	ip[9] = 6
	copy(ip[12:16], []byte{10, 0, 0, 1})
	copy(ip[16:20], []byte{10, 0, 0, 2})
	ip = append(ip, tcp...)

	frame := make([]byte, 14, 14+len(ip))
	binary.BigEndian.PutUint16(frame[12:14], 0x0800)
	return append(frame, ip...)
}

func rtpBytes(ssrc uint32, seq uint16, ts uint32, payload []byte) []byte {
	b := make([]byte, 12, 12+len(payload))
	b[0] = 0x80
	b[1] = 96
	binary.BigEndian.PutUint16(b[2:4], seq)
	binary.BigEndian.PutUint32(b[4:8], ts)
	binary.BigEndian.PutUint32(b[8:12], ssrc)
	return append(b, payload...)
}

func psPayload(size int) []byte {
	// A PS pack header followed by filler. The pack header is what the package
	// keys on, and the filler stands in for PES bytes.
	b := make([]byte, size)
	copy(b, psPackStart)
	for i := 4; i < len(b); i++ {
		b[i] = byte(i)
	}
	return b
}

func pcapFile(link uint32, frames [][]byte) []byte {
	out := make([]byte, 24, 24+64*len(frames))
	copy(out[0:4], []byte{0xD4, 0xC3, 0xB2, 0xA1})
	binary.LittleEndian.PutUint16(out[4:6], 2)
	binary.LittleEndian.PutUint16(out[6:8], 4)
	binary.LittleEndian.PutUint32(out[16:20], 1<<18)
	binary.LittleEndian.PutUint32(out[20:24], link)
	for i, fr := range frames {
		rec := make([]byte, 16)
		binary.LittleEndian.PutUint32(rec[0:4], uint32(1+i))
		binary.LittleEndian.PutUint32(rec[8:12], uint32(len(fr)))
		binary.LittleEndian.PutUint32(rec[12:16], uint32(len(fr)))
		out = append(out, rec...)
		out = append(out, fr...)
	}
	return out
}

func block(btype uint32, body []byte) []byte {
	padded := append([]byte(nil), body...)
	for len(padded)%4 != 0 {
		padded = append(padded, 0)
	}
	total := 12 + len(padded)
	out := make([]byte, 0, total)
	out = append(out, le32(btype)...)
	out = append(out, le32(uint32(total))...)
	out = append(out, padded...)
	out = append(out, le32(uint32(total))...)
	return out
}

func pcapngFile(frames [][]byte) []byte {
	shb := make([]byte, 16)
	binary.LittleEndian.PutUint32(shb[0:4], 0x1A2B3C4D)
	binary.LittleEndian.PutUint16(shb[4:6], 1)
	binary.LittleEndian.PutUint16(shb[6:8], 0)
	binary.LittleEndian.PutUint64(shb[8:16], ^uint64(0))
	out := block(0x0A0D0D0A, shb)

	idb := make([]byte, 8)
	binary.LittleEndian.PutUint16(idb[0:2], 1)
	binary.LittleEndian.PutUint32(idb[4:8], 1<<18)
	out = append(out, block(1, idb)...)

	for i, fr := range frames {
		body := make([]byte, 20, 20+len(fr))
		binary.LittleEndian.PutUint32(body[0:4], 0)
		binary.LittleEndian.PutUint32(body[4:8], uint32(i))
		binary.LittleEndian.PutUint32(body[8:12], uint32(i))
		binary.LittleEndian.PutUint32(body[12:16], uint32(len(fr)))
		binary.LittleEndian.PutUint32(body[16:20], uint32(len(fr)))
		body = append(body, fr...)
		out = append(out, block(6, body)...)
	}
	return out
}

func rtpdumpFile(packets [][]byte) []byte {
	out := append([]byte("#!rtpplay1.0 192.168.1.10/30000\n"), make([]byte, 16)...)
	for i, p := range packets {
		head := make([]byte, 8)
		binary.BigEndian.PutUint16(head[0:2], uint16(len(p)+8))
		binary.BigEndian.PutUint16(head[2:4], uint16(len(p)))
		binary.BigEndian.PutUint32(head[4:8], uint32(i*40))
		out = append(out, head...)
		out = append(out, p...)
	}
	return out
}

func writeTemp(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

func readAll(t *testing.T, s *Stream) []byte {
	t.Helper()
	b, err := io.ReadAll(s)
	if err != nil {
		t.Fatalf("read stream: %v", err)
	}
	return b
}

// ---- tests ----

func TestIsCaptureFile(t *testing.T) {
	for _, name := range []string{"a.pcap", "a.PCAP", "a.cap", "a.pcapng", "a.rtp"} {
		if !IsCaptureFile(name) {
			t.Errorf("IsCaptureFile(%q) = false", name)
		}
	}
	for _, name := range []string{"a.mp4", "a.ts", "a.txt", "apcap"} {
		if IsCaptureFile(name) {
			t.Errorf("IsCaptureFile(%q) = true", name)
		}
	}
}

func TestOpenPCAPUDPPS(t *testing.T) {
	ps := psPayload(64)
	frames := [][]byte{
		ethernetUDP(30000, 30018, rtpBytes(1, 0, 0, ps)),
		ethernetUDP(30000, 30018, rtpBytes(1, 1, 3600, psPayload(32))),
	}
	path := writeTemp(t, "udp.pcap", pcapFile(1, frames))

	s, info, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !info.Playable || info.Kind != KindPCAP {
		t.Fatalf("info = %+v, want a playable pcap", info)
	}
	if info.RTPPackets != 2 || len(info.Streams) != 1 || info.Streams[0].SSRC != 1 {
		t.Fatalf("info streams = %+v, rtp = %d", info.Streams, info.RTPPackets)
	}
	if info.Duration <= 0 {
		t.Errorf("duration = %v, want > 0", info.Duration)
	}
	got := readAll(t, s)
	if !bytes.HasPrefix(got, psPackStart) {
		t.Fatalf("stream head = %x, want a PS pack header", got[:min(8, len(got))])
	}
	if len(got) != len(ps)+32 {
		t.Errorf("stream length = %d, want %d", len(got), len(ps)+32)
	}
	if s.Format() != "mpeg" {
		t.Errorf("Format = %q, want mpeg", s.Format())
	}
}

func TestOpenPCAPNGTCPPS(t *testing.T) {
	frame := func(seq uint16, ts uint32) []byte {
		pkt := rtpBytes(9, seq, ts, psPayload(40))
		head := be16(uint16(len(pkt)))
		return append(head, pkt...)
	}
	flow := append(frame(0, 0), frame(1, 3600)...)
	flow = append(flow, frame(2, 7200)...)
	path := writeTemp(t, "tcp.pcapng", pcapngFile([][]byte{ethernetTCP(40000, 40002, 1000, flow)}))

	s, info, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !info.Playable || info.Kind != KindPCAPNG {
		t.Fatalf("info = %+v, want a playable pcapng", info)
	}
	if info.RTPPackets != 3 {
		t.Errorf("RTPPackets = %d, want 3", info.RTPPackets)
	}
	if got := readAll(t, s); len(got) != 3*40 {
		t.Errorf("stream length = %d, want %d", len(got), 3*40)
	}
}

func TestOpenRTPDump(t *testing.T) {
	path := writeTemp(t, "flow.rtp", rtpdumpFile([][]byte{
		rtpBytes(0x0BEB, 0, 0, psPayload(48)),
		rtpBytes(0x0BEB, 1, 3600, psPayload(16)),
	}))
	s, info, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !info.Playable || info.Kind != KindRTPDump {
		t.Fatalf("info = %+v, want a playable rtpdump", info)
	}
	if got := readAll(t, s); !bytes.HasPrefix(got, psPackStart) || len(got) != 64 {
		t.Errorf("stream = %d bytes head %x", len(got), got[:min(4, len(got))])
	}
}

func TestOpenNoRTPReportsProblem(t *testing.T) {
	// A SIP-only capture: UDP datagrams that are not RTP.
	frames := [][]byte{
		ethernetUDP(5060, 5060, []byte("OPTIONS sip:34020000001320000001@3402000000 SIP/2.0\r\n")),
		ethernetUDP(5060, 5060, []byte("SIP/2.0 200 OK\r\n\r\n")),
	}
	path := writeTemp(t, "sip.pcap", pcapFile(1, frames))

	s, info, err := Open(path)
	if s != nil {
		t.Fatalf("Open returned a stream for a capture with no RTP")
	}
	var cerr *Error
	if !asError(err, &cerr) {
		t.Fatalf("err = %v, want *Error", err)
	}
	if info == nil || info.Playable {
		t.Fatalf("info = %+v, want not playable", info)
	}
	if !hasCode(info.Problems, CodeNoRTP) {
		t.Errorf("problems = %+v, want %s", info.Problems, CodeNoRTP)
	}
}

func TestOpenMidStreamTrimsToFirstPack(t *testing.T) {
	// The first payload begins inside a pack, the second carries the next pack
	// header: playback starts at that header and the skipped bytes are reported.
	frames := [][]byte{
		ethernetUDP(30000, 30018, rtpBytes(2, 0, 0, []byte("head-bytes"))),
		ethernetUDP(30000, 30018, rtpBytes(2, 1, 3600, psPayload(32))),
	}
	path := writeTemp(t, "mid.pcap", pcapFile(1, frames))

	s, info, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if info.TrimBytes < int64(len("head-bytes")) {
		t.Errorf("TrimBytes = %d, want >= %d", info.TrimBytes, len("head-bytes"))
	}
	if !hasCode(info.Problems, CodeMidStream) {
		t.Errorf("problems = %+v, want %s", info.Problems, CodeMidStream)
	}
	got := readAll(t, s)
	if !bytes.HasPrefix(got, psPackStart) {
		t.Fatalf("stream head = %x, want PS pack header", got[:min(8, len(got))])
	}
}

func TestOpenNonPSReportsNotPS(t *testing.T) {
	// H.264 NAL units sent as bare RTP, which this release does not repackage.
	nal := []byte{0x00, 0x00, 0x00, 0x01, 0x67, 0x42, 0x00, 0x1F}
	frames := [][]byte{
		ethernetUDP(30000, 30018, rtpBytes(3, 0, 0, nal)),
		ethernetUDP(30000, 30018, rtpBytes(3, 1, 3600, nal)),
	}
	path := writeTemp(t, "nal.pcap", pcapFile(1, frames))

	_, info, err := Open(path)
	if err == nil {
		t.Fatal("Open accepted bare NAL RTP")
	}
	if info == nil || !hasCode(info.Problems, CodeNotPS) {
		t.Fatalf("problems = %+v, want %s", info.Problems, CodeNotPS)
	}
}

func TestSniffKindIgnoresExtension(t *testing.T) {
	// A pcap saved with the wrong extension is still read as a pcap: content is
	// what decides, the extension only gets the file in the door.
	path := writeTemp(t, "renamed.bin", pcapFile(1, nil))
	_, info, err := Open(path)
	if err == nil {
		t.Fatalf("Open accepted an empty capture: %v", info)
	}
	if info == nil || info.Kind != KindPCAP {
		t.Fatalf("Kind = %v, want pcap", info)
	}
}

func TestOpenRejectsGarbage(t *testing.T) {
	path := writeTemp(t, "x.pcap", []byte("not a capture at all"))
	if _, _, err := Open(path); err == nil {
		t.Fatal("Open accepted garbage")
	} else if err != ErrNotCapture {
		t.Fatalf("err = %v, want ErrNotCapture", err)
	}
}

func hasCode(problems []Problem, code string) bool {
	for _, p := range problems {
		if p.Code == code {
			return true
		}
	}
	return false
}

func asError(err error, target **Error) bool {
	e, ok := err.(*Error)
	if ok {
		*target = e
	}
	return ok
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
