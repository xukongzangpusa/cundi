// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gbsip

import (
	"bytes"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestURLRoundTrip(t *testing.T) {
	cfg := Config{
		DeviceIP: "192.168.1.64", DevicePort: 5060,
		DeviceID: "34020000001320000001", ChannelID: "34020000001310000001",
		Transport: "udp", RecvIP: "192.168.1.10", RecvPort: 0,
	}
	got, err := ParseURL(cfg.URL())
	if err != nil {
		t.Fatalf("ParseURL: %v", err)
	}
	if got != cfg {
		t.Fatalf("round trip = %+v, want %+v", got, cfg)
	}
}

func TestURLDefaults(t *testing.T) {
	cfg, err := ParseURL("gb28181://10.0.0.2?device=34020000001320000001&channel=34020000001310000001&recvip=10.0.0.1")
	if err != nil {
		t.Fatalf("ParseURL: %v", err)
	}
	if cfg.DevicePort != 5060 || cfg.Transport != TransportUDP {
		t.Fatalf("defaults = %+v", cfg)
	}
}

func TestParseURLRejectsWhatCannotPlay(t *testing.T) {
	for _, raw := range []string{
		"http://10.0.0.2/live",
		"gb28181://10.0.0.2?channel=34020000001310000001",
		"gb28181://10.0.0.2?device=34020000001320000001&recvip=10.0.0.1&transport=sctp",
	} {
		if _, err := ParseURL(raw); err == nil {
			t.Fatalf("ParseURL(%q) accepted an unusable session", raw)
		}
	}
}

func TestSDPOffersTheBoundPort(t *testing.T) {
	s := &Session{
		cfg: Config{
			DeviceID: "34020000001320000001", ChannelID: "34020000001310000001",
			Transport: TransportUDP, RecvIP: "10.0.0.1",
		},
		mediaPort: 31000, ssrc: "0123456789",
	}
	sdp := s.sdp()
	for _, want := range []string{
		"m=video 31000 RTP/AVP 96",
		"c=IN IP4 10.0.0.1",
		"a=recvonly",
		"a=rtpmap:96 PS/90000",
		"y=0123456789",
	} {
		if !strings.Contains(sdp, want) {
			t.Fatalf("SDP missing %q:\n%s", want, sdp)
		}
	}

	s.cfg.Transport = TransportTCP
	if got := s.sdp(); !strings.Contains(got, "TCP/RTP/AVP") ||
		!strings.Contains(got, "a=setup:passive") || !strings.Contains(got, "a=connection:new") {
		t.Fatalf("TCP SDP = %s", got)
	}
}

func TestParseResponse(t *testing.T) {
	raw := []byte("SIP/2.0 200 OK\r\n" +
		"To: <sip:34020000001310000001@3402000000>;tag=abc\r\n" +
		"CSeq: 1 INVITE\r\nContent-Length: 0\r\n\r\n")
	code, reason, to := parseResponse(raw)
	if code != 200 || reason != "OK" || !strings.Contains(to, "tag=abc") {
		t.Fatalf("parseResponse = %d %q %q", code, reason, to)
	}
	if code, _, _ := parseResponse([]byte("not sip\r\n\r\n")); code != 0 {
		t.Fatalf("garbage parsed as status %d", code)
	}
}

func TestBuildOKKeepsTheDialogue(t *testing.T) {
	req := []byte("BYE sip:34020000001310000001@3402000000 SIP/2.0\r\n" +
		"Via: SIP/2.0/UDP 10.0.0.1:5060;branch=z9hG4bK1\r\n" +
		"From: <sip:34020000001310000001@3402000000>;tag=a\r\n" +
		"To: <sip:34020000002000000001@3402000000>;tag=b\r\n" +
		"Call-ID: abc\r\nCSeq: 2 BYE\r\nContent-Length: 0\r\n\r\n")
	ok := string(buildOK(req))
	for _, want := range []string{"SIP/2.0 200 OK", "Call-ID: abc", "CSeq: 2 BYE"} {
		if !strings.Contains(ok, want) {
			t.Fatalf("200 OK missing %q:\n%s", want, ok)
		}
	}
	if !strings.HasSuffix(ok, "\r\n\r\n") {
		t.Fatalf("200 OK has no header terminator: %q", ok)
	}
}

func TestSplitRTPStripsHeader(t *testing.T) {
	pkt := []byte{0x80, 0x60, 0x00, 0x01, 0, 0, 0, 0, 0, 0, 0, 9}
	pkt = append(pkt, psPackStart...)
	got, ok := splitRTP(pkt)
	if !ok {
		t.Fatal("splitRTP refused a version 2 packet")
	}
	if got.ssrc != 9 || got.seq != 1 || !bytes.Equal(got.payload, psPackStart) {
		t.Fatalf("splitRTP = %+v", got)
	}
	if _, ok := splitRTP([]byte{0x80, 72, 0, 1, 0, 0, 0, 0, 0, 0, 0, 9}); ok {
		t.Fatal("splitRTP accepted an RTCP payload")
	}
}

// psSpan builds the bytes the start logic reads: a pack header, a video PES and
// either the parameter set with its key frame, or the key frame alone.
func psSpan(withParameterSet bool) []byte {
	b := append([]byte{}, psPackStart...)
	b = append(b, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)    // pack header remainder
	b = append(b, 0, 0, 1, 0xE0, 0, 0, 0x80, 0, 0) // video PES header
	if withParameterSet {
		b = append(b, 0, 0, 1, 0x67, 0x42, 0x00, 0x1E) // SPS
		b = append(b, 0, 0, 1, 0x68, 0xCE, 0x3C, 0x80) // PPS
	}
	b = append(b, 0, 0, 1, 0x65, 0x88, 0x84) // IDR
	return b
}

func TestDepacketizerStartsAtThePackThatCarriesAParameterSet(t *testing.T) {
	var out bytes.Buffer
	d := &depacketizer{}
	body := psSpan(true)
	// The join point lands mid-pack; the parameter set arrives split across
	// payloads the way RTP delivers it.
	if !d.push(rtpPacket{ssrc: 7, seq: 1, payload: []byte{1, 2, 3}}, &out) {
		t.Fatal("push refused a live writer")
	}
	if out.Len() != 0 {
		t.Fatalf("wrote %d bytes before a pack header", out.Len())
	}
	d.push(rtpPacket{ssrc: 7, seq: 2, payload: body[:len(body)-5]}, &out)
	d.push(rtpPacket{ssrc: 7, seq: 3, payload: body[len(body)-5:]}, &out)
	if out.Len() != 0 {
		t.Fatalf("wrote %d bytes before the settle window ended", out.Len())
	}
	// The fourth packet ends the settle window; the held bytes play in order and
	// start on the pack header before the parameter set.
	d.push(rtpPacket{ssrc: 7, seq: 4, payload: []byte{0x0D}}, &out)
	want := append(append([]byte{}, body...), 0x0D)
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatalf("stream = %v, want the span from its pack header", out.Bytes())
	}
	// A retransmission of the same sequence number must not duplicate bytes.
	before := out.Len()
	d.push(rtpPacket{ssrc: 7, seq: 3, payload: body[len(body)-5:]}, &out)
	if out.Len() != before {
		t.Fatalf("retransmission wrote %d extra bytes", out.Len()-before)
	}
	// Another channel's SSRC on the same socket is not this session.
	d.push(rtpPacket{ssrc: 8, seq: 5, payload: []byte{9, 9}}, &out)
	if out.Len() != before {
		t.Fatal("a foreign SSRC reached the stream")
	}
}

func TestDepacketizerWaitsForTheParameterSet(t *testing.T) {
	var out bytes.Buffer
	d := &depacketizer{}
	for seq := uint16(1); seq <= 4; seq++ {
		d.push(rtpPacket{ssrc: 7, seq: seq, payload: psSpan(false)}, &out)
	}
	if out.Len() != 0 {
		t.Fatalf("started on a key frame whose SPS/PPS never arrived: %d bytes", out.Len())
	}
}

func TestDepacketizerPlaysOutOfOrderPacketsInOrder(t *testing.T) {
	var out bytes.Buffer
	d := &depacketizer{}
	first := psSpan(true)
	// Arrival order 1, 3, 2, 4: the settle window holds the opening packets, so
	// the reader starts on the lowest sequence number and the rest play in order.
	d.push(rtpPacket{ssrc: 7, seq: 1, payload: first}, &out)
	d.push(rtpPacket{ssrc: 7, seq: 3, payload: []byte{0xBB}}, &out)
	d.push(rtpPacket{ssrc: 7, seq: 2, payload: []byte{0xAA}}, &out)
	d.push(rtpPacket{ssrc: 7, seq: 4, payload: []byte{0xCC}}, &out)
	want := append(append(append(append([]byte{}, first...), 0xAA), 0xBB), 0xCC)
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatalf("stream = %v, want the payloads in sequence order", out.Bytes())
	}
}

func TestDepacketizerOrdersAcrossTheSequenceWrap(t *testing.T) {
	var out bytes.Buffer
	d := &depacketizer{}
	first := psSpan(true)
	d.push(rtpPacket{ssrc: 7, seq: 65534, payload: first}, &out)
	d.push(rtpPacket{ssrc: 7, seq: 0, payload: []byte{0xAA}}, &out)
	d.push(rtpPacket{ssrc: 7, seq: 65535, payload: []byte{0xBB}}, &out)
	d.push(rtpPacket{ssrc: 7, seq: 1, payload: []byte{0xCC}}, &out)
	want := append(append(append(append([]byte{}, first...), 0xBB), 0xAA), 0xCC)
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatalf("stream = %v, want 65534, 65535, 0, 1 in order", out.Bytes())
	}
}

func TestDepacketizerGivesUpOnAMissingSequence(t *testing.T) {
	var out bytes.Buffer
	d := &depacketizer{}
	span := psSpan(true)
	d.push(rtpPacket{ssrc: 7, seq: 1, payload: span}, &out)
	// Sequence number 2 never arrives; once the window is full the reader must
	// resume at 3 instead of stalling for the rest of the session.
	for seq := uint16(3); seq < 3+reorderWindow+8; seq++ {
		d.push(rtpPacket{ssrc: 7, seq: seq, payload: []byte{0xCC}}, &out)
	}
	// The bytes after the loss are a fragment until a pack header arrives, so the
	// stream carries on from the next one.
	body := append([]byte{0xAA, 0xBB, 0}, psPackStart...)
	d.push(rtpPacket{ssrc: 7, seq: 3 + reorderWindow + 8, payload: body}, &out)
	if out.Len() <= len(span) {
		t.Fatalf("reader stalled on a missing sequence number: %d bytes", out.Len())
	}
	if d.lost == 0 {
		t.Fatal("the skipped gap was not counted")
	}
}

func TestDepacketizerResyncsAtTheNextPackAfterALoss(t *testing.T) {
	var out bytes.Buffer
	d := &depacketizer{}
	d.started, d.resync = true, true
	// The bytes after a loss begin inside the PES it interrupted; only from the
	// next pack header do they describe themselves correctly again.
	if !d.resyncWrite([]byte{0xAA, 0xBB, 0, 0, 1, 0xBA, 0x11, 0x22}, &out) {
		t.Fatal("resync write refused a live writer")
	}
	if !bytes.Equal(out.Bytes(), []byte{0, 0, 1, 0xBA, 0x11, 0x22}) {
		t.Fatalf("stream = %v, want the bytes from the pack header", out.Bytes())
	}
	if d.resync {
		t.Fatal("resync was not cleared")
	}
}

func TestDepacketizerResyncWaitsForAPackSplitAcrossPayloads(t *testing.T) {
	var out bytes.Buffer
	d := &depacketizer{}
	d.started, d.resync = true, true
	d.resyncWrite([]byte{0xAA, 0xBB, 0}, &out)
	if out.Len() != 0 {
		t.Fatalf("wrote %d bytes before a pack header", out.Len())
	}
	d.resyncWrite([]byte{0, 1, 0xBA, 0x33}, &out)
	if !bytes.Equal(out.Bytes(), []byte{0, 0, 1, 0xBA, 0x33}) {
		t.Fatalf("stream = %v, want the pack header carried across payloads", out.Bytes())
	}
}

func TestSkipGapAsksForAResync(t *testing.T) {
	d := &depacketizer{next: 5, buf: map[uint16]heldPacket{7: {payload: []byte{1}}}}
	d.skipGap()
	if d.next != 7 || !d.resync || d.lost != 1 {
		t.Fatalf("next = %d, resync = %v, lost = %d", d.next, d.resync, d.lost)
	}
}

func TestPushStopsWhenTheWriterIsGone(t *testing.T) {
	pr, pw := io.Pipe()
	_ = pr.CloseWithError(io.ErrClosedPipe)
	var out io.Writer = pw
	d := depacketizer{}
	// Held bytes are written once the settle window ends, so a burst of packets
	// is where a dead reader shows.
	alive := true
	for seq := uint16(1); seq <= 4 && alive; seq++ {
		payload := []byte{0x0A}
		if seq == 1 {
			payload = psSpan(true)
		}
		alive = d.push(rtpPacket{ssrc: 1, seq: seq, payload: payload}, out)
	}
	if alive {
		t.Fatal("push reported success on a closed pipe")
	}
}

func TestLocalIPv4sSkipsLoopback(t *testing.T) {
	for _, ip := range LocalIPv4s() {
		parsed := net.ParseIP(ip)
		if parsed == nil || parsed.IsLoopback() {
			t.Fatalf("LocalIPv4s returned %q", ip)
		}
	}
}

// Close must release the media socket at once: a reconnect binds the same
// receive port, and the pump's idle deadline would otherwise hold it for ten
// seconds.
func TestCloseReleasesMediaPort(t *testing.T) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	addr := conn.LocalAddr().(*net.UDPAddr)
	pr, pw := io.Pipe()
	s := &Session{media: conn, pr: pr, pw: pw}
	go s.pumpUDP(conn)
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	deadline := time.Now().Add(time.Second)
	for {
		again, err := net.ListenUDP("udp4", addr)
		if err == nil {
			_ = again.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("media port still bound after Close: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
