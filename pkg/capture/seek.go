// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"bytes"
	"time"
)

// seekRewindFrames bounds how far back the start may be pulled to reach a pack
// header. Parameter sets (VPS/SPS/PPS) are cached at open time and prepended
// to the key frame at seek, so no long rewind is needed.
const seekRewindFrames = 32

// startCode is the 3-byte start prefix of every PS and NAL header.
var startCode = []byte{0, 0, 1}

// keyFrame reports whether a PS payload carries a random access point: an
// H.264 IDR, an H.265 IRAP picture, or an MPEG-2 sequence header. It scans the
// whole payload because the key picture follows the pack and PES headers.
func keyFrame(p []byte) bool {
	for off := 0; off < len(p); {
		k := bytes.Index(p[off:], startCode)
		if k < 0 {
			return false
		}
		k += off
		if k+3 >= len(p) {
			return false
		}
		b := p[k+3]
		if b == 0xb3 || b == 0xb8 {
			// MPEG-2 sequence header / GOP header: the only restart points that
			// codec has, and the one case where the top bit is set on purpose.
			return true
		}
		if b&0x80 != 0 {
			// forbidden_zero_bit: not a NAL header at all.
			off = k + 3
			continue
		}
		if b&0x1f == 5 {
			// H.264 IDR slice.
			return true
		}
		if t := (b >> 1) & 0x3f; t >= 16 && t <= 21 {
			// H.265 BLA_W_LP .. CRA_NUT: every one may start decoding.
			return true
		}
		off = k + 3
	}
	return false
}

// paramSetNAL reports whether a bare H.264/H.265 NAL unit is a parameter set or
// SEI that a decoder needs before it can open a key frame: VPS/SPS/PPS/SEI for
// H.265, SPS/PPS/SEI for H.264. The NAL header starts right after the Annex-B
// start code.
func paramSetNAL(p []byte, format string) bool {
	off := 0
	switch {
	case bytes.HasPrefix(p, []byte{0, 0, 0, 1}):
		off = 4
	case bytes.HasPrefix(p, []byte{0, 0, 1}):
		off = 3
	default:
		return false
	}
	if off >= len(p) {
		return false
	}
	b := p[off]
	if b&0x80 != 0 {
		return false
	}
	if format == "h264" {
		switch b & 0x1f {
		case 6, 7, 8: // SEI, SPS, PPS
			return true
		}
		return false
	}
	switch (b >> 1) & 0x3f {
	case 32, 33, 34, 39, 40: // VPS, SPS, PPS, SEI prefix/suffix
		return true
	}
	return false
}

// payloadOf is the bytes this frame will actually hand to the demuxer.
func payloadOf(f frame) []byte {
	if f.skip < 0 || f.skip >= len(f.payload) {
		return nil
	}
	return f.payload[f.skip:]
}

// seekTo moves the stream's start to the key frame nearest before at and pays
// the demuxer whatever headers it needs to lock on. It runs once, before any
// read, so the stream is not locked.
//
// Bare RTP-video captures (hevc/h264) use the capture's wall clock: some
// GB28181 devices clock G.711 audio and H.265 video off the same SSRC with
// incompatible RTP timestamp steps, so seeking by RTP ts lands in the wrong
// place or not at all. MPEG-PS captures keep the 90 kHz clock, which is what
// their PES timestamps use.
func (s *Stream) seekTo(at time.Duration) {
	frames := s.frames
	if len(frames) < 2 {
		return
	}

	baseWall := frames[0].wall
	baseTS := frames[0].ts
	frameNS := func(f frame) int64 {
		if s.useWall && f.hasWall {
			return (f.wall - baseWall) * int64(time.Microsecond)
		}
		return int64(f.ts-baseTS) * int64(time.Second) / 90000
	}
	targetNS := int64(at)

	// The last frame at or before the target.
	idx := 0
	for i, f := range frames {
		if frameNS(f) <= targetNS {
			idx = i
			continue
		}
		break
	}

	key := -1
	for i := idx; i >= 0; i-- {
		if keyFrame(payloadOf(frames[i])) {
			key = i
			break
		}
	}
	if key < 0 {
		// Nothing to land on: the recording holds no key frame, so playing it
		// from the beginning is the only honest answer.
		return
	}

	start := key
	if s.format == "mpeg" {
		// Prepend cached parameter sets (VPS/SPS/PPS) to the key frame so
		// the decoder can initialise without rewinding to the GOP head.
		if len(s.paramSets) > 0 {
			kfPayload := payloadOf(frames[key])
			if kfPayload != nil {
				combined := make([]byte, 0, len(s.paramSets)+len(kfPayload))
				combined = append(combined, s.paramSets...)
				combined = append(combined, kfPayload...)
				frames[key].payload = combined
				frames[key].skip = 0
			}
		}
		// Still rewind to the pack header for a clean PS boundary.
		for i, steps := key, 0; i >= 0 && steps < seekRewindFrames; i, steps = i-1, steps+1 {
			if bytes.HasPrefix(payloadOf(frames[i]), psPackStart) {
				start = i
				break
			}
		}
	} else {
		// A bare Annex-B stream has no PS pack headers; the decoder needs the
		// VPS/SPS/PPS that immediately precede the IDR to initialize.
		for i, steps := key-1, 0; i >= 0 && steps < 8; i, steps = i-1, steps+1 {
			if paramSetNAL(payloadOf(frames[i]), s.format) {
				start = i
			} else {
				break
			}
		}
	}

	s.frames = frames[start:]
	s.next, s.cur = 0, nil
	if s.useWall && frames[start].hasWall {
		s.start = time.Duration(frames[start].wall-baseWall) * time.Microsecond
	} else {
		s.start = time.Duration(int64(frames[start].ts-baseTS) * int64(time.Second) / 90000)
	}
}
