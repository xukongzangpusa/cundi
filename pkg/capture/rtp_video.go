// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"encoding/binary"
	"time"
)

// A GB28181 / RTSP capture does not always carry MPEG-PS inside its RTP
// payloads. Some senders packetize bare H.265 straight into RTP (RFC 7798) or
// H.264 (RFC 6184), often alongside G.711 audio on a different payload type of
// the same SSRC. This file reassembles those RTP packets back into an Annex-B
// elementary stream FFmpeg can demux, so the capture plays as a picture instead
// of being rejected as "not PS".

// rtpVideoKind names an RTP video packetization format.
type rtpVideoKind int

const (
	rtpVideoNone rtpVideoKind = iota
	rtpVideoH265              // RFC 7798: 2-byte PayloadHdr, FU type 49, AP type 48
	rtpVideoH264              // RFC 6184: 1-byte PayloadHdr, FU-A type 28, STAP-A type 24
)

// annexBStartCode is the 4-byte start prefix prepended to every NAL unit.
var annexBStartCode = []byte{0, 0, 0, 1}

// videoPacketKind classifies one RTP payload by the header shape of RFC 7798
// H.265 and RFC 6184 H.264. Audio packets (e.g. 0xD5... PCMA silence) and
// unrelated UDP noise fail both checks.
func videoPacketKind(p []byte) rtpVideoKind {
	if len(p) < 3 || p[0]&0x80 != 0 {
		return rtpVideoNone
	}
	// RFC 7798: PayloadHdr is two bytes; the second byte's low 5 bits are TID,
	// which real H.265 streams set to 1..3. VPS/SPS/PPS/SEI/FU are the strong
	// fingerprints of a H.265 access unit.
	tid := p[1] & 0x1F
	if tid >= 1 && tid <= 3 {
		switch (p[0] >> 1) & 0x3F {
		case 32, 33, 34, 39, 49:
			return rtpVideoH265
		}
	}
	// RFC 6184: single-byte NAL header; SPS/PPS/SEI/STAP-A/FU-A are the strong
	// fingerprints of a H.264 access unit.
	switch p[0] & 0x1F {
	case 6, 7, 8, 24, 28:
		return rtpVideoH264
	}
	return rtpVideoNone
}

// detectVideoPT finds the payload type carrying packetized video inside one
// SSRC, along with its codec. A capture may interleave G.711 audio on another
// PT of the very same SSRC, so the decision is made per payload type.
func detectVideoPT(frames []rtpPacket) (uint8, rtpVideoKind, int) {
	byPT := make(map[uint8][]rtpPacket)
	for _, f := range frames {
		byPT[f.pt] = append(byPT[f.pt], f)
	}
	var bestPT uint8
	bestKind, bestHits := rtpVideoNone, 0
	for pt, pkts := range byPT {
		var h265, h264 int
		limit := len(pkts)
		if limit > 256 {
			limit = 256
		}
		for _, f := range pkts[:limit] {
			switch videoPacketKind(f.payload) {
			case rtpVideoH265:
				h265++
			case rtpVideoH264:
				h264++
			}
		}
		kind, hits := rtpVideoH265, h265
		if h264 > h265 {
			kind, hits = rtpVideoH264, h264
		}
		if hits > bestHits {
			bestPT, bestKind, bestHits = pt, kind, hits
		}
	}
	return bestPT, bestKind, bestHits
}

// audioCodecForPT names the static RTP payload types that appear beside the
// video stream in GB28181 captures.
func audioCodecForPT(pt uint8) string {
	switch pt {
	case 0:
		return "G.711U"
	case 8:
		return "G.711A"
	case 9:
		return "G.722"
	default:
		return ""
	}
}

// buildRTPVideoStream is the fallback when an SSRC carries RTP-packetized
// H.264/H.265 instead of MPEG-PS. It yields an Annex-B stream for FFmpeg's
// "h264" or "hevc" demuxer, marks the chosen group primary, and reports the
// damage if fragments were lost.
func buildRTPVideoStream(groups []ssrcGroup, info *Info, probs *[]Problem) ([]playFrame, string, bool) {
	best := -1
	var bestPT uint8
	var bestKind rtpVideoKind
	var bestFrames []rtpPacket
	bestHits := 0
	for gi := range groups {
		pt, kind, hits := detectVideoPT(groups[gi].frames)
		if hits < 2 || hits <= bestHits {
			continue
		}
		best, bestPT, bestKind, bestHits = gi, pt, kind, hits
		for _, f := range groups[gi].frames {
			if f.pt == pt {
				bestFrames = append(bestFrames, f)
			}
		}
	}
	if best < 0 || len(bestFrames) == 0 {
		return nil, "", false
	}

	// Name the audio track that shares the SSRC, if any, for the event panel.
	for _, f := range groups[best].frames {
		if f.pt == bestPT {
			continue
		}
		if codec := audioCodecForPT(f.pt); codec != "" {
			info.AudioCodec = codec
			break
		}
	}

	out, broken := reconstructRTPVideo(bestFrames, bestKind)
	if len(out) == 0 {
		return nil, "", false
	}
	info.Streams[best].Primary = true
	// Some GB28181 devices clock G.711 audio and H.265 video off the same SSRC
	// with incompatible RTP timestamp steps, which makes the timestamp span
	// absurd (hours for a seconds-long capture). The capture's wall clock is
	// the honest length of the recording; fall back to RTP timestamps only
	// when the file carries no timestamps.
	if d := wallDuration(out); d > 0 {
		info.Duration = d
	} else {
		info.Duration = durationFrom(out)
	}
	if broken > 0 {
		*probs = append(*probs, Problem{Level: LevelWarn, Code: CodeRTPVideoDamaged, Args: []any{broken}})
	}
	gaps := countVideoSeqGaps(bestFrames)
	if gaps > 0 {
		*probs = append(*probs, Problem{Level: LevelWarn, Code: CodeGaps, Args: []any{gaps}})
	}
	if bestKind == rtpVideoH265 {
		info.VideoCodec = "H.265"
		return out, "hevc", true
	}
	info.VideoCodec = "H.264"
	return out, "h264", true
}

// wallDuration measures the wall-clock span of the frames that carry capture
// timestamps, or zero when the capture has none.
func wallDuration(frames []playFrame) time.Duration {
	var first, last int64
	hasFirst := false
	for _, f := range frames {
		if !f.hasWall {
			continue
		}
		if !hasFirst {
			first, hasFirst = f.wall, true
		}
		last = f.wall
	}
	if hasFirst && last > first {
		return time.Duration(last-first) * time.Microsecond
	}
	return 0
}

// countVideoSeqGaps counts forward jumps in the video packets' sequence
// numbers, ignoring the audio packets interleaved between them.
func countVideoSeqGaps(frames []rtpPacket) int {
	gaps := 0
	for i := 1; i < len(frames); i++ {
		d := frames[i].seq - frames[i-1].seq
		if d > 1 && d < 1000 {
			gaps++
		}
	}
	return gaps
}

// reconstructRTPVideo turns RFC 7798 H.265 or RFC 6184 H.264 RTP packets into
// Annex-B NAL units. Fragmented units (FU / FU-A) are joined across packets;
// a lost or out-of-order continuation drops the affected unit so the demuxer
// never sees a half picture glued to the next one.
func reconstructRTPVideo(pkts []rtpPacket, kind rtpVideoKind) ([]playFrame, int) {
	var out []playFrame
	var pending []byte
	var pendingSeq uint16
	broken := 0

	emit := func(p []byte, f rtpPacket) {
		if len(p) == 0 {
			return
		}
		out = append(out, playFrame{
			ssrc: f.ssrc, seq: f.seq, ts: f.ts, mark: f.mark,
			payload: p, order: f.order, wall: f.wall, hasWall: f.hasWall,
		})
	}
	wrap := func(nal []byte) []byte {
		b := make([]byte, 0, len(annexBStartCode)+len(nal))
		b = append(b, annexBStartCode...)
		return append(b, nal...)
	}
	dropPending := func() {
		if pending != nil {
			broken++
			pending = nil
		}
	}

	for _, f := range pkts {
		p := f.payload
		// G.711 audio can share the SSRC and interleave between video packets,
		// so a small forward step is normal. Only a real loss/reorder gap drops
		// the fragment being assembled.
		if pending != nil {
			if d := f.seq - pendingSeq; d == 0 || d > 16 {
				dropPending()
			}
		}
		if kind == rtpVideoH265 {
			if len(p) < 3 {
				continue
			}
			nalType := (p[0] >> 1) & 0x3F
			switch {
			case nalType == 49: // FU
				start := p[2]>>7 != 0
				end := p[2]&0x40 != 0
				fragType := p[2] & 0x3F
				if start {
					dropPending()
					nal := make([]byte, 0, len(p))
					nal = append(nal, (p[0]&0x81)|(fragType<<1), p[1])
					nal = append(nal, p[3:]...)
					pending = wrap(nal)
				} else if pending != nil {
					pending = append(pending, p[3:]...)
				} else {
					broken++
				}
				if end {
					if pending != nil {
						emit(pending, f)
						pending = nil
					}
				} else {
					pendingSeq = f.seq
				}
			case nalType == 48: // AP: aggregate packets, each with a 2-byte length
				dropPending()
				for o := 2; o+2 <= len(p); {
					n := int(binary.BigEndian.Uint16(p[o : o+2]))
					o += 2
					if n == 0 || o+n > len(p) {
						broken++
						break
					}
					emit(wrap(p[o:o+n]), f)
					o += n
				}
			case nalType >= 1 && nalType <= 40: // single NAL unit
				dropPending()
				emit(wrap(p), f)
			}
			continue
		}

		// RFC 6184 H.264.
		if len(p) < 2 {
			continue
		}
		nalType := p[0] & 0x1F
		switch {
		case nalType == 28: // FU-A
			start := p[1]>>7 != 0
			end := p[1]&0x40 != 0
			fragType := p[1] & 0x1F
			if start {
				dropPending()
				// RFC 6184 reconstructs the original 1-byte NAL header from the
				// FU indicator and the FU header's Type; the FU header itself is
				// not part of the resulting NAL unit.
				nal := make([]byte, 0, len(p))
				nal = append(nal, (p[0]&0xE0)|fragType)
				nal = append(nal, p[2:]...)
				pending = wrap(nal)
			} else if pending != nil {
				pending = append(pending, p[2:]...)
			} else {
				broken++
			}
			if end {
				if pending != nil {
					emit(pending, f)
					pending = nil
				}
			} else {
				pendingSeq = f.seq
			}
		case nalType == 24: // STAP-A
			dropPending()
			for o := 1; o+2 <= len(p); {
				n := int(binary.BigEndian.Uint16(p[o : o+2]))
				o += 2
				if n == 0 || o+n > len(p) {
					broken++
					break
				}
				emit(wrap(p[o:o+n]), f)
				o += n
			}
		case nalType >= 1 && nalType <= 23: // single NAL unit
			dropPending()
			emit(wrap(p), f)
		}
	}
	dropPending()
	return out, broken
}
