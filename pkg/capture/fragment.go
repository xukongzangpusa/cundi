// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import "encoding/binary"

// A GB28181 device on an Ethernet network often sends 1356-byte UDP RTP
// packets as two IP fragments (the payload exceeds the 1500-byte MTU once IP
// and UDP headers are added). Reading only the first fragment truncates every
// RTP payload, so the decoder sees a stream with a chunk missing from each
// packet and paints blocks. Non-fragmented captures (TCP, small UDP) never hit
// this path.
//
// ipFragments joins IPv4 fragments by their (src, dst, protocol, id) tuple and
// emits the complete IP datagram once the pieces cover the declared length.
type ipFragments struct {
	pending map[fragKey]*fragBuf
	// keys keeps the insertion order of pending datagrams for eviction. Each
	// entry remembers the buffer generation it belongs to: a later first
	// fragment with the same ID replaces the buffer, and the stale entry must
	// not delete the replacement when it reaches the front.
	keys []fragKeyEntry
}

type fragKeyEntry struct {
	key   fragKey
	order int
}

type fragKey struct {
	src, dst [4]byte
	proto    uint8
	id       uint16
}

type fragBuf struct {
	header   []byte // IPv4 header of the first fragment
	total    int    // expected IP payload length, known once the last fragment arrives
	pieces   map[int][]byte
	haveLast bool
	order    int
	wall     int64
	hasWall  bool
}

// maxPendingFragments bounds the memory held for datagrams whose fragments
// never complete (a capture that starts mid-datagram, say).
const maxPendingFragments = 64

// feed accepts one IPv4 packet. Non-fragments pass through untouched. A
// fragment returns the reassembled IP packet (carrying the first fragment's
// capture position and wall time) once complete, or nil until then.
func (f *ipFragments) feed(l3 []byte, order int, wall int64, hasWall bool) ([]byte, int, int64, bool) {
	if len(l3) < 20 || l3[0]>>4 != 4 {
		return l3, order, wall, hasWall
	}
	flagsFrag := binary.BigEndian.Uint16(l3[6:8])
	more := flagsFrag&0x2000 != 0
	offset := int(flagsFrag&0x1FFF) * 8
	if !more && offset == 0 {
		return l3, order, wall, hasWall
	}
	ihl := int(l3[0]&0x0F) * 4
	if ihl < 20 || len(l3) < ihl {
		return nil, 0, 0, false
	}
	total := int(binary.BigEndian.Uint16(l3[2:4]))
	if total < ihl {
		return nil, 0, 0, false
	}
	data := l3[ihl:]
	if want := total - ihl; want < len(data) {
		data = data[:want]
	}

	key := fragKey{id: binary.BigEndian.Uint16(l3[4:6]), proto: l3[9]}
	copy(key.src[:], l3[12:16])
	copy(key.dst[:], l3[16:20])
	if f.pending == nil {
		f.pending = make(map[fragKey]*fragBuf)
	}
	b := f.pending[key]
	if offset == 0 {
		// A fresh first fragment supersedes any stale datagram with the same ID.
		b = &fragBuf{
			header:  append([]byte(nil), l3[:ihl]...),
			pieces:  make(map[int][]byte),
			order:   order,
			wall:    wall,
			hasWall: hasWall,
		}
		f.pending[key] = b
		f.keys = append(f.keys, fragKeyEntry{key: key, order: order})
		if len(f.keys) > maxPendingFragments {
			stale := f.keys[0]
			f.keys = f.keys[1:]
			if cur := f.pending[stale.key]; cur != nil && cur.order == stale.order {
				delete(f.pending, stale.key)
			}
		}
	} else if b == nil {
		return nil, 0, 0, false
	}

	b.pieces[offset] = data
	if !more {
		b.haveLast = true
		b.total = offset + len(data)
	}
	if !b.haveLast || b.total <= 0 {
		return nil, 0, 0, false
	}

	// Walk the pieces from zero; any missing offset means the capture dropped a
	// fragment and this datagram cannot be reconstructed.
	joined := make([]byte, 0, b.total)
	for at := 0; at < b.total; {
		part, ok := b.pieces[at]
		if !ok || len(part) == 0 {
			return nil, 0, 0, false
		}
		joined = append(joined, part...)
		at += len(part)
	}
	delete(f.pending, key)
	// Fix the total-length field in the rebuilt header: the first fragment
	// carried only its own length, while decodeIP slices to the header's total.
	binary.BigEndian.PutUint16(b.header[2:4], uint16(len(b.header)+len(joined)))
	out := append(b.header, joined...)
	return out, b.order, b.wall, b.hasWall
}
