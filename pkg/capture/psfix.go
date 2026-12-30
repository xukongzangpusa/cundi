// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"bytes"
)

// fixPSOrder scans a PS byte stream and, when the first GOP is broken (video
// slices appear before VPS/SPS/PPS parameter sets), truncates the stream to
// start at the pack header preceding the first parameter set. A GOP that
// begins with slices and no parameter sets cannot be decoded: FFmpeg's HEVC
// decoder needs VPS→SPS→PPS before the first slice it processes.
//
// Some GB28181 senders (EasyGBS among them) emit a first GOP whose parameter
// sets are missing or arrive after the IDR slice, while every later GOP is
// well-formed. Handing that stream to FFmpeg yields "PPS id out of range" and a
// picture that never appears. Dropping the broken first GOP and starting at
// the first complete one lets the decoder initialise and play from there.
func fixPSOrder(ps []byte) []byte {
	firstNAL := firstNonAUDNAL(ps)
	if firstNAL < 0 || !isSliceNALType(firstNAL) {
		return ps
	}
	paramAt := findFirstParamSet(ps)
	if paramAt < 0 {
		return ps
	}
	packAt := findPackBefore(ps, paramAt)
	if packAt < 0 {
		packAt = 0
	}
	return ps[packAt:]
}

// firstNonAUDNAL returns the type of the first non-AUD NAL unit in ps, or -1
// when the stream holds no NAL unit at all. AUDs (type 48) are access unit
// delimiters: they are harmless before parameter sets and must not trigger the
// broken-GOP fix.
func firstNonAUDNAL(ps []byte) int {
	for i := 0; i+5 < len(ps); i++ {
		var nal byte
		switch {
		case ps[i] == 0 && ps[i+1] == 0 && ps[i+2] == 1:
			nal = ps[i+3]
		case ps[i] == 0 && ps[i+1] == 0 && ps[i+2] == 0 && ps[i+3] == 1:
			nal = ps[i+4]
		default:
			continue
		}
		if nal&0x80 != 0 {
			continue
		}
		t := int((nal >> 1) & 0x3f)
		if t != 48 { // skip AUD
			return t
		}
	}
	return -1
}

// isSliceNALType reports whether a HEVC NAL type carries slice data. Types 0-21
// are all slice types (TRAIL, TSA, STSA, RADL, RASL, BLA, IDR, CRA).
func isSliceNALType(t int) bool {
	return t >= 0 && t <= 21
}

// findFirstParamSet returns the offset of the start code preceding the first
// VPS/SPS/PPS NAL unit, or -1 when the stream holds no parameter set.
func findFirstParamSet(ps []byte) int {
	for i := 0; i+5 < len(ps); i++ {
		var nal byte
		switch {
		case ps[i] == 0 && ps[i+1] == 0 && ps[i+2] == 1:
			nal = ps[i+3]
		case ps[i] == 0 && ps[i+1] == 0 && ps[i+2] == 0 && ps[i+3] == 1:
			nal = ps[i+4]
		default:
			continue
		}
		if nal&0x80 != 0 {
			continue
		}
		t := (nal >> 1) & 0x3f
		if t == 32 || t == 33 || t == 34 { // VPS, SPS, PPS
			return i
		}
	}
	return -1
}

// findPackBefore searches backwards from from for a pack header (00 00 01 BA).
// The pack header is the PS container that precedes the parameter set packet,
// so the truncated stream starts at a valid PS boundary.
func findPackBefore(ps []byte, from int) int {
	for i := from; i >= 0; i-- {
		if i+4 <= len(ps) && ps[i] == 0 && ps[i+1] == 0 && ps[i+2] == 1 && ps[i+3] == 0xBA {
			return i
		}
	}
	return -1
}

// extractParamSets scans the first GOP's frames for VPS/SPS/PPS NAL units and
// returns their bytes (with start codes) for caching. A seek to any key frame
// can then prepend these so the decoder initialises without rewinding.
func extractParamSets(frames []frame) []byte {
	var out []byte
	for _, f := range frames {
		p := payloadOf(f)
		if p == nil {
			continue
		}
		// Scan this frame's payload for param set NAL units.
		for i := 0; i+5 < len(p); i++ {
			var nal byte
			switch {
			case p[i] == 0 && p[i+1] == 0 && p[i+2] == 1:
				nal = p[i+3]
			case p[i] == 0 && p[i+1] == 0 && p[i+2] == 0 && p[i+3] == 1:
				nal = p[i+4]
			default:
				continue
			}
			if nal&0x80 != 0 {
				continue
			}
			t := (nal >> 1) & 0x3f
			if t == 32 || t == 33 || t == 34 { // VPS, SPS, PPS
				// Find the end of this NAL (next start code or end of payload).
				scLen := 3
				if p[i] == 0 && p[i+1] == 0 && p[i+2] == 0 {
					scLen = 4
				}
				nalStart := i
				nalEnd := len(p)
				for j := i + scLen + 1; j+3 <= len(p); j++ {
					if p[j] == 0 && p[j+1] == 0 && p[j+2] == 1 {
						nalEnd = j
						break
					}
				}
				out = append(out, p[nalStart:nalEnd]...)
			}
		}
		// Stop after the first GOP (param sets found).
		if len(out) > 0 {
			// Check if we've passed the first key frame.
			if keyFrame(p) {
				return out
			}
		}
	}
	return out
}

// fixBrokenFirstGOP checks whether the concatenated PS bytes of frames start
// with a broken first GOP (slices before parameter sets). When they do, it
// drops the frames that precede the first parameter set, keeping the remaining
// frames with their original timestamps so seeking still works.
func fixBrokenFirstGOP(frames []playFrame) ([]playFrame, int64) {
	if len(frames) < 2 {
		return frames, 0
	}
	// Concatenate all frame payloads to scan the PS stream.
	var ps []byte
	var offsets []int64
	off := int64(0)
	for _, f := range frames {
		p := f.payload
		if f.skip > 0 && f.skip < len(p) {
			p = p[f.skip:]
		}
		ps = append(ps, p...)
		offsets = append(offsets, off)
		off += int64(len(p))
	}

	firstNAL := firstNonAUDNAL(ps)
	if firstNAL < 0 || !isSliceNALType(firstNAL) {
		return frames, 0
	}
	paramAt := findFirstParamSet(ps)
	if paramAt < 0 {
		return frames, 0
	}

	// Find the first frame whose effective payload contains the parameter set.
	dropIdx := 0
	for i, fo := range offsets {
		plen := int64(len(frames[i].payload))
		if frames[i].skip > 0 && frames[i].skip < len(frames[i].payload) {
			plen = int64(len(frames[i].payload) - frames[i].skip)
		}
		if fo+plen > int64(paramAt) {
			dropIdx = i
			break
		}
		dropIdx = i + 1
	}
	if dropIdx <= 0 {
		return frames, 0
	}
	trimmed := offsets[dropIdx]
	return frames[dropIdx:], trimmed
}

// parsePSData splits a raw MPEG-PS file into playFrames by pack headers
// (00 00 01 BA). Each segment between pack headers becomes one frame with a
// sequential 90 kHz timestamp (25 fps), giving seeking a timeline to land on.
// FFmpeg demuxes the PES packets inside each segment's payload.
func parsePSData(data []byte) []playFrame {
	packStart := []byte{0, 0, 1, 0xBA}

	var frames []playFrame
	order := 0
	segStart := 0
	tick := uint32(90000 / 25) // 25 fps

	for i := 0; i+4 <= len(data); {
		idx := bytes.Index(data[i:], packStart)
		if idx < 0 {
			break
		}
		pos := i + idx
		// Emit the previous segment (from segStart to this pack header).
		if pos > segStart {
			frames = append(frames, playFrame{
				payload: data[segStart:pos],
				skip:    0,
				ts:      uint32(order) * tick,
				order:   order,
			})
			order++
		}
		segStart = pos
		i = pos + 4
	}
	// Emit the final segment.
	if segStart < len(data) {
		frames = append(frames, playFrame{
			payload: data[segStart:],
			skip:    0,
			ts:      uint32(order) * tick,
			order:   order,
		})
	}

	// If no pack headers were found, fall back to a single frame.
	if len(frames) == 0 {
		return []playFrame{{payload: data, skip: 0, ts: 0, order: 0}}
	}
	return frames
}
