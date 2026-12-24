// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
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

func sugarDumpFile(packets [][]byte) []byte {
	// A Sugar dump: a 24-byte header (version, type, body length, timestamp,
	// "LALD") before each body. Type 49 is the file header, type 1 a raw RTP
	// packet.
	var out []byte
	put := func(typ uint32, body []byte) {
		head := make([]byte, 24)
		binary.BigEndian.PutUint32(head[0:4], 3)
		binary.BigEndian.PutUint32(head[4:8], typ)
		binary.BigEndian.PutUint32(head[8:12], uint32(len(body)))
		copy(head[20:24], "LALD")
		out = append(out, head...)
		out = append(out, body...)
	}
	put(49, []byte("Sugar v0.0.1 (Sugar)"))
	for _, p := range packets {
		put(1, p)
	}
	return out
}

func TestOpenSugarDump(t *testing.T) {
	path := writeTemp(t, "dump.rtp", sugarDumpFile([][]byte{
		rtpBytes(0x0BEB, 10, 0, psPayload(48)),
		rtpBytes(0x0BEB, 11, 3600, psPayload(16)),
	}))
	s, info, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !info.Playable || info.Kind != KindSugarDump {
		t.Fatalf("info = %+v, want a playable sugar dump", info)
	}
	if info.RTPPackets != 2 || len(info.Streams) != 1 || info.Streams[0].SSRC != 0x0BEB {
		t.Fatalf("streams = %+v, rtp = %d", info.Streams, info.RTPPackets)
	}
	if got := readAll(t, s); !bytes.HasPrefix(got, psPackStart) || len(got) != 64 {
		t.Errorf("stream = %d bytes head %x", len(got), got[:min(4, len(got))])
	}
}

func TestOpenSugarDumpMidStreamReportsAndTrims(t *testing.T) {
	// The dump began inside a pack: the first payload carries no pack header, so
	// playback starts at the next one and the skipped head is reported.
	path := writeTemp(t, "dump.rtp", sugarDumpFile([][]byte{
		rtpBytes(7, 0, 0, []byte("head-bytes")),
		rtpBytes(7, 1, 3600, psPayload(32)),
	}))
	s, info, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !hasCode(info.Problems, CodeMidStream) || info.TrimBytes < int64(len("head-bytes")) {
		t.Fatalf("problems = %+v trim = %d, want %s", info.Problems, info.TrimBytes, CodeMidStream)
	}
	if got := readAll(t, s); !bytes.HasPrefix(got, psPackStart) {
		t.Fatalf("stream head = %x, want PS pack header", got[:min(8, len(got))])
	}
}

func TestOpenSugarDumpTruncated(t *testing.T) {
	full := sugarDumpFile([][]byte{rtpBytes(1, 0, 0, psPayload(32))})
	// Cut the last record's body short so the header promises more than is there.
	path := writeTemp(t, "dump.rtp", full[:len(full)-5])
	_, info, err := Open(path)
	if err == nil {
		t.Fatal("Open accepted a truncated dump with no usable packet")
	}
	if info == nil || !hasCode(info.Problems, CodeTruncated) {
		t.Fatalf("problems = %+v, want %s", info.Problems, CodeTruncated)
	}
}

func TestSniffFileByContent(t *testing.T) {
	// Content decides: an extensionless Sugar dump and a renamed pcap are both
	// captures, while plain text is not. This is what lets a file the media
	// server wrote with no extension still open on the wall.
	dump := writeTemp(t, "dump_noext", sugarDumpFile([][]byte{rtpBytes(1, 0, 0, psPayload(32))}))
	if !SniffFile(dump) {
		t.Error("SniffFile(extensionless sugar dump) = false, want true")
	}
	pcap := writeTemp(t, "renamed.bin", pcapFile(1, nil))
	if !SniffFile(pcap) {
		t.Error("SniffFile(renamed pcap) = false, want true")
	}
	txt := writeTemp(t, "notes.txt", []byte("not a capture, just some plain text here"))
	if SniffFile(txt) {
		t.Error("SniffFile(text) = true, want false")
	}
}

// psWithPES builds a tiny but structurally real PS stream: one pack header, an
// H.265 video PES carrying VPS/SPS/PPS/IDR, another pack header, and a G.711A
// audio PES. It gives the three-layer analysis known ground truth to match.
func psWithPES() []byte {
	pack := []byte{0x00, 0x00, 0x01, 0xBA, 0x44, 0x00, 0x04, 0x00, 0x04, 0x01, 0x00, 0x00, 0x00, 0xF8}
	nal := func(b byte) []byte { return []byte{0x00, 0x00, 0x00, 0x01, b, 0x01} }
	var es []byte
	for _, b := range []byte{0x40, 0x42, 0x44, 0x26} { // VPS, SPS, PPS, IDR (H.265)
		es = append(es, nal(b)...)
	}
	videoPES := []byte{0x00, 0x00, 0x01, 0xE0, 0x00, 0x00, 0x80, 0x80, 0x05, 0x21, 0x00, 0x01, 0x00, 0x01}
	videoPES = append(videoPES, es...)

	audioPayload := []byte{0xD5, 0xD5, 0xD5, 0xD5}
	alen := 8 + len(audioPayload)
	audioPES := []byte{0x00, 0x00, 0x01, 0xC0, byte(alen >> 8), byte(alen), 0x80, 0x80, 0x05, 0x21, 0x00, 0x01, 0x00, 0x01}
	audioPES = append(audioPES, audioPayload...)

	var out []byte
	out = append(out, pack...)
	out = append(out, videoPES...)
	out = append(out, pack...)
	out = append(out, audioPES...)
	return out
}

func TestAnalyzeStreamLayers(t *testing.T) {
	ps := psWithPES()
	raw := []rtpPacket{
		{ssrc: 0x1234, seq: 0, ts: 0, pt: 96, mark: true, hasWall: true, wall: 0},
		{ssrc: 0x1234, seq: 1, ts: 3600, pt: 96, mark: true, hasWall: true, wall: 40000},
		{ssrc: 0x1234, seq: 2, ts: 7200, pt: 96, mark: true, hasWall: true, wall: 80000},
	}
	play := []playFrame{{ssrc: 0x1234, seq: 0, ts: 0, payload: ps, order: 0, hasWall: true, wall: 0}}

	a := analyzeStream(raw, play, "H.265", "G.711A")
	if a.RTPPackets != 3 || a.SeqGaps != 0 || a.MaxTSStep != 3600 {
		t.Errorf("RTP layer = %+v, want 3 packets, no gaps, step 3600", a)
	}
	if a.TSSpan != 80*time.Millisecond {
		t.Errorf("TSSpan = %v, want 80ms", a.TSSpan)
	}
	if !a.HasWall || a.WallSpan != 80*time.Millisecond {
		t.Errorf("wall = %v / %v, want 80ms", a.HasWall, a.WallSpan)
	}
	if a.PSPacks != 2 || a.PES != 2 {
		t.Errorf("PS packs=%d pes=%d, want 2 / 2", a.PSPacks, a.PES)
	}
	if a.VideoFrames != 1 || a.AudioFrames != 1 {
		t.Errorf("frames video=%d audio=%d, want 1 / 1", a.VideoFrames, a.AudioFrames)
	}
	if a.KeyFrames != 1 {
		t.Errorf("KeyFrames = %d, want 1", a.KeyFrames)
	}
	if !a.HasVPS || !a.HasSPS || !a.HasPPS {
		t.Errorf("param sets vps=%v sps=%v pps=%v, want all present", a.HasVPS, a.HasSPS, a.HasPPS)
	}
	if a.PSBytes != len(ps) {
		t.Errorf("PSBytes = %d, want %d", a.PSBytes, len(ps))
	}
}

func TestOpenPCAPPopulatesAnalysis(t *testing.T) {
	ps := psWithPES()
	path := writeTemp(t, "a.pcap", pcapFile(1, [][]byte{
		ethernetUDP(30000, 30018, rtpBytes(5, 0, 0, ps)),
		ethernetUDP(30000, 30018, rtpBytes(5, 1, 3600, ps)),
	}))
	_, info, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if info.Analysis == nil {
		t.Fatal("Analysis = nil, want a populated breakdown for a playable pcap")
	}
	if info.Analysis.VideoFrames < 1 || info.Analysis.KeyFrames < 1 {
		t.Errorf("analysis = %+v, want video and key frames", info.Analysis)
	}
	if !info.Analysis.HasWall {
		t.Error("pcap carries per-packet timestamps; HasWall should be true")
	}
}

// encodePTS packs a 33-bit PTS into the 5-byte PES timestamp field.
func encodePTS(p uint64) []byte {
	return []byte{
		0x21 | byte((p>>29)&0x0E),
		byte(p >> 22),
		byte((p>>14)&0xFE) | 1,
		byte(p >> 7),
		byte((p<<1)&0xFE) | 1,
	}
}

// pesPacket builds a video/audio PES with a PTS and the given payload.
func pesPacket(id byte, pts uint64, payload []byte) []byte {
	hdr := []byte{0x00, 0x00, 0x01, id, 0, 0, 0x80, 0x80, 0x05}
	hdr = append(hdr, encodePTS(pts)...)
	binary.BigEndian.PutUint16(hdr[4:6], uint16(len(hdr)+len(payload)-6))
	return append(hdr, payload...)
}

// psFrame wraps one PES in an MPEG-2 pack header.
func psFrame(pes []byte) []byte {
	pack := []byte{0x00, 0x00, 0x01, 0xBA, 0x44, 0x00, 0x04, 0x00, 0x04, 0x01, 0x00, 0x00, 0x00, 0xF8}
	return append(pack, pes...)
}

// TestAnalyzeStreamParams parses real SPS NAL units (one H.264 Main@L4.1, one
// H.265 Main@L4.1, both 1920x1080 at 25 fps) through the PS walker and checks
// the stream parameters it derives beside the frame counts.
func TestAnalyzeStreamParams(t *testing.T) {
	h264SPS, _ := hex.DecodeString("674d00299a6403c0113f2e02dc04040500000303e80000c350e8600104a000104a0bbcb8d0c0020940002094177970a0")
	h265SPS, _ := hex.DecodeString("420101016000000300a0000003000003007ba003c08010e58d2ee452fcd4141814100000030010000003019a10")

	cases := []struct {
		name  string
		codec string
		sps   []byte
		pps   []byte
		idr   []byte
		slice []byte
		audio string
		level string
		tier  string
	}{
		{"H.264", "H.264", h264SPS, []byte{0x68, 0x01}, []byte{0x65, 0x01}, []byte{0x41, 0x01}, "G.711A", "4.1", ""},
		{"H.265", "H.265", h265SPS, []byte{0x44, 0x01}, []byte{0x26, 0x01}, []byte{0x02, 0x01}, "G.711A", "4.1", "Main"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var play []playFrame
			var raw []rtpPacket
			// Three video frames 40 ms apart: the first carries SPS/PPS/IDR.
			for i := 0; i < 3; i++ {
				var es []byte
				if i == 0 {
					es = append(es, 0, 0, 0, 1)
					es = append(es, tc.sps...)
					es = append(es, 0, 0, 0, 1)
					es = append(es, tc.pps...)
					es = append(es, 0, 0, 0, 1)
					es = append(es, tc.idr...)
				} else {
					es = append(es, 0, 0, 0, 1)
					es = append(es, tc.slice...)
				}
				ts := uint32(i * 3600)
				ps := psFrame(pesPacket(0xE0, uint64(ts), es))
				play = append(play, playFrame{ssrc: 1, seq: uint16(i), ts: ts, payload: ps, order: i})
				raw = append(raw, rtpPacket{ssrc: 1, seq: uint16(i), ts: ts, pt: 96, payload: ps, order: i})
			}
			// One G.711A audio PES so the audio parameters are exercised too.
			audio := psFrame(pesPacket(0xC0, 7200, []byte{0xD5, 0xD5, 0xD5, 0xD5}))
			play = append(play, playFrame{ssrc: 1, seq: 3, ts: 7200, payload: audio, order: 3})

			a := analyzeStream(raw, play, tc.codec, tc.audio)
			if !a.SPSOK || a.Width != 1920 || a.Height != 1080 {
				t.Fatalf("SPS = %v %dx%d, want 1920x1080", a.SPSOK, a.Width, a.Height)
			}
			if a.Profile != "Main" || a.Level != tc.level || a.Tier != tc.tier {
				t.Errorf("profile = %q tier %q level %q, want Main %q %q", a.Profile, a.Tier, a.Level, tc.tier, tc.level)
			}
			if a.Chroma != "4:2:0" || a.BitDepth != 8 {
				t.Errorf("chroma/bitdepth = %s/%d, want 4:2:0/8", a.Chroma, a.BitDepth)
			}
			if a.SPSFPS != 25 || a.MeasuredFPS != 25 {
				t.Errorf("fps = %.2f/%.2f, want 25/25", a.SPSFPS, a.MeasuredFPS)
			}
			if a.PSSpan != 80*time.Millisecond {
				t.Errorf("PSSpan = %v, want 80ms", a.PSSpan)
			}
			if a.AudioRate != 8000 || a.AudioChannels != 1 || a.AudioBits != 8 {
				t.Errorf("audio = %d/%d/%d, want 8000/1/8", a.AudioRate, a.AudioChannels, a.AudioBits)
			}
			if a.VideoKbps <= 0 || a.AudioKbps <= 0 || a.TotalKbps <= 0 {
				t.Errorf("bitrates = %.1f/%.1f/%.1f, want positive", a.VideoKbps, a.AudioKbps, a.TotalKbps)
			}
		})
	}
}

func sipMessage(start string, body string) []byte {
	msg := start + "\r\n" +
		"Via: SIP/2.0/UDP 192.168.1.10:5060\r\n" +
		"From: <sip:34020000001320000001@3402000000>;tag=1\r\n" +
		"To: <sip:34020000001320000001@3402000000>\r\n" +
		"Call-ID: call-1\r\n" +
		"CSeq: 20 INVITE\r\n"
	if body != "" {
		msg += "Content-Type: application/sdp\r\n\r\n" + body
	} else {
		msg += "\r\n"
	}
	return []byte(msg)
}

// TestOpenPCAPParsesSIPAndCorrelatesSDP: a capture that holds the INVITE/SDP
// beside the media reports the SIP event, the negotiated media stream, and the
// SSRC disagreement between the SDP y= field and the RTP header.
func TestOpenPCAPParsesSIPAndCorrelatesSDP(t *testing.T) {
	sdp := "v=0\r\no=34020000001320000001 0 0 IN IP4 192.168.1.10\r\ns=Play\r\n" +
		"c=IN IP4 192.168.1.10\r\nm=video 30000 RTP/AVP 96\r\na=recvonly\r\na=rtpmap:96 PS/90000\r\ny=1234\r\n"
	frames := [][]byte{
		ethernetUDP(5060, 5060, sipMessage("INVITE sip:34020000001320000001@3402000000 SIP/2.0", sdp)),
		ethernetUDP(30000, 30018, rtpBytes(1, 0, 0, psPayload(64))),
		ethernetUDP(30000, 30018, rtpBytes(1, 1, 3600, psPayload(32))),
	}
	_, info, err := Open(writeTemp(t, "sip-media.pcap", pcapFile(1, frames)))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(info.SIPEvents) != 1 {
		t.Fatalf("SIPEvents = %d, want 1", len(info.SIPEvents))
	}
	ev := info.SIPEvents[0]
	if !ev.IsRequest || ev.Method != "INVITE" || ev.CallID != "call-1" || ev.SrcPort != 5060 {
		t.Errorf("event = %+v", ev)
	}
	if ev.SDP == nil || len(ev.SDP.Media) != 1 {
		t.Fatalf("SDP = %+v, want one media section", ev.SDP)
	}
	m := ev.SDP.Media[0]
	if m.Type != "video" || m.Port != 30000 || m.Mode != "recvonly" || m.PayloadDesc() != "96=PS/90000" {
		t.Errorf("media = %+v payload=%q", m, m.PayloadDesc())
	}
	if len(info.Streams) != 1 || info.Streams[0].SrcPort != 30000 || info.Streams[0].DstPort != 30018 {
		t.Errorf("streams = %+v, want ports 30000->30018", info.Streams)
	}
	if !hasCode(info.Problems, CodeSDPSSRCMismatch) {
		t.Errorf("problems = %+v, want %s", info.Problems, CodeSDPSSRCMismatch)
	}
}

// TestOpenSIPOnlyTCPMediaExplainsNoRTP: a signalling-only capture whose SDP
// negotiated TCP/RTP/AVP must say so beside the generic "no RTP" error.
func TestOpenSIPOnlyTCPMediaExplainsNoRTP(t *testing.T) {
	sdp := "v=0\r\no=34020000001320000001 0 0 IN IP4 192.168.1.10\r\ns=Play\r\n" +
		"c=IN IP4 192.168.1.10\r\nm=video 30009 TCP/RTP/AVP 96\r\na=recvonly\r\na=rtpmap:96 PS/90000\r\na=setup:passive\r\n"
	frames := [][]byte{
		ethernetUDP(5060, 5060, sipMessage("INVITE sip:34020000001320000001@3402000000 SIP/2.0", sdp)),
		ethernetUDP(5060, 5060, []byte("SIP/2.0 200 OK\r\nCall-ID: call-1\r\nCSeq: 20 INVITE\r\n\r\n")),
	}
	_, info, err := Open(writeTemp(t, "sip-only.pcap", pcapFile(1, frames)))
	if err == nil {
		t.Fatal("Open accepted a capture with no RTP")
	}
	if len(info.SIPEvents) != 2 {
		t.Fatalf("SIPEvents = %d, want 2", len(info.SIPEvents))
	}
	if info.SIPEvents[1].IsRequest || info.SIPEvents[1].StatusCode != 200 {
		t.Errorf("response = %+v", info.SIPEvents[1])
	}
	if !hasCode(info.Problems, CodeSIPNoMedia) || !hasCode(info.Problems, CodeNoRTP) {
		t.Errorf("problems = %+v, want %s and %s", info.Problems, CodeSIPNoMedia, CodeNoRTP)
	}
}

// TestAnalyzeStreamDTSFromPTS: a PES with only a PTS has DTS == PTS, so a
// timestamp that goes backwards or jumps must be reported even when no PES in
// the capture spells out a DTS field.
func TestAnalyzeStreamDTSFromPTS(t *testing.T) {
	mk := func(pts uint64) []byte {
		return psFrame(pesPacket(0xE0, pts, []byte{0, 0, 0, 1, 0x65, 0x01}))
	}
	play := []playFrame{
		{ssrc: 1, seq: 0, ts: 0, payload: mk(7200), order: 0},
		{ssrc: 1, seq: 1, ts: 3600, payload: mk(3600), order: 1},
		{ssrc: 1, seq: 2, ts: 7200, payload: mk(360000), order: 2},
	}
	var probs []Problem
	a := analyzeStream(nil, play, "H.264", "")
	a.findings(&probs)
	if a.DTSBack != 1 || a.DTSJump != 1 {
		t.Errorf("DTS back=%d jump=%d, want 1/1", a.DTSBack, a.DTSJump)
	}
	if a.MaxDTSJump < 3*time.Second {
		t.Errorf("MaxDTSJump = %v, want > 3s", a.MaxDTSJump)
	}
	if !hasCode(probs, CodePSDTSBackward) || !hasCode(probs, CodePSDTSJump) {
		t.Errorf("problems = %+v, want DTS backward and jump", probs)
	}
}

// TestOpenSugarDumpWallClockRate: the Sugar dump header carries a wall-clock
// timestamp. A dump whose media clock advances far slower than its wall span
// must be called out, as the reference tool does.
func TestOpenSugarDumpWallClockRate(t *testing.T) {
	var out []byte
	put := func(typ uint32, tsMS uint64, body []byte) {
		head := make([]byte, 24)
		binary.BigEndian.PutUint32(head[0:4], 3)
		binary.BigEndian.PutUint32(head[4:8], typ)
		binary.BigEndian.PutUint32(head[8:12], uint32(len(body)))
		binary.BigEndian.PutUint64(head[12:20], tsMS)
		copy(head[20:24], "LALD")
		out = append(out, head...)
		out = append(out, body...)
	}
	put(49, 1000, []byte("Sugar v0.0.1 (Sugar)"))
	// Two packets 40 ms of media apart, but 40 s apart on the wall clock.
	put(1, 1_000_000, rtpBytes(1, 0, 0, psPayload(64)))
	put(1, 1_040_000, rtpBytes(1, 1, 3600, psPayload(32)))
	path := writeTemp(t, "slow.rtp", out)

	_, info, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	an := info.Analysis
	if an == nil || !an.HasWall || an.WallSpan < 39*time.Second {
		t.Fatalf("analysis = %+v, want a 40s wall span", an)
	}
	if an.TSNonStep != 0 || an.MaxTSStep != 3600 {
		t.Errorf("step = non3600 %d max %d, want 0 / 3600", an.TSNonStep, an.MaxTSStep)
	}
	if !hasCode(info.Problems, CodeRateSlow) {
		t.Errorf("problems = %+v, want %s", info.Problems, CodeRateSlow)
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
