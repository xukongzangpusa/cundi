// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"bytes"
	"encoding/binary"
	"net"
	"time"
)

// rtpPacket is one RTP packet's header fields and payload. order preserves the
// capture position so streams of several SSRCs can be re-interleaved.
type rtpPacket struct {
	ssrc    uint32
	seq     uint16
	ts      uint32
	pt      uint8
	mark    bool
	payload []byte
	order   int
	wall    int64 // capture wall time in microseconds, 0 when unknown
	hasWall bool
	srcPort int
	dstPort int
}

// parseRTP reads an RTP packet, refusing RTCP (payload types 72-76, which share
// the port) and anything that is not version 2.
func parseRTP(b []byte) (rtpPacket, bool) {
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
		ts:      binary.BigEndian.Uint32(b[4:8]),
		pt:      pt,
		mark:    b[1]&0x80 != 0,
		payload: b[header:end],
	}, true
}

// extractFrames walks the capture's records and returns every RTP packet it
// holds: from UDP datagrams directly, and from TCP connections by rejoining
// each direction and reading its RFC 4571 length prefixes.
func extractFrames(records []record, info *Info, probs *[]Problem) []rtpPacket {
	var frames []rtpPacket
	flows := make(map[string]*tcpFlow)
	var flowKeys []string
	unsupportedLinks := make(map[int]int)

	// SIP events are stamped relative to the capture's first timed packet.
	var baseWall int64
	hasBase := false
	for _, rec := range records {
		if rec.hasWall {
			baseWall, hasBase = rec.wall, true
			break
		}
	}

	frags := &ipFragments{}
	for i, rec := range records {
		if rec.rawRTP {
			if pk, ok := parseRTP(rec.frame); ok {
				pk.order = i
				pk.wall, pk.hasWall = rec.wall, rec.hasWall
				frames = append(frames, pk)
			}
			continue
		}
		l3 := linkPayload(rec.linkType, rec.frame)
		if l3 == nil {
			if !linkSupported(rec.linkType) {
				unsupportedLinks[rec.linkType]++
			}
			continue
		}
		// Join IPv4 fragments before decoding transport: a fragmented RTP
		// datagram only has its UDP header in the first fragment, and its
		// payload is split across all of them.
		full, order, wall, hasWall := frags.feed(l3, i, rec.wall, rec.hasWall)
		if full == nil {
			continue
		}
		p, ok := decodeIP(full)
		if !ok {
			continue
		}
		switch p.proto {
		case 17: // UDP
			info.UDPPackets++
			sport, dport, payload, ok := udpPayload(p.payload)
			if !ok {
				continue
			}
			if pk, ok := parseRTP(payload); ok {
				pk.order = order
				pk.wall, pk.hasWall = wall, hasWall
				pk.srcPort, pk.dstPort = sport, dport
				frames = append(frames, pk)
				continue
			}
			if isSIP(payload) {
				timeMS := int64(0)
				hasTime := hasBase && hasWall
				if hasTime {
					timeMS = (wall - baseWall) / 1000
				}
				if ev := parseSIP(payload, timeMS, net.IP(p.src).String(), net.IP(p.dst).String(), sport, dport); ev != nil {
					ev.Index = len(info.SIPEvents)
					ev.HasTime = hasTime
					info.SIPEvents = append(info.SIPEvents, *ev)
				}
			}
		case 6: // TCP
			info.TCPPackets++
			sport, dport, seq, payload, ok := tcpSegment(p.payload)
			if !ok || len(payload) == 0 {
				continue
			}
			key := flowKey(p, sport, dport)
			flow := flows[key]
			if flow == nil {
				flow = &tcpFlow{first: order}
				flows[key] = flow
				flowKeys = append(flowKeys, key)
			}
			flow.segs = append(flow.segs, tcpSeg{seq: seq, data: payload, wall: wall, hasWall: hasWall})
		}
	}

	tcpGaps := 0
	for _, key := range flowKeys {
		blob, gaps, _, marks := reassembleTCP(flows[key])
		tcpGaps += gaps
		if blob == nil {
			continue
		}
		frames = append(frames, framesFromTCP(blob, flows[key].first, marks, probs)...)
	}
	if tcpGaps > 0 {
		*probs = append(*probs, Problem{Level: LevelWarn, Code: CodeTCPGap, Args: []any{tcpGaps}})
	}
	for link, count := range unsupportedLinks {
		*probs = append(*probs, Problem{Level: LevelInfo, Code: CodeLinkUnsupported, Args: []any{link, count}})
	}
	return frames
}

// linkSupported names the link layers linkPayload reads.
func linkSupported(linkType int) bool {
	switch linkType {
	case 0, 1, 12, 14, 101, 108, 113, 228, 229, 276:
		return true
	}
	return false
}

// playFrame is one selected RTP payload with the head to drop before the first
// PS pack header.
type playFrame struct {
	ssrc    uint32
	seq     uint16
	ts      uint32
	mark    bool
	payload []byte
	skip    int
	order   int
	wall    int64
	hasWall bool
}

// ssrcGroup is one RTP stream (one SSRC) in capture order, with adjacent
// retransmissions already removed.
type ssrcGroup struct {
	ssrc   uint32
	frames []rtpPacket
}

// groupBySSRC splits RTP packets into SSRC streams in first-seen order, dropping
// adjacent duplicate sequence numbers (retransmissions) that would repeat media
// bytes and break the boundaries the demuxer follows.
func groupBySSRC(frames []rtpPacket) []ssrcGroup {
	var groups []ssrcGroup
	index := make(map[uint32]int)
	lastSeq := make(map[uint32]uint16)
	seen := make(map[uint32]bool)
	for _, f := range frames {
		if seen[f.ssrc] && f.seq == lastSeq[f.ssrc] {
			continue
		}
		seen[f.ssrc] = true
		lastSeq[f.ssrc] = f.seq
		if at, ok := index[f.ssrc]; ok {
			groups[at].frames = append(groups[at].frames, f)
			continue
		}
		index[f.ssrc] = len(groups)
		groups = append(groups, ssrcGroup{ssrc: f.ssrc, frames: []rtpPacket{f}})
	}
	return groups
}

// buildStream groups the RTP packets by SSRC, keeps the PS ones, trims each to
// its first pack header, and reports the findings that explain a defective
// picture. When no stream carries MPEG-PS, it falls back to RTP-packetized
// H.264/H.265 video (RFC 6184 / RFC 7798), returning the FFmpeg demuxer name
// for the Annex-B stream it yields.
func buildStream(frames []rtpPacket, info *Info, probs *[]Problem) ([]playFrame, string, bool) {
	groups := groupBySSRC(frames)

	var playGroups []int
	for gi := range groups {
		g := &groups[gi]
		st := StreamInfo{
			SSRC: g.ssrc, Packets: len(g.frames), PayloadType: g.frames[0].pt,
			SrcPort: g.frames[0].srcPort, DstPort: g.frames[0].dstPort,
		}
		for _, f := range g.frames {
			st.Bytes += int64(len(f.payload))
		}
		ps, _ := classifyPayload(g.frames)
		if ps {
			st.Primary = true
			playGroups = append(playGroups, gi)
		}
		info.Streams = append(info.Streams, st)
	}

	if len(playGroups) == 0 {
		out, format, ok := buildRTPVideoStream(groups, info, probs)
		if ok {
			return out, format, true
		}
		first := groups[0]
		*probs = append(*probs, Problem{
			Level: LevelError, Code: CodeNotPS,
			Args: []any{first.ssrc, first.frames[0].pt},
		})
		return nil, "", false
	}
	if len(playGroups) > 1 {
		*probs = append(*probs, Problem{
			Level: LevelInfo, Code: CodeMultiSSRC,
			Args: []any{len(playGroups), groups[playGroups[0]].ssrc},
		})
	}

	// When several SSRCs carry PS, analyse each one's content and pick the
	// best: prefer a stream with video; if none has video, take one with
	// audio. Concatenating two independent PS streams confuses the demuxer.
	// When several SSRCs carry PS, analyse each one's content and pick the
	// best: prefer a stream with video; if none has video, take one with
	// audio; if none has audio either, take the first. Concatenating two
	// independent PS streams confuses the demuxer.
	type groupInfo struct {
		gi       int
		hasVideo bool
		hasAudio bool
	}
	var candidates []groupInfo
	for _, gi := range playGroups {
		pf, _ := trimGroup(groups[gi].frames)
		_, _, _, hasVideo, hasAudio := inspectPS(pf)
		candidates = append(candidates, groupInfo{gi: gi, hasVideo: hasVideo, hasAudio: hasAudio})
	}
	best := playGroups[0]
	anyVideo := false
	for _, c := range candidates {
		if c.hasVideo {
			best = c.gi
			anyVideo = true
			break
		}
	}
	if !anyVideo {
		for _, c := range candidates {
			if c.hasAudio {
				best = c.gi
				break
			}
		}
	}
	playGroups = []int{best}

	gaps := 0
	for _, gi := range playGroups {
		gaps += countSeqGaps(groups[gi].frames)
	}
	if gaps > 0 {
		*probs = append(*probs, Problem{Level: LevelWarn, Code: CodeGaps, Args: []any{gaps}})
	}

	var out []playFrame
	var primaryRaw []rtpPacket
	var primaryPF []playFrame
	for gi, idx := range playGroups {
		pf, dropped := trimGroup(groups[idx].frames)
		info.TrimBytes += dropped
		if gi == 0 {
			primaryRaw = groups[idx].frames
			primaryPF = pf
		}
		out = append(out, pf...)
	}
	if len(out) == 0 {
		return nil, "", false
	}

	info.Duration = durationFrom(out)
	video, audio, hasPSM, hasVideo, hasAudio := inspectPS(out)
	info.VideoCodec, info.AudioCodec = video, audio
	if hasAudio && audio == "" {
		code := CodeAudioUnknown
		if !hasPSM {
			code = CodePSMMissing
		}
		*probs = append(*probs, Problem{Level: LevelWarn, Code: code})
	}
	if !hasVideo {
		*probs = append(*probs, Problem{Level: LevelWarn, Code: CodeNoVideo})
	}
	// The deeper three-layer reading of the primary stream, and the findings it
	// surfaces beside the summary above.
	info.Analysis = analyzeStream(primaryRaw, primaryPF, video, audio)
	info.Analysis.findings(probs)
	// A broken first GOP (slices before VPS/SPS/PPS) makes FFmpeg's decoder
	// fail with "PPS id out of range". fixBrokenFirstGOP drops the broken
	// GOP and starts at the first complete one so the decoder can initialise.
	out, trimmed := fixBrokenFirstGOP(out)
	info.TrimBytes += trimmed
	return out, "mpeg", true
}

// classifyPayload decides whether an SSRC carries MPEG-PS: its payloads contain
// a pack header within the scan budget, even when the capture began mid-pack.
func classifyPayload(frames []rtpPacket) (ps bool, annexB bool) {
	budget := mediaScanBudget
	for _, f := range frames {
		if bytes.Contains(f.payload, psPackStart) {
			return true, false
		}
		budget -= len(f.payload)
		if budget <= 0 {
			break
		}
	}
	for i := 0; i < len(frames) && i < 8; i++ {
		if looksAnnexB(frames[i].payload) {
			annexB = true
			break
		}
	}
	return false, annexB
}

// looksAnnexB recognizes a bare H.264/H.265 NAL unit at the head of a payload.
func looksAnnexB(b []byte) bool {
	if len(b) < 5 {
		return false
	}
	var nal byte
	switch {
	case bytes.HasPrefix(b, []byte{0, 0, 0, 1}):
		nal = b[4]
	case bytes.HasPrefix(b, []byte{0, 0, 1}):
		nal = b[3]
	default:
		return false
	}
	if nal&0x80 != 0 {
		return false
	}
	h264 := nal & 0x1F
	if h264 == 1 || h264 == 5 || h264 == 7 || h264 == 8 {
		return true
	}
	h265 := (nal >> 1) & 0x3F
	return h265 == 19 || h265 == 20 || h265 == 32 || h265 == 33 || h265 == 34
}

// trimGroup drops the payload bytes that precede the first PS pack header. A
// capture begun mid-stream starts inside a pack, and handing those bytes to the
// demuxer leaves it hunting for a pack boundary instead of decoding.
func trimGroup(frames []rtpPacket) ([]playFrame, int64) {
	var out []playFrame
	started := false
	var dropped int64
	var tail []byte
	for _, f := range frames {
		if started {
			out = append(out, playFrame{ssrc: f.ssrc, seq: f.seq, ts: f.ts, mark: f.mark, payload: f.payload, order: f.order, wall: f.wall, hasWall: f.hasWall})
			continue
		}
		combined := make([]byte, 0, len(tail)+len(f.payload))
		combined = append(combined, tail...)
		combined = append(combined, f.payload...)
		if at := bytes.Index(combined, psPackStart); at >= 0 {
			skip := at - len(tail)
			if skip < 0 {
				skip = 0
			}
			if skip > len(f.payload) {
				skip = len(f.payload)
			}
			dropped += int64(skip)
			out = append(out, playFrame{
				ssrc: f.ssrc, seq: f.seq, ts: f.ts, mark: f.mark, payload: f.payload, skip: skip, order: f.order, wall: f.wall, hasWall: f.hasWall,
			})
			started = true
			tail = nil
			continue
		}
		dropped += int64(len(f.payload))
		if len(combined) <= 3 {
			tail = append([]byte(nil), combined...)
		} else {
			tail = append([]byte(nil), combined[len(combined)-3:]...)
		}
	}
	return out, dropped
}

// countSeqGaps counts forward jumps in an SSRC's sequence numbers. RTP wraps at
// 16 bits, so a jump back is normal and is not counted.
func countSeqGaps(frames []rtpPacket) int {
	gaps := 0
	for i := 1; i < len(frames); i++ {
		d := frames[i].seq - frames[i-1].seq
		if d > 1 && d < 1000 {
			gaps++
		}
	}
	return gaps
}

// durationFrom measures the wall time the RTP timestamps span. GB28181 runs a
// 90 kHz clock, which every PS stream this package plays uses.
func durationFrom(frames []playFrame) time.Duration {
	if len(frames) < 2 {
		return 0
	}
	min, max := frames[0].ts, frames[0].ts
	for _, f := range frames[1:] {
		if f.ts < min {
			min = f.ts
		}
		if f.ts > max {
			max = f.ts
		}
	}
	// Unsigned subtraction makes the 32-bit timestamp wrap read as the short
	// distance it is, not as forty days of stream.
	span := max - min
	return time.Duration(int64(span) * int64(time.Second) / 90000)
}
