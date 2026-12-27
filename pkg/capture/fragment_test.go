// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

// fragmentIPv4 splits one IPv4 packet into fragments of at most mtu payload
// bytes, setting the MF bit and 8-byte-aligned offsets as a real sender does.
func fragmentIPv4(ip []byte, mtu int) [][]byte {
	ihl := int(ip[0]&0x0F) * 4
	payload := ip[ihl:]
	var out [][]byte
	for off := 0; off < len(payload); {
		end := off + mtu
		if end > len(payload) {
			end = len(payload)
		}
		more := end < len(payload)
		head := append([]byte(nil), ip[:ihl]...)
		flagsFrag := uint16(off / 8) // low 13 bits are the 8-byte offset
		if more {
			flagsFrag |= 0x2000
		}
		binary.BigEndian.PutUint16(head[2:4], uint16(ihl+end-off))
		binary.BigEndian.PutUint16(head[6:8], flagsFrag)
		out = append(out, append(head, payload[off:end]...))
		off = end
	}
	return out
}

func ethernetIPv4(ip []byte) []byte {
	frame := make([]byte, 14, 14+len(ip))
	binary.BigEndian.PutUint16(frame[12:14], 0x0800)
	return append(frame, ip...)
}

// A 1356-byte UDP RTP packet on Ethernet is carried as two IP fragments. Only
// the first fragment has the UDP/RTP header; without joining them the payload
// is truncated and the picture breaks into blocks.
func TestOpenFragmentedUDPRTP(t *testing.T) {
	ps := psPayload(1356)
	rtp := rtpBytes(7, 0, 0, ps)
	udp := make([]byte, 8, 8+len(rtp))
	binary.BigEndian.PutUint16(udp[0:2], 40002)
	binary.BigEndian.PutUint16(udp[2:4], 30000)
	binary.BigEndian.PutUint16(udp[4:6], uint16(8+len(rtp)))
	udp = append(udp, rtp...)

	ip := make([]byte, 20, 20+len(udp))
	ip[0] = 0x45
	binary.BigEndian.PutUint16(ip[2:4], uint16(20+len(udp)))
	ip[8] = 64
	ip[9] = 17
	copy(ip[12:16], []byte{192, 168, 1, 131})
	copy(ip[16:20], []byte{192, 168, 1, 127})
	ip = append(ip, udp...)

	fragments := fragmentIPv4(ip, 696)
	if len(fragments) != 2 {
		t.Fatalf("got %d fragments, want 2", len(fragments))
	}
	frames := [][]byte{ethernetIPv4(fragments[0]), ethernetIPv4(fragments[1])}
	path := writeTemp(t, "frag.pcap", pcapFile(1, frames))

	s, info, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !info.Playable || info.RTPPackets != 1 {
		t.Fatalf("info = %+v, rtp = %d", info, info.RTPPackets)
	}
	if got := readAll(t, s); !bytes.Equal(got, ps) {
		t.Fatalf("stream = %d bytes, want %d (full reassembled payload)", len(got), len(ps))
	}
}

// A fresh first fragment with an ID already pending supersedes the old buffer.
// Evicting the stale entry when the table fills must not delete the
// replacement, or the datagram would be lost even though all its pieces came.
func TestFragmentEvictionKeepsReplacement(t *testing.T) {
	ip := make([]byte, 20, 36)
	ip[0] = 0x45
	binary.BigEndian.PutUint16(ip[2:4], 36)
	ip[9] = 17
	ip[4], ip[5] = 0x12, 0x34
	ip = append(ip, bytes.Repeat([]byte{0xAA}, 16)...)
	frags := fragmentIPv4(ip, 8)
	if len(frags) != 2 {
		t.Fatalf("got %d fragments, want 2", len(frags))
	}

	var f ipFragments
	if out, _, _, _ := f.feed(frags[0], 0, 0, false); out != nil {
		t.Fatal("an incomplete datagram must not be emitted")
	}
	// Same ID, new first fragment: replaces the buffer but leaves a stale entry.
	if out, _, _, _ := f.feed(frags[0], 1, 0, false); out != nil {
		t.Fatal("an incomplete datagram must not be emitted")
	}
	// Fill the table far enough to evict the stale entry, not the replacement.
	for i := 0; i < maxPendingFragments-1; i++ {
		other := append([]byte(nil), ip...)
		binary.BigEndian.PutUint16(other[4:6], uint16(0x5000+i))
		f.feed(fragmentIPv4(other, 8)[0], 100+i, 0, false)
	}
	out, _, _, _ := f.feed(frags[1], 200, 0, false)
	if out == nil {
		t.Fatal("evicting the stale entry dropped the replacement datagram")
	}
	if got, want := out[20:], ip[20:]; !bytes.Equal(got, want) {
		t.Fatalf("reassembled payload = %x, want %x", got, want)
	}
}

// A bare H.265 capture whose RTP timestamp clock jumps (audio/video share an
// SSRC) must seek by the capture wall clock and land on the key frame with its
// VPS/SPS/PPS ahead of it.
func TestSeekBareH265UsesWallClock(t *testing.T) {
	vps := []byte{0, 0, 0, 1, 0x40, 0x01, 0x0c, 0x01}
	sps := []byte{0, 0, 0, 1, 0x42, 0x01, 0x01, 0x01}
	pps := []byte{0, 0, 0, 1, 0x44, 0x01, 0xc0, 0xf2}
	idr := []byte{0, 0, 0, 1, 0x26, 0x01, 0xaf, 0x15}
	p := []byte{0, 0, 0, 1, 0x02, 0x01, 0xd0, 0x00}
	nals := [][]byte{vps, sps, pps, idr, p, p, p, vps, sps, pps, idr, p}

	// wall time in microseconds: first GOP at 0 s, second GOP at 7 s, tail at 8 s.
	walls := []int64{
		0, 0, 0, 0, // VPS/SPS/PPS/IDR at 0 s
		1e6, 2e6, 3e6, // P frames
		7e6, 7e6, 7e6, 7e6, // VPS/SPS/PPS/IDR at 7 s
		8e6, // trailing P frame at 8 s
	}
	s := &Stream{format: "hevc", useWall: true}
	for i, nal := range nals {
		// RTP ts deliberately jumps wildly; wall time is the honest clock.
		s.frames = append(s.frames, frame{
			ssrc:    1,
			ts:      uint32(i) * 5901750,
			payload: nal,
			wall:    walls[i],
			hasWall: true,
		})
	}
	s.seekTo(8500 * time.Millisecond)
	if s.start != 7*time.Second {
		t.Errorf("start = %v, want 7s (the GOP key frame before 8.5s)", s.start)
	}
	if len(s.frames) != 5 {
		t.Fatalf("frames kept = %d, want 5 (VPS/SPS/PPS + IDR + trailing P)", len(s.frames))
	}
	if !paramSetNAL(payloadOf(s.frames[0]), "hevc") || !keyFrame(payloadOf(s.frames[3])) {
		t.Fatal("seek start must carry VPS/SPS/PPS followed by the IDR")
	}
}
