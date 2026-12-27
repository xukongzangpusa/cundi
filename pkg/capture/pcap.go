// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"
)

// record is one captured frame, or one raw RTP packet from an rtpdump.
type record struct {
	linkType int
	frame    []byte
	// rawRTP marks a record that already is one RTP packet (rtpdump), so it
	// skips the link/IP/UDP layers.
	rawRTP bool
	// wall is the capture's own timestamp in microseconds, 0 when the format
	// carries none (rtpdump, rtsp dump). It feeds the media-vs-wall rate check.
	wall    int64
	hasWall bool
}

// parsePCAP reads the classic pcap layout: a 24-byte global header followed by
// records of (seconds, fraction, captured length, original length, bytes).
func parsePCAP(data []byte, info *Info) ([]record, error) {
	if len(data) < 24 {
		return nil, fmt.Errorf("%w: pcap header incomplete", ErrMalformed)
	}
	var order binary.ByteOrder
	var nsec bool // the 0xa1b23c4d magic stores nanoseconds, not microseconds
	switch {
	case equal4(data, 0xD4, 0xC3, 0xB2, 0xA1):
		order = binary.LittleEndian
	case equal4(data, 0x4D, 0x3C, 0xB2, 0xA1):
		order, nsec = binary.LittleEndian, true
	case equal4(data, 0xA1, 0xB2, 0xC3, 0xD4):
		order = binary.BigEndian
	case equal4(data, 0xA1, 0xB2, 0x3C, 0x4D):
		order, nsec = binary.BigEndian, true
	default:
		return nil, ErrNotCapture
	}
	linkType := int(order.Uint32(data[20:24]) & 0x0FFFFFFF)

	var records []record
	off := 24
	for {
		if off == len(data) {
			break
		}
		if off+16 > len(data) {
			info.Problems = append(info.Problems, Problem{
				Level: LevelWarn, Code: CodeTruncated, Args: []any{len(data) - off},
			})
			break
		}
		incl := int(order.Uint32(data[off+8 : off+12]))
		orig := int(order.Uint32(data[off+12 : off+16]))
		if incl < 0 || incl > 1<<24 || orig < incl {
			info.Problems = append(info.Problems, Problem{
				Level: LevelWarn, Code: CodeTruncated, Args: []any{incl},
			})
			break
		}
		if off+16+incl > len(data) {
			info.Problems = append(info.Problems, Problem{
				Level: LevelWarn, Code: CodeTruncated, Args: []any{len(data) - off - 16},
			})
			break
		}
		sec := order.Uint32(data[off : off+4])
		frac := order.Uint32(data[off+4 : off+8])
		wall := int64(sec) * 1_000_000
		if nsec {
			wall += int64(frac) / 1000
		} else {
			wall += int64(frac)
		}
		records = append(records, record{linkType: linkType, frame: data[off+16 : off+16+incl], wall: wall, hasWall: true})
		off += 16 + incl
	}
	return records, nil
}

// parsePCAPNG reads the block layout of pcapng. Interfaces live in their own
// blocks, so each packet carries the interface it was captured on; a capture
// with several interfaces therefore still resolves each packet's link layer.
func parsePCAPNG(data []byte, info *Info) ([]record, error) {
	var order binary.ByteOrder = binary.LittleEndian
	type iface struct {
		linkType int
		tsUnits  uint64 // timestamp units per second; 0 means the 1e6 (microsecond) default
	}
	var ifaces []iface

	var records []record
	off := 0
	for off+12 <= len(data) {
		rawType := binary.LittleEndian.Uint32(data[off : off+4])
		if rawType == 0x0A0D0D0A {
			// Section Header Block: the byte-order magic after it decides the
			// endianness of every following block in the section.
			if off+12 > len(data) {
				break
			}
			switch binary.LittleEndian.Uint32(data[off+8 : off+12]) {
			case 0x1A2B3C4D:
				order = binary.LittleEndian
			case 0x4D3C2B1A:
				order = binary.BigEndian
			default:
				return nil, fmt.Errorf("%w: invalid pcapng byte-order magic", ErrMalformed)
			}
			ifaces = nil
		}
		blockType := order.Uint32(data[off : off+4])
		blockLen := int(order.Uint32(data[off+4 : off+8]))
		if blockLen < 12 || blockLen%4 != 0 || off+blockLen > len(data) {
			info.Problems = append(info.Problems, Problem{
				Level: LevelWarn, Code: CodeTruncated, Args: []any{len(data) - off},
			})
			break
		}
		body := data[off+8 : off+blockLen-4]
		switch blockType {
		case 1: // Interface Description Block
			if len(body) >= 2 {
				it := iface{linkType: int(order.Uint16(body[0:2]))}
				it.tsUnits = parseTsresol(order, body)
				ifaces = append(ifaces, it)
			}
		case 6: // Enhanced Packet Block
			if len(body) < 20 {
				break
			}
			id := int(order.Uint32(body[0:4]))
			capLen := int(order.Uint32(body[12:16]))
			if capLen < 0 || 20+capLen > len(body) {
				info.Problems = append(info.Problems, Problem{
					Level: LevelWarn, Code: CodeTruncated, Args: []any{capLen},
				})
				break
			}
			link, units := 0, uint64(0)
			if id >= 0 && id < len(ifaces) {
				link, units = ifaces[id].linkType, ifaces[id].tsUnits
			}
			wall, hasWall := pcapngWall(order.Uint32(body[4:8]), order.Uint32(body[8:12]), units)
			records = append(records, record{linkType: link, frame: body[20 : 20+capLen], wall: wall, hasWall: hasWall})
		case 2: // obsolete Packet Block
			if len(body) < 20 {
				break
			}
			id := int(order.Uint16(body[0:2]))
			capLen := int(order.Uint32(body[12:16]))
			if capLen < 0 || 20+capLen > len(body) {
				break
			}
			link, units := 0, uint64(0)
			if id >= 0 && id < len(ifaces) {
				link, units = ifaces[id].linkType, ifaces[id].tsUnits
			}
			wall, hasWall := pcapngWall(order.Uint32(body[4:8]), order.Uint32(body[8:12]), units)
			records = append(records, record{linkType: link, frame: body[20 : 20+capLen], wall: wall, hasWall: hasWall})
		case 3: // Simple Packet Block
			if len(body) < 4 {
				break
			}
			origLen := int(order.Uint32(body[0:4]))
			capLen := len(body) - 4
			if origLen > 0 && origLen < capLen {
				capLen = origLen
			}
			link := 0
			if len(ifaces) > 0 {
				link = ifaces[0].linkType
			}
			records = append(records, record{linkType: link, frame: body[4 : 4+capLen]})
		}
		off += blockLen
	}
	if off < len(data) {
		info.Problems = append(info.Problems, Problem{
			Level: LevelWarn, Code: CodeTruncated, Args: []any{len(data) - off},
		})
	}
	return records, nil
}

// linkPayload strips the capture's link layer and returns the network packet,
// or nil when the frame holds no IP packet this package reads.
func linkPayload(linkType int, frame []byte) []byte {
	switch linkType {
	case 1: // Ethernet
		if len(frame) < 14 {
			return nil
		}
		etherType := binary.BigEndian.Uint16(frame[12:14])
		off := 14
		for etherType == 0x8100 || etherType == 0x88A8 || etherType == 0x9100 {
			if len(frame) < off+4 {
				return nil
			}
			etherType = binary.BigEndian.Uint16(frame[off+2 : off+4])
			off += 4
		}
		if etherType == 0x0800 || etherType == 0x86DD {
			return frame[off:]
		}
		return nil
	case 101, 12, 14, 228, 229: // raw IP / IPv4 / IPv6
		return frame
	case 113: // Linux cooked capture (SLL)
		if len(frame) < 16 {
			return nil
		}
		proto := binary.BigEndian.Uint16(frame[14:16])
		if proto == 0x0800 || proto == 0x86DD {
			return frame[16:]
		}
		return nil
	case 276: // Linux cooked capture v2 (SLL2)
		if len(frame) < 20 {
			return nil
		}
		proto := binary.BigEndian.Uint16(frame[0:2])
		if proto == 0x0800 || proto == 0x86DD {
			return frame[20:]
		}
		return nil
	case 0, 108: // BSD null/loopback: a 4-byte address family precedes the IP header
		if len(frame) < 4 {
			return nil
		}
		return frame[4:]
	}
	return nil
}

// l4Packet is one IP packet's transport payload.
type l4Packet struct {
	proto     uint8
	src, dst  []byte
	payload   []byte
	truncated bool
}

// decodeIP reads an IPv4 or IPv6 packet. Non-first fragments are refused: their
// UDP/TCP header lives in the first fragment, which this package does not join.
func decodeIP(l3 []byte) (l4Packet, bool) {
	if len(l3) < 1 {
		return l4Packet{}, false
	}
	switch l3[0] >> 4 {
	case 4:
		if len(l3) < 20 {
			return l4Packet{}, false
		}
		ihl := int(l3[0]&0x0F) * 4
		if ihl < 20 || len(l3) < ihl {
			return l4Packet{}, false
		}
		if binary.BigEndian.Uint16(l3[6:8])&0x1FFF != 0 {
			return l4Packet{}, false
		}
		total := int(binary.BigEndian.Uint16(l3[2:4]))
		p := l4Packet{proto: l3[9], src: l3[12:16], dst: l3[16:20]}
		if total >= ihl && total <= len(l3) {
			p.payload = l3[ihl:total]
		} else {
			p.payload = l3[ihl:]
			p.truncated = total > len(l3)
		}
		return p, true
	case 6:
		if len(l3) < 40 {
			return l4Packet{}, false
		}
		next := l3[6]
		rest := l3[40:]
		// Walk the extension headers a camera's stack may insert before the
		// transport header. Eight hops is far more than real traffic carries.
		for hops := 0; hops < 8; hops++ {
			switch next {
			case 0, 43, 60:
				if len(rest) < 8 {
					return l4Packet{}, false
				}
				// An extension header's length counts 8-byte units including the
				// 8 bytes already read; a corrupt length must stop the walk
				// instead of slicing past the packet.
				ext := (int(rest[1]) + 1) * 8
				if ext > len(rest) {
					return l4Packet{}, false
				}
				next, rest = rest[0], rest[ext:]
			case 44:
				if len(rest) < 8 {
					return l4Packet{}, false
				}
				next, rest = rest[0], rest[8:]
			default:
				return l4Packet{proto: next, src: l3[8:24], dst: l3[24:40], payload: rest}, true
			}
		}
		return l4Packet{}, false
	}
	return l4Packet{}, false
}

func equal4(b []byte, a, c, d, e byte) bool {
	return len(b) >= 4 && b[0] == a && b[1] == c && b[2] == d && b[3] == e
}

// parseTsresol reads an Interface Description Block's if_tsresol option (code 9),
// which names the units of that interface's packet timestamps. It returns 0 when
// the option is absent, meaning pcapng's default of one microsecond.
func parseTsresol(order binary.ByteOrder, body []byte) uint64 {
	off := 8 // options follow linktype(2) + reserved(2) + snaplen(4)
	for off+4 <= len(body) {
		code := order.Uint16(body[off : off+2])
		l := int(order.Uint16(body[off+2 : off+4]))
		off += 4
		if code == 0 || off+l > len(body) { // opt_endofopt or a malformed option
			break
		}
		if code == 9 && l >= 1 {
			v := body[off]
			if v&0x80 != 0 { // the high bit means a negative power of two
				return uint64(1) << (v & 0x7F)
			}
			u := uint64(1)
			for k := byte(0); k < v && k < 19; k++ {
				u *= 10
			}
			return u
		}
		off += (l + 3) &^ 3 // option values are padded to 4 bytes
	}
	return 0
}

// pcapngWall converts a pcapng packet timestamp (high, low halves) into
// microseconds, given the interface's units per second. A zero timestamp is
// reported as unknown so a capture without per-packet times skips the rate check.
func pcapngWall(high, low uint32, unitsPerSec uint64) (int64, bool) {
	ts := uint64(high)<<32 | uint64(low)
	if ts == 0 {
		return 0, false
	}
	if unitsPerSec == 0 {
		unitsPerSec = 1_000_000
	}
	// Split the timestamp into whole seconds and a sub-second remainder so the
	// microsecond conversion neither overflows uint64 nor loses precision when
	// unitsPerSec is not a multiple of 1e6 (e.g. a binary tsresol of 2^30).
	q, r := ts/unitsPerSec, ts%unitsPerSec
	hi, lo := bits.Mul64(r, 1_000_000)
	frac, _ := bits.Div64(hi, lo, unitsPerSec)
	if q > math.MaxInt64/1_000_000 {
		return math.MaxInt64, true
	}
	us := q*1_000_000 + frac
	if us > math.MaxInt64 {
		return math.MaxInt64, true
	}
	return int64(us), true
}
