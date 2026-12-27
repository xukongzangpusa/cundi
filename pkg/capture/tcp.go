// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"encoding/binary"
	"sort"
	"strconv"
)

// tcpSeg is one TCP segment's payload, in capture order.
type tcpSeg struct {
	seq     uint32
	data    []byte
	wall    int64
	hasWall bool
}

// wallMark ties a byte offset in a reassembled TCP stream to the capture wall
// time of the segment that carried it, so RTP frames recovered from TCP get
// the same wall clock as UDP frames.
type wallMark struct {
	off     int
	wall    int64
	hasWall bool
}

// tcpFlow gathers the segments of one direction of a connection. first is the
// capture index of its first segment, so its RTP frames keep their place
// against the UDP frames of the same capture.
type tcpFlow struct {
	first int
	segs  []tcpSeg
}

// reassembleTCP joins a flow's segments in sequence order. Segments may arrive
// out of order in a capture, so they are sorted first (32-bit wrap aware); a
// gap is accepted by appending what arrived next, and a retransmission of bytes
// already joined is trimmed or dropped. gaps and dups feed the report.
func reassembleTCP(flow *tcpFlow) (blob []byte, gaps, dups int, marks []wallMark) {
	if len(flow.segs) == 0 {
		return nil, 0, 0, nil
	}
	// Sequence numbers wrap at 32 bits; ordering by their signed difference
	// puts the stream in capture order across the wrap.
	sort.SliceStable(flow.segs, func(i, j int) bool {
		return int32(flow.segs[i].seq-flow.segs[j].seq) < 0
	})
	total := 0
	for _, s := range flow.segs {
		total += len(s.data)
	}
	blob = make([]byte, 0, total)
	next := flow.segs[0].seq
	for _, s := range flow.segs {
		data := s.data
		rel := s.seq - next
		if rel != 0 && rel >= 1<<31 {
			// Starts before the reader: a duplicate, or a retransmission that
			// overlaps bytes already joined. Only the new tail is kept.
			back := next - s.seq
			if uint64(back) >= uint64(len(data)) {
				dups++
				continue
			}
			data = data[back:]
			rel = 0
		}
		if rel != 0 {
			gaps++
		}
		if s.hasWall {
			marks = append(marks, wallMark{off: len(blob), wall: s.wall, hasWall: true})
		}
		blob = append(blob, data...)
		next = s.seq + uint32(len(s.data))
	}
	return blob, gaps, dups, marks
}

// tcpFrameOK reports whether a 2-byte length prefix at o frames a complete RTP
// packet. GB28181 sends RTP over TCP with this prefix (RFC 4571).
func tcpFrameOK(b []byte, o int) bool {
	if o < 0 || o+2+12 > len(b) {
		return false
	}
	length := int(binary.BigEndian.Uint16(b[o : o+2]))
	if length < 12 || o+2+length > len(b) {
		return false
	}
	return b[o+2]>>6 == 2
}

// framesFromTCP turns a reassembled connection into RTP frames. It finds the
// first frame boundary by requiring two consecutive plausible frames, and
// resyncs the same way whenever a length field runs into a dead end; a capture
// that starts mid-frame therefore still yields every frame after the first
// boundary.
func framesFromTCP(blob []byte, firstOrder int, marks []wallMark, probs *[]Problem) []rtpPacket {
	sort.SliceStable(marks, func(i, j int) bool { return marks[i].off < marks[j].off })
	const scanLimit = 1 << 16
	start := -1
	limit := len(blob)
	if limit > scanLimit {
		limit = scanLimit
	}
	for o := 0; o+4 <= limit; o++ {
		if !tcpFrameOK(blob, o) {
			continue
		}
		next := o + 2 + int(binary.BigEndian.Uint16(blob[o:o+2]))
		if tcpFrameOK(blob, next) {
			start = o
			break
		}
	}
	if start < 0 {
		return nil
	}

	var frames []rtpPacket
	skipped := 0
	off := start
	for off+2 <= len(blob) {
		length := int(binary.BigEndian.Uint16(blob[off : off+2]))
		if length < 12 || off+2+length > len(blob) || blob[off+2]>>6 != 2 {
			found := -1
			end := off + scanLimit
			if end > len(blob) {
				end = len(blob)
			}
			for k := off + 1; k+4 <= end; k++ {
				if !tcpFrameOK(blob, k) {
					continue
				}
				next := k + 2 + int(binary.BigEndian.Uint16(blob[k:k+2]))
				if tcpFrameOK(blob, next) {
					found = k
					break
				}
			}
			if found < 0 {
				break
			}
			skipped += found - off
			off = found
			continue
		}
		if pk, ok := parseRTP(blob[off+2 : off+2+length]); ok {
			pk.order = firstOrder + len(frames)
			pk.wall, pk.hasWall = wallAt(marks, off)
			frames = append(frames, pk)
		}
		off += 2 + length
	}
	if skipped > 0 && probs != nil {
		*probs = append(*probs, Problem{Level: LevelWarn, Code: CodeTCPResync, Args: []any{skipped}})
	}
	// A single stray frame is far more likely to be a coincidence inside a
	// non-media connection than a real RTP stream.
	if len(frames) < 2 {
		return nil
	}
	return frames
}

// wallAt returns the capture wall time of the TCP segment holding byte off.
func wallAt(marks []wallMark, off int) (int64, bool) {
	if len(marks) == 0 {
		return 0, false
	}
	i := sort.Search(len(marks), func(i int) bool { return marks[i].off > off }) - 1
	if i < 0 {
		return 0, false
	}
	return marks[i].wall, marks[i].hasWall
}

// udpPayload reads UDP's ports and payload. A datagram whose length field is
// invalid is clamped to what was captured.
func udpPayload(b []byte) (sport, dport int, payload []byte, ok bool) {
	if len(b) < 8 {
		return 0, 0, nil, false
	}
	sport = int(binary.BigEndian.Uint16(b[0:2]))
	dport = int(binary.BigEndian.Uint16(b[2:4]))
	length := int(binary.BigEndian.Uint16(b[4:6]))
	if length < 8 || length > len(b) {
		length = len(b)
	}
	return sport, dport, b[8:length], true
}

// tcpSegment reads TCP's ports, sequence number and payload.
func tcpSegment(b []byte) (sport, dport int, seq uint32, payload []byte, ok bool) {
	if len(b) < 20 {
		return 0, 0, 0, nil, false
	}
	offset := int(b[12]>>4) * 4
	if offset < 20 || offset > len(b) {
		return 0, 0, 0, nil, false
	}
	sport = int(binary.BigEndian.Uint16(b[0:2]))
	dport = int(binary.BigEndian.Uint16(b[2:4]))
	seq = binary.BigEndian.Uint32(b[4:8])
	return sport, dport, seq, b[offset:], true
}

// flowKey names one direction of a connection without importing net.
func flowKey(p l4Packet, sport, dport int) string {
	return string(p.src) + ":" + strconv.Itoa(sport) + "|" + string(p.dst) + ":" + strconv.Itoa(dport)
}
