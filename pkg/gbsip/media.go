// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gbsip

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/xukongzangpusa/cundi/pkg/crash"
)

// mediaIdle is how long the media socket may stay silent before the session
// reports the stream as ended. A live device sends a packet many times a second,
// so ten silent seconds mean it stopped or the path broke.
const mediaIdle = 10 * time.Second

// pumpUDP reads RTP datagrams until Close, the device's BYE or an idle timeout.
func (s *Session) pumpUDP(conn *net.UDPConn) {
	defer crash.Recover("gbsip.pumpUDP")
	defer conn.Close()
	defer s.finish(nil)

	buf := make([]byte, 65536)
	dep := depacketizer{}
	for {
		if s.isClosed() {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(mediaIdle))
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			if s.isClosed() {
				return
			}
			s.finish(fmt.Errorf("%w: media receive interrupted: %v", ErrMedia, err))
			return
		}
		pkt, ok := splitRTP(buf[:n])
		if !ok {
			continue
		}
		if !dep.push(pkt, s.pw) {
			return
		}
	}
}

// pumpTCP waits for the device's connection (passive mode) and reads the RFC 4571
// framed RTP packets it sends.
func (s *Session) pumpTCP(ln *net.TCPListener, timeout time.Duration) {
	defer crash.Recover("gbsip.pumpTCP")
	defer ln.Close()
	defer s.finish(nil)

	_ = ln.SetDeadline(time.Now().Add(timeout))
	conn, err := ln.AcceptTCP()
	if err != nil {
		if s.isClosed() {
			return
		}
		s.finish(fmt.Errorf("%w: device did not connect to media port: %v", ErrMedia, err))
		return
	}
	defer conn.Close()

	br := bufio.NewReaderSize(conn, 64<<10)
	dep := depacketizer{}
	lenBuf := make([]byte, 2)
	for {
		if s.isClosed() {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(mediaIdle))
		if _, err := io.ReadFull(br, lenBuf); err != nil {
			if s.isClosed() {
				return
			}
			s.finish(fmt.Errorf("%w: media receive interrupted: %v", ErrMedia, err))
			return
		}
		size := int(binary.BigEndian.Uint16(lenBuf))
		if size < 12 || size > 65535 {
			s.finish(fmt.Errorf("%w: invalid TCP media frame length: %d", ErrMedia, size))
			return
		}
		packet := make([]byte, size)
		if _, err := io.ReadFull(br, packet); err != nil {
			if s.isClosed() {
				return
			}
			s.finish(fmt.Errorf("%w: media receive interrupted: %v", ErrMedia, err))
			return
		}
		pkt, ok := splitRTP(packet)
		if !ok {
			continue
		}
		if !dep.push(pkt, s.pw) {
			return
		}
	}
}

// rtpPacket is what the depacketizer needs from one RTP datagram.
type rtpPacket struct {
	ssrc    uint32
	seq     uint16
	payload []byte
}

// splitRTP strips the RTP header, refusing RTCP (payload types 72-76 share the
// port) and anything that is not version 2.
func splitRTP(b []byte) (rtpPacket, bool) {
	if len(b) < 12 || b[0]>>6 != 2 {
		return rtpPacket{}, false
	}
	pt := b[1] & 0x7F
	if pt >= 72 && pt <= 76 {
		return rtpPacket{}, false
	}
	header := 12 + 4*int(b[0]&0x0F)
	if b[0]&0x10 != 0 { // header extension
		if len(b) < header+4 {
			return rtpPacket{}, false
		}
		header += 4 + 4*int(binary.BigEndian.Uint16(b[header+2:header+4]))
	}
	if header > len(b) {
		return rtpPacket{}, false
	}
	end := len(b)
	if b[0]&0x20 != 0 { // padding
		pad := int(b[end-1])
		if pad == 0 || end-pad < header {
			return rtpPacket{}, false
		}
		end -= pad
	}
	return rtpPacket{
		ssrc:    binary.BigEndian.Uint32(b[8:12]),
		seq:     binary.BigEndian.Uint16(b[2:4]),
		payload: b[header:end],
	}, true
}

// keyWait is how long the start waits for a parameter set and a key frame before
// it plays whatever arrived. A live device normally sends both within a GOP; a
// source that never does must not leave the window black.
const keyWait = 6 * time.Second

// keyBufLimit caps the held bytes for the same reason: a stream that never sends
// SPS/PPS falls back to its first pack instead of growing without bound.
const keyBufLimit = 8 << 20

// reorderSettle is how long the first packets are held before the reader picks
// its starting sequence number: a stream joined mid-flight usually begins with a
// few packets out of order, and starting on the lowest one held avoids waiting
// out a gap that was never a loss.
const reorderSettle = 120 * time.Millisecond

// reorderLate is how long a missing sequence number is waited for before the
// packets behind it play. Only a real hole pays this wait: consecutive packets
// drain as they arrive, so the window costs nothing on a clean path and buys
// tolerance on a reordering one. 250ms covers a WAN path's jitter; the packet
// count it spans follows the bitrate, from about ten on a 0.3 Mbit camera to
// over a hundred on a 4 Mbit one.
const reorderLate = 250 * time.Millisecond

// reorderWindow caps the held packets, so a sequence number that never arrives
// cannot grow the buffer without bound.
const reorderWindow = 512

// heldPacket is one payload waiting for the sequence numbers before it.
type heldPacket struct {
	payload []byte
	at      time.Time
}

// depacketizer turns RTP payloads into the PS byte stream FFmpeg demuxes: it
// keeps one SSRC, plays payloads in sequence order, and starts at the pack header
// that carries SPS/PPS and the key frame they describe. A stream joined mid-GOP
// begins with P frames whose reference frame the decoder never saw, and that
// plays as a broken picture until the next key frame, so the start is held back
// until a complete parameter set arrives.
type depacketizer struct {
	ssrc     uint32
	haveSSRC bool
	started  bool

	openedAt time.Time
	ready    bool
	next     uint16
	buf      map[uint16]heldPacket
	gapAt    time.Time
	// resync is set when a gap was skipped: the bytes after a loss start in the
	// middle of a PES, and their length fields no longer describe what arrived.
	// Writing them as they are leaves the demuxer reading the wrong lengths and
	// smears the picture until the next pack, so the stream restarts at the next
	// pack header instead. tailHold carries the bytes that may begin one.
	resync   bool
	tailHold []byte
	// lost counts the gaps given up on, so a caller can say the network dropped
	// packets instead of leaving a broken picture unexplained.
	lost int

	pending   []byte
	firstAt   time.Time
	scanFrom  int
	videoSeen bool
	inVideo   bool
	spsAt     int
	ppsAt     int
	idrAt     int
	haveSPS   bool
	havePPS   bool
	haveIDR   bool
}

// push takes one RTP packet and answers false when the writer is gone.
func (d *depacketizer) push(pkt rtpPacket, w io.Writer) bool {
	if !d.haveSSRC {
		d.ssrc, d.haveSSRC = pkt.ssrc, true
	}
	// A device may interleave another channel on the same socket; only the SSRC
	// its SDP announced belongs to this session.
	if pkt.ssrc != d.ssrc {
		return true
	}
	return d.offer(pkt.seq, pkt.payload, w)
}

// offer files a payload by sequence number and plays everything that is now in
// order.
func (d *depacketizer) offer(seq uint16, payload []byte, w io.Writer) bool {
	now := time.Now()
	if d.buf == nil {
		d.buf = make(map[uint16]heldPacket, 32)
	}
	if !d.ready {
		if _, dup := d.buf[seq]; !dup {
			d.buf[seq] = heldPacket{payload: append([]byte(nil), payload...), at: now}
		}
		if d.openedAt.IsZero() {
			d.openedAt = now
		}
		// Wait for enough of the start to see the real first sequence number, but
		// not long enough to delay a stream that is already flowing.
		if len(d.buf) < 4 && now.Sub(d.openedAt) < reorderSettle {
			return true
		}
		d.ready, d.next = true, d.minSeq()
		return d.drain(w, now)
	}
	if _, dup := d.buf[seq]; dup {
		return true
	}
	if int16(seq-d.next) < 0 {
		// Behind the reader: a late copy of a packet already played.
		return true
	}
	if len(d.buf) >= reorderWindow {
		d.skipGap()
	}
	d.buf[seq] = heldPacket{payload: append([]byte(nil), payload...), at: now}
	return d.drain(w, now)
}

// drain plays the held payloads in sequence order until a hole or the writer
// stops accepting bytes.
func (d *depacketizer) drain(w io.Writer, now time.Time) bool {
	for {
		if item, ok := d.buf[d.next]; ok {
			delete(d.buf, d.next)
			d.next++
			d.gapAt = time.Time{}
			if !d.feed(item.payload, w) {
				return false
			}
			continue
		}
		if len(d.buf) == 0 {
			d.gapAt = time.Time{}
			return true
		}
		if d.gapAt.IsZero() {
			d.gapAt = now
			return true
		}
		// The packets behind a hole are worth more than the wait once it lasts
		// longer than a reorder, or the window is full.
		if now.Sub(d.gapAt) < reorderLate && len(d.buf) < reorderWindow {
			return true
		}
		d.skipGap()
	}
}

// skipGap gives up on the missing sequence number and resumes at the lowest one
// held.
func (d *depacketizer) skipGap() {
	if len(d.buf) == 0 {
		return
	}
	d.next = d.minSeq()
	d.gapAt = time.Time{}
	d.resync, d.tailHold = true, nil
	d.lost++
}

// minSeq is the earliest sequence number held. Differences are read as int16, so
// the wrap from 65535 to 0 orders correctly.
func (d *depacketizer) minSeq() uint16 {
	var min uint16
	first := true
	for seq := range d.buf {
		if first || int16(seq-min) < 0 {
			min, first = seq, false
		}
	}
	return min
}

// feed plays one payload in order, holding the start back until a parameter set
// and its key frame both arrived.
func (d *depacketizer) feed(payload []byte, w io.Writer) bool {
	if d.started {
		if d.resync {
			return d.resyncWrite(payload, w)
		}
		_, err := w.Write(payload)
		return err == nil
	}
	if d.firstAt.IsZero() {
		d.firstAt = time.Now()
	}
	d.pending = append(d.pending, payload...)
	d.scan()

	// A complete parameter set followed by its key frame is the earliest point
	// the decoder can show a correct picture.
	if d.haveSPS && d.havePPS && d.haveIDR && d.ppsAt > d.spsAt && d.idrAt > d.ppsAt {
		return d.start(w, d.packStartBefore(d.spsAt))
	}
	// Audio-only sources have no parameter sets to wait for.
	if !d.videoSeen && time.Since(d.firstAt) > time.Second {
		if at := bytesIndex(d.pending, psPackStart); at >= 0 {
			return d.start(w, at)
		}
	}
	if len(d.pending) >= keyBufLimit || time.Since(d.firstAt) >= keyWait {
		if at := bytesIndex(d.pending, psPackStart); at >= 0 {
			return d.start(w, at)
		}
		// No pack header yet: keep the tail, so a boundary split across payloads
		// is still found once one arrives.
		if len(d.pending) > 3 {
			d.pending = append([]byte(nil), d.pending[len(d.pending)-3:]...)
		}
		d.scanFrom = 0
		d.haveSPS, d.havePPS, d.haveIDR = false, false, false
	}
	return true
}

// resyncWrite restarts the stream at the next pack header after a loss, so the
// demuxer never reads a PES whose bytes are not the ones its length promised.
// Bytes are held until one arrives, which is at most one pack.
func (d *depacketizer) resyncWrite(payload []byte, w io.Writer) bool {
	joined := payload
	if len(d.tailHold) > 0 {
		joined = append(append([]byte(nil), d.tailHold...), payload...)
	}
	at := bytesIndex(joined, psPackStart)
	if at < 0 {
		keep := 3
		if len(joined) < keep {
			keep = len(joined)
		}
		d.tailHold = append([]byte(nil), joined[len(joined)-keep:]...)
		return true
	}
	d.resync, d.tailHold = false, nil
	_, err := w.Write(joined[at:])
	return err == nil
}

// start flushes the held bytes from a pack boundary and switches to streaming.
func (d *depacketizer) start(w io.Writer, from int) bool {
	if from < 0 || from > len(d.pending) {
		from = 0
	}
	buf := d.pending[from:]
	d.pending = nil
	d.started = true
	_, err := w.Write(buf)
	return err == nil
}

// scan reads the newly appended bytes for PS headers and H.264 parameter sets,
// keeping the offsets the start decision needs. The stream id tells a PES header
// from a NAL unit, so bytes inside audio cannot pass for SPS.
func (d *depacketizer) scan() {
	b := d.pending
	from := d.scanFrom - 3
	if from < 0 {
		from = 0
	}
	for i := from; i+4 <= len(b); i++ {
		if b[i] != 0 || b[i+1] != 0 || b[i+2] != 1 {
			continue
		}
		id := b[i+3]
		switch {
		case id >= 0xE0 && id <= 0xEF:
			d.videoSeen, d.inVideo = true, true
		case (id >= 0xC0 && id <= 0xDF) || id == 0xBA || id == 0xBB || id == 0xBC || id == 0xBD:
			d.inVideo = false
		case d.inVideo:
			switch id & 0x1F {
			case 7:
				d.haveSPS, d.spsAt = true, i
				// A new SPS begins a new parameter set; the PPS and IDR seen
				// before it describe an older one.
				d.havePPS, d.haveIDR = false, false
			case 8:
				if d.haveSPS {
					d.havePPS, d.ppsAt = true, i
				}
			case 5:
				if d.haveSPS && d.havePPS {
					d.haveIDR, d.idrAt = true, i
				}
			}
		}
	}
	d.scanFrom = len(b)
}

// packStartBefore finds the MPEG-PS pack header at or before at, so the flushed
// stream begins on a pack boundary rather than inside the PES that carries the
// parameter set.
func (d *depacketizer) packStartBefore(at int) int {
	b := d.pending
	if at > len(b) {
		at = len(b)
	}
	for i := at - 4; i >= 0; i-- {
		if b[i] == 0 && b[i+1] == 0 && b[i+2] == 1 && b[i+3] == 0xBA {
			return i
		}
	}
	return 0
}

// bytesIndex is bytes.Index without importing bytes twice in the package.
func bytesIndex(b, sub []byte) int {
	if len(sub) == 0 {
		return 0
	}
	for i := 0; i+len(sub) <= len(b); i++ {
		match := true
		for j := range sub {
			if b[i+j] != sub[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}
