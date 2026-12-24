// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"bytes"
	"testing"
)

// rtpPT builds an RTP packet with a chosen payload type, for captures that
// interleave G.711 audio and video on the same SSRC.
func rtpPT(ssrc uint32, seq uint16, ts uint32, pt uint8, payload []byte) []byte {
	b := rtpBytes(ssrc, seq, ts, payload)
	b[1] = pt
	return b
}

// h265RTPPackets is one RFC 7798 access unit (VPS, SPS, PPS, SEI, fragmented
// IDR) with a PCMA audio packet interleaved on the same SSRC, as GB28181
// devices send it.
func h265RTPPackets() ([][]byte, []byte) {
	vps := []byte{0x40, 0x01, 0x0c, 0x01, 0xff, 0xff, 0x01, 0x60}
	sps := []byte{0x42, 0x01, 0x01, 0x01, 0x60, 0x00, 0x00, 0x03}
	pps := []byte{0x44, 0x01, 0xc0, 0xf2, 0x8e, 0x78, 0x3b, 0x34}
	sei := []byte{0x4e, 0x01, 0xe5, 0x04, 0x0f, 0xfe, 0x00, 0x80}
	fuStart := []byte{0x62, 0x01, 0x93, 0xaa, 0xbb}
	fuEnd := []byte{0x62, 0x01, 0x53, 0xcc, 0xdd}
	const ssrc = 0x12345678
	packets := [][]byte{
		rtpPT(ssrc, 0, 0, 108, vps),
		rtpPT(ssrc, 1, 0, 108, sps),
		rtpPT(ssrc, 2, 0, 108, pps),
		rtpPT(ssrc, 3, 0, 108, sei),
		rtpPT(ssrc, 4, 0, 108, fuStart),
		rtpPT(ssrc, 5, 0, 8, []byte{0xd5, 0xd5, 0xd5, 0xd5}),
		rtpPT(ssrc, 6, 0, 108, fuEnd),
	}
	var want []byte
	for _, nal := range [][]byte{vps, sps, pps, sei, {0x26, 0x01, 0xaa, 0xbb, 0xcc, 0xdd}} {
		want = append(want, annexBStartCode...)
		want = append(want, nal...)
	}
	return packets, want
}

func TestOpenH265RTPUDP(t *testing.T) {
	packets, want := h265RTPPackets()
	frames := make([][]byte, 0, len(packets))
	for _, p := range packets {
		frames = append(frames, ethernetUDP(40002, 30000, p))
	}
	path := writeTemp(t, "h265.pcap", pcapFile(1, frames))

	s, info, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if s.Format() != "hevc" {
		t.Errorf("Format = %q, want hevc", s.Format())
	}
	if !info.Playable || info.VideoCodec != "H.265" || info.AudioCodec != "G.711A" {
		t.Errorf("info codec = %q/%q playable=%v", info.VideoCodec, info.AudioCodec, info.Playable)
	}
	if len(info.Streams) != 1 || !info.Streams[0].Primary {
		t.Errorf("streams = %+v, want one primary stream", info.Streams)
	}
	got := readAll(t, s)
	if !bytes.Equal(got, want) {
		t.Fatalf("stream bytes =\n%x\nwant\n%x", got, want)
	}
}

func TestOpenH265RTPOverTCP(t *testing.T) {
	packets, want := h265RTPPackets()
	var flow []byte
	for _, p := range packets {
		flow = append(flow, be16(uint16(len(p)))...)
		flow = append(flow, p...)
	}
	path := writeTemp(t, "h265_tcp.pcapng", pcapngFile([][]byte{ethernetTCP(40006, 30000, 1000, flow)}))

	s, info, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if s.Format() != "hevc" {
		t.Errorf("Format = %q, want hevc", s.Format())
	}
	if !info.Playable || info.VideoCodec != "H.265" {
		t.Errorf("info = %+v", info)
	}
	if got := readAll(t, s); !bytes.Equal(got, want) {
		t.Fatalf("stream bytes =\n%x\nwant\n%x", got, want)
	}
}

func TestOpenH264RTPFU(t *testing.T) {
	sps := []byte{0x67, 0x42, 0x00, 0x1f}
	pps := []byte{0x68, 0xce, 0x38, 0x80}
	fuStart := []byte{0x7c, 0x85, 0xaa, 0xbb}
	fuEnd := []byte{0x7c, 0x45, 0xcc, 0xdd}
	const ssrc = 0x22334455
	frames := [][]byte{
		ethernetUDP(30000, 30018, rtpPT(ssrc, 0, 0, 96, sps)),
		ethernetUDP(30000, 30018, rtpPT(ssrc, 1, 0, 96, pps)),
		ethernetUDP(30000, 30018, rtpPT(ssrc, 2, 3600, 96, fuStart)),
		ethernetUDP(30000, 30018, rtpPT(ssrc, 3, 3600, 96, fuEnd)),
	}
	path := writeTemp(t, "h264.pcap", pcapFile(1, frames))

	s, info, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if s.Format() != "h264" || info.VideoCodec != "H.264" {
		t.Errorf("format=%q codec=%q, want h264/H.264", s.Format(), info.VideoCodec)
	}
	var want []byte
	for _, nal := range [][]byte{sps, pps, {0x65, 0xaa, 0xbb, 0xcc, 0xdd}} {
		want = append(want, annexBStartCode...)
		want = append(want, nal...)
	}
	if got := readAll(t, s); !bytes.Equal(got, want) {
		t.Fatalf("stream bytes =\n%x\nwant\n%x", got, want)
	}
}

func TestOpenH265RPTPacketLossDropsBrokenFragment(t *testing.T) {
	packets, want := h265RTPPackets()
	// Drop the FU end packet, leaving an unfinished fragment and an audio packet.
	packets = packets[:6]
	frames := make([][]byte, 0, len(packets))
	for _, p := range packets {
		frames = append(frames, ethernetUDP(40002, 30000, p))
	}
	path := writeTemp(t, "h265_loss.pcap", pcapFile(1, frames))

	s, info, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if s.Format() != "hevc" {
		t.Errorf("Format = %q, want hevc", s.Format())
	}
	if !hasCode(info.Problems, CodeRTPVideoDamaged) {
		t.Errorf("problems = %+v, want %s", info.Problems, CodeRTPVideoDamaged)
	}
	// Only the four complete single-NAL units survive; the half IDR is dropped.
	got := readAll(t, s)
	if !bytes.Equal(got, want[:len(want)-len(annexBStartCode)-6]) {
		t.Fatalf("stream bytes =\n%x\nwant\n%x", got, want[:len(want)-10])
	}
}
