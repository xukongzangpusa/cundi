// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// record is one captured frame, or one raw RTP packet from an rtpdump.
type record struct {
	linkType int
	frame    []byte
	// rawRTP marks a record that already is one RTP packet (rtpdump), so it
	// skips the link/IP/UDP layers.
	rawRTP bool
}

// parsePCAP reads the classic pcap layout: a 24-byte global header followed by
// records of (seconds, fraction, captured length, original length, bytes).
func parsePCAP(data []byte, info *Info) ([]record, error) {
	if len(data) < 24 {
		return nil, errors.New("capture: pcap 文件头不完整")
	}
	var order binary.ByteOrder
	switch {
	case equal4(data, 0xD4, 0xC3, 0xB2, 0xA1), equal4(data, 0x4D, 0x3C, 0xB2, 0xA1):
		order = binary.LittleEndian
	case equal4(data, 0xA1, 0xB2, 0xC3, 0xD4), equal4(data, 0xA1, 0xB2, 0x3C, 0x4D):
		order = binary.BigEndian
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
		records = append(records, record{linkType: linkType, frame: data[off+16 : off+16+incl]})
		off += 16 + incl
	}
	return records, nil
}

// parsePCAPNG reads the block layout of pcapng. Interfaces live in their own
// blocks, so each packet carries the interface it was captured on; a capture
// with several interfaces therefore still resolves each packet's link layer.
func parsePCAPNG(data []byte, info *Info) ([]record, error) {
	var order binary.ByteOrder = binary.LittleEndian
	type iface struct{ linkType int }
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
				return nil, fmt.Errorf("capture: pcapng 字节序标记无效")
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
				ifaces = append(ifaces, iface{linkType: int(order.Uint16(body[0:2]))})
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
			link := 0
			if id >= 0 && id < len(ifaces) {
				link = ifaces[id].linkType
			}
			records = append(records, record{linkType: link, frame: body[20 : 20+capLen]})
		case 2: // obsolete Packet Block
			if len(body) < 20 {
				break
			}
			id := int(order.Uint16(body[0:2]))
			capLen := int(order.Uint32(body[12:16]))
			if capLen < 0 || 20+capLen > len(body) {
				break
			}
			link := 0
			if id >= 0 && id < len(ifaces) {
				link = ifaces[id].linkType
			}
			records = append(records, record{linkType: link, frame: body[20 : 20+capLen]})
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
