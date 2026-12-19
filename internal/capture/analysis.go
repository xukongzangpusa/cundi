// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
	"time"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h265"
)

// StreamAnalysis is the three-layer breakdown of one playable PS stream: the RTP
// layer that carried it, the MPEG-PS structure inside it, and the elementary
// streams it holds. A one-line "capture X: H.265, 3.4s" says what the capture is;
// this says why the picture stays black, breaks up or plays slowly - the same
// reading a technician makes on the wire. Every format (pcap, pcapng, rtpdump and
// the Sugar dump) funnels through buildStream, so a Wireshark capture and a media
// server dump answer the same questions.
type StreamAnalysis struct {
	// RTP layer.
	RTPPackets  int
	PayloadType uint8
	SSRC        uint32
	SeqFirst    uint16
	SeqLast     uint16
	SeqGaps     int
	Markers     int
	TSSpan      time.Duration // media time the RTP timestamps span (90 kHz)
	TSBackward  int           // timestamp steps that go backwards
	TSJump      int           // forward steps far larger than one frame
	MaxTSStep   uint32
	TSNonStep   int           // forward steps that are not one 25 fps frame (3600)
	WallSpan    time.Duration // real time between the first and last packet
	MaxWallGap  time.Duration // largest gap between two consecutive packets' wall stamps
	HasWall     bool          // only set for formats that carry capture timestamps

	// MPEG-PS layer.
	PSBytes    int
	PSPacks    int
	PES        int
	PESNoPTS   int
	DTSBack    int
	DTSJump    int
	MaxDTSJump time.Duration

	// Elementary stream layer.
	VideoFrames int
	AudioFrames int
	KeyFrames   int
	MaxGOP      time.Duration
	NALCounts   map[string]int
	HasVPS      bool
	HasSPS      bool
	HasPPS      bool

	// Stream parameters: what the SPS says the video is, what the PES clock
	// says the frame rate and bitrate are, and what the audio codec implies.
	Width, Height int
	SPSFPS        float64
	MeasuredFPS   float64
	Profile       string
	Level         string
	Tier          string
	Chroma        string
	BitDepth      int
	SPSOK         bool
	VideoBytes    int64
	AudioBytes    int64
	VideoKbps     float64
	AudioKbps     float64
	TotalKbps     float64
	PSSpan        time.Duration
	AudioRate     int
	AudioChannels int
	AudioBits     int
	AudioADTS     bool

	// Scratch state carried between the analysis passes.
	spsNAL     []byte
	audioCodec string
	videoPTS   []int64
	ptsMin     int64
	ptsMax     int64
	ptsSet     bool
}

// analysisScanBudget bounds the PS bytes concatenated for the structural pass. A
// capture can legally be a gigabyte; the header/pack counts it yields past this
// point no longer change the verdict, so the pass stops early instead of copying
// the whole capture a second time.
const analysisScanBudget = 64 << 20

// oneFrame is how many 90 kHz ticks one frame advances at 25 fps; a forward step
// far beyond it (three frames) is a discontinuity worth counting.
const oneFrameTicks = 3600

// analyzeStream runs the three layers over one playable stream. raw is the RTP
// packets of the primary SSRC before trimming; play is the same group after
// trimGroup, whose payloads concatenate to the PS byte stream the demuxer reads.
// codec is the video codec inspectPS already named, used to read NAL type names.
func analyzeStream(raw []rtpPacket, play []playFrame, codec, audioCodec string) *StreamAnalysis {
	a := analyzeRTP(raw)
	a.audioCodec = audioCodec

	data := make([]byte, 0, 256<<10)
	for _, f := range play {
		if len(data) >= analysisScanBudget {
			break
		}
		p := f.payload
		if f.skip > 0 && f.skip < len(p) {
			p = p[f.skip:]
		}
		if room := analysisScanBudget - len(data); len(p) > room {
			p = p[:room]
		}
		data = append(data, p...)
	}
	a.PSBytes = len(data)
	analyzeElementary(data, codec, a)
	a.finish(codec)
	return a
}

// finish turns the raw counts collected by the walk into the stream's
// parameters: SPS resolution/profile/level, measured frame rate, bitrates and
// the PS time span.
func (a *StreamAnalysis) finish(codec string) {
	if a.ptsSet && a.ptsMax > a.ptsMin {
		span := a.ptsMax - a.ptsMin
		a.PSSpan = time.Duration(span * int64(time.Second) / 90000)
	}
	a.MeasuredFPS = medianFPS(a.videoPTS)
	a.parseVideoSPS(codec)
	if a.AudioRate == 0 {
		// G.711 has fixed parameters even when the capture carried no audio PES
		// (the PSM declared it), so fill them in from the codec.
		a.parseAudioParams(nil)
	}
	dur := a.PSSpan
	if dur <= 0 {
		dur = a.TSSpan
	}
	if dur > 0 {
		sec := dur.Seconds()
		a.VideoKbps = float64(a.VideoBytes*8) / sec / 1000
		a.AudioKbps = float64(a.AudioBytes*8) / sec / 1000
		a.TotalKbps = float64((a.VideoBytes+a.AudioBytes)*8) / sec / 1000
	}
}

// parseVideoSPS decodes the first SPS NAL found in the video stream into
// resolution, profile/level/tier, chroma format, bit depth and the frame rate
// the SPS declares.
func (a *StreamAnalysis) parseVideoSPS(codec string) {
	if len(a.spsNAL) == 0 {
		return
	}
	switch codec {
	case "H.264":
		var s h264.SPS
		if err := s.Unmarshal(a.spsNAL); err != nil {
			return
		}
		a.SPSOK = true
		a.Width, a.Height = s.Width(), s.Height()
		a.SPSFPS = s.FPS()
		a.Profile = avcProfileName(int(s.ProfileIdc))
		a.Level = fmt.Sprintf("%.1f", float64(s.LevelIdc)/10)
		chroma := int(s.ChromaFormatIdc)
		// Below the High profiles the syntax has no chroma_format_idc field;
		// the spec infers 4:2:0.
		if chroma == 0 && s.ProfileIdc < 100 {
			chroma = 1
		}
		a.Chroma = chromaName(chroma)
		a.BitDepth = 8 + int(s.BitDepthLumaMinus8)
	case "H.265":
		var s h265.SPS
		if err := s.Unmarshal(a.spsNAL); err != nil {
			return
		}
		a.SPSOK = true
		a.Width, a.Height = s.Width(), s.Height()
		a.SPSFPS = s.FPS()
		ptl := s.ProfileTierLevel
		a.Profile = hevcProfileName(int(ptl.GeneralProfileIdc))
		if ptl.GeneralTierFlag == 1 {
			a.Tier = "High"
		} else {
			a.Tier = "Main"
		}
		a.Level = fmt.Sprintf("%.1f", float64(ptl.GeneralLevelIdc)/30)
		a.Chroma = chromaName(int(s.ChromaFormatIdc))
		a.BitDepth = 8 + int(s.BitDepthLumaMinus8)
	}
}

// parseAudioParams reads what the audio codec implies for sample rate,
// channels and sample width: G.711 is fixed at 8 kHz mono 8-bit, AAC carries
// the values in its ADTS header when present.
func (a *StreamAnalysis) parseAudioParams(es []byte) {
	switch a.audioCodec {
	case "G.711A", "G.711U":
		a.AudioRate, a.AudioChannels, a.AudioBits = 8000, 1, 8
	case "AAC":
		if sr, ch, ok := parseADTSHeader(es); ok {
			a.AudioADTS = true
			a.AudioRate, a.AudioChannels, a.AudioBits = sr, ch, 16
		}
	}
}

// parseADTSHeader reads the sample rate and channel count from an ADTS frame
// header. AAC carried in PS may omit the ADTS header, in which case it answers
// false and the parameters stay unknown.
func parseADTSHeader(p []byte) (sampleRate, channels int, ok bool) {
	if len(p) < 7 || p[0] != 0xFF || p[1]&0xF0 != 0xF0 {
		return 0, 0, false
	}
	sfIdx := int((p[2] >> 2) & 0x0F)
	rates := []int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}
	if sfIdx >= len(rates) {
		return 0, 0, false
	}
	ch := int((p[2]&0x01)<<2 | (p[3]>>6)&0x03)
	return rates[sfIdx], ch, true
}

// medianFPS estimates the frame rate from the median gap between consecutive
// video PTS values, which ignores the odd timestamp jump.
func medianFPS(pts []int64) float64 {
	if len(pts) < 2 {
		return 0
	}
	deltas := make([]int64, 0, len(pts)-1)
	for i := 1; i < len(pts); i++ {
		d := pts[i] - pts[i-1]
		if d < 0 {
			d += int64(1) << 33 // 33-bit PTS wrap
		}
		if d > 0 && d < 90000 {
			deltas = append(deltas, d)
		}
	}
	if len(deltas) == 0 {
		return 0
	}
	sort.Slice(deltas, func(i, j int) bool { return deltas[i] < deltas[j] })
	med := deltas[len(deltas)/2]
	if med <= 0 {
		return 0
	}
	return 90000 / float64(med)
}

func avcProfileName(p int) string {
	switch p {
	case 66:
		return "Baseline"
	case 77:
		return "Main"
	case 88:
		return "Extended"
	case 100:
		return "High"
	case 110:
		return "High10"
	case 122:
		return "High422"
	case 244:
		return "High444"
	case 44:
		return "CAVLC444"
	case 83:
		return "ScalableBaseline"
	case 86:
		return "ScalableHigh"
	}
	return fmt.Sprintf("profile_%d", p)
}

func hevcProfileName(p int) string {
	switch p {
	case 1:
		return "Main"
	case 2:
		return "Main10"
	case 3:
		return "MainStillPic"
	case 4:
		return "FormatRange"
	case 5:
		return "HighThroughput"
	case 9:
		return "ScreenContent"
	}
	return fmt.Sprintf("profile_%d", p)
}

func chromaName(idc int) string {
	switch idc {
	case 0:
		return "4:0:0"
	case 1:
		return "4:2:0"
	case 2:
		return "4:2:2"
	case 3:
		return "4:4:4"
	}
	return fmt.Sprintf("chroma_%d", idc)
}

// analyzeRTP reads the RTP layer: how many packets, which sequence range, where
// the sequence or timestamp discontinuity is, and - when the capture stamps each
// packet - whether the media clock and the wall clock advance together.
func analyzeRTP(frames []rtpPacket) *StreamAnalysis {
	a := &StreamAnalysis{}
	if len(frames) == 0 {
		return a
	}
	a.RTPPackets = len(frames)
	a.PayloadType = frames[0].pt
	a.SSRC = frames[0].ssrc
	a.SeqFirst = frames[0].seq
	a.SeqLast = frames[len(frames)-1].seq
	a.SeqGaps = countSeqGaps(frames)

	first := frames[0].ts
	prev := frames[0].ts
	minD, maxD := int64(0), int64(0)
	for i, f := range frames {
		if f.mark {
			a.Markers++
		}
		if d := int64(int32(f.ts - first)); d < minD {
			minD = d
		} else if d > maxD {
			maxD = d
		}
		if i > 0 {
			step := f.ts - prev // unsigned: a wrap reads as a small forward step
			if step > 1<<31 {
				a.TSBackward++
			} else if step > 0 {
				if step > a.MaxTSStep {
					a.MaxTSStep = step
				}
				if step != oneFrameTicks {
					a.TSNonStep++
				}
				if step > oneFrameTicks*3 {
					a.TSJump++
				}
			}
			if f.hasWall && frames[i-1].hasWall {
				if gap := time.Duration(f.wall-frames[i-1].wall) * time.Microsecond; gap > a.MaxWallGap {
					a.MaxWallGap = gap
				}
			}
		}
		prev = f.ts
	}
	if span := maxD - minD; span > 0 {
		a.TSSpan = time.Duration(span * int64(time.Second) / 90000)
	}
	if frames[0].hasWall && frames[len(frames)-1].hasWall {
		if w := frames[len(frames)-1].wall - frames[0].wall; w > 0 {
			a.WallSpan = time.Duration(w) * time.Microsecond
			a.HasWall = true
		}
	}
	return a
}

// analyzeElementary walks the concatenated PS stream once, counting the pack
// headers and PES packets, reading each PES's PTS/DTS for backward and jump
// detection, and scanning the video elementary stream for NAL types, key frames
// and the largest key-frame gap.
func analyzeElementary(data []byte, codec string, a *StreamAnalysis) {
	n := len(data)
	var prevDTS int64 = -1
	var lastKeyPTS int64 = -1

	for i := 0; i+4 <= n; {
		if !(data[i] == 0 && data[i+1] == 0 && data[i+2] == 1) {
			i++
			continue
		}
		id := data[i+3]
		switch {
		case id == 0xBA: // pack header
			a.PSPacks++
			if i+14 <= n && data[i+4]>>6 == 0x01 {
				// MPEG-2 pack header: 14 bytes plus the low 3 bits' stuffing.
				i += 14 + int(data[i+13]&0x07)
			} else {
				i += 12 // MPEG-1 pack header
			}
		case id == 0xBB || id == 0xBC || id == 0xBE || id == 0xBF:
			// System header / PSM / padding / private-2: skip by their length.
			if i+6 > n {
				i += 4
				continue
			}
			i += 6 + int(binary.BigEndian.Uint16(data[i+4:i+6]))
		case (id >= 0xE0 && id <= 0xEF) || (id >= 0xC0 && id <= 0xDF):
			i = analyzePES(data, i, id, codec, a, &prevDTS, &lastKeyPTS)
		default:
			// End/private/other start codes: skip their header when it has a
			// length, otherwise just step past the start code.
			if i+6 <= n && (id == 0xBD || id == 0xFD) {
				i += 6 + int(binary.BigEndian.Uint16(data[i+4:i+6]))
			} else {
				i += 4
			}
		}
		if i <= 0 {
			i = 4
		}
	}
}

// analyzePES handles one video or audio PES at i and returns where the walk
// should continue (the byte after its payload).
func analyzePES(data []byte, i int, id byte, codec string, a *StreamAnalysis, prevDTS, lastKeyPTS *int64) int {
	n := len(data)
	pts, dts, hasPTS, hasDTS, payloadStart, pesEnd, ok := parsePESHdr(data, i)
	if !ok {
		return i + 4
	}
	a.PES++
	if !hasPTS {
		a.PESNoPTS++
	} else {
		p := int64(pts)
		if !a.ptsSet {
			a.ptsMin, a.ptsMax, a.ptsSet = p, p, true
		} else {
			if p < a.ptsMin {
				a.ptsMin = p
			}
			if p > a.ptsMax {
				a.ptsMax = p
			}
		}
	}
	if hasPTS || hasDTS {
		// A PES that carries only a PTS has DTS == PTS (ISO/IEC 13818-1).
		// Checking only the PES that spell out a DTS field would miss every
		// timestamp discontinuity in a GB28181 stream that sends PTS only.
		cur := int64(pts)
		if hasDTS {
			cur = int64(dts)
		}
		if *prevDTS >= 0 {
			if cur < *prevDTS {
				a.DTSBack++
			} else if jump := cur - *prevDTS; jump > 90000 {
				a.DTSJump++
				if d := time.Duration(jump * int64(time.Second) / 90000); d > a.MaxDTSJump {
					a.MaxDTSJump = d
				}
			}
		}
		*prevDTS = cur
	}

	end := pesEnd
	if end <= payloadStart || end > n {
		// Unbounded video PES: the payload runs to the next pack header.
		end = n
		if at := bytes.Index(data[payloadStart:], psPackStart); at >= 0 {
			end = payloadStart + at
		}
	}

	if id >= 0xE0 && id <= 0xEF {
		a.VideoFrames++
		if end > payloadStart {
			a.VideoBytes += int64(end - payloadStart)
		}
		if hasPTS {
			a.videoPTS = append(a.videoPTS, int64(pts))
		}
		if scanVideoES(data[payloadStart:end], codec, a) {
			a.KeyFrames++
			if hasPTS {
				p := int64(pts)
				if *lastKeyPTS >= 0 {
					if gop := p - *lastKeyPTS; gop > 0 {
						if d := time.Duration(gop * int64(time.Second) / 90000); d > a.MaxGOP {
							a.MaxGOP = d
						}
					}
				}
				*lastKeyPTS = p
			}
		}
	} else {
		a.AudioFrames++
		if end > payloadStart {
			a.AudioBytes += int64(end - payloadStart)
			if a.AudioRate == 0 {
				a.parseAudioParams(data[payloadStart:end])
			}
		}
	}

	if end <= i {
		return i + 4
	}
	return end
}

// parsePESHdr reads a PES packet's optional PTS/DTS and where its payload starts
// and ends. It refuses the stream ids that carry no PES extension header and any
// header without the mandatory '10' marker, so a chance start code inside data is
// not mistaken for a packet.
func parsePESHdr(data []byte, i int) (pts, dts uint64, hasPTS, hasDTS bool, payloadStart, pesEnd int, ok bool) {
	n := len(data)
	if i+9 > n {
		return 0, 0, false, false, 0, 0, false
	}
	id := data[i+3]
	switch id {
	case 0xBC, 0xBE, 0xBF, 0xF0, 0xF1, 0xF2, 0xF8, 0xFF:
		return 0, 0, false, false, 0, 0, false
	}
	if data[i+6]>>6 != 0x02 { // '10' marker after the length field
		return 0, 0, false, false, 0, 0, false
	}
	flags := data[i+7]
	hdlen := int(data[i+8])
	payloadStart = i + 9 + hdlen
	if payloadStart > n {
		payloadStart = n
	}
	if pesLen := int(binary.BigEndian.Uint16(data[i+4 : i+6])); pesLen > 0 {
		pesEnd = i + 6 + pesLen
		if pesEnd > n {
			pesEnd = n
		}
	}
	switch (flags >> 6) & 0x03 {
	case 2: // PTS only
		if i+14 <= n {
			pts, hasPTS = readPESTimestamp(data[i+9:i+14]), true
		}
	case 3: // PTS and DTS
		if i+19 <= n {
			pts, hasPTS = readPESTimestamp(data[i+9:i+14]), true
			dts, hasDTS = readPESTimestamp(data[i+14:i+19]), true
		}
	}
	return pts, dts, hasPTS, hasDTS, payloadStart, pesEnd, true
}

// readPESTimestamp decodes a 5-byte 33-bit PTS/DTS field.
func readPESTimestamp(b []byte) uint64 {
	return uint64((b[0]>>1)&0x07)<<30 |
		uint64(b[1])<<22 |
		uint64(b[2]>>1)<<15 |
		uint64(b[3])<<7 |
		uint64(b[4]>>1)
}

// scanVideoES reads the NAL units of one video access unit: it records each NAL
// type in the distribution and reports whether the unit carries a key frame
// (an H.264 IDR or an H.265 IRAP picture).
func scanVideoES(es []byte, codec string, a *StreamAnalysis) (key bool) {
	if codec == "" {
		return false
	}
	n := len(es)
	for i := 0; i+4 <= n; i++ {
		var b byte
		var sc int
		switch {
		case es[i] == 0 && es[i+1] == 0 && es[i+2] == 1:
			b, sc = es[i+3], 3
		case i+5 <= n && es[i] == 0 && es[i+1] == 0 && es[i+2] == 0 && es[i+3] == 1:
			b, sc = es[i+4], 4
		default:
			continue
		}
		name, isKey, ok := nalName(codec, b)
		if !ok {
			i += sc - 1
			continue
		}
		if a.NALCounts == nil {
			a.NALCounts = map[string]int{}
		}
		a.NALCounts[name]++
		switch name {
		case "VPS":
			a.HasVPS = true
		case "SPS":
			a.HasSPS = true
			if a.spsNAL == nil {
				start := i + sc
				end := nextNALStart(es, start+1)
				nal := es[start:end]
				for len(nal) > 0 && nal[len(nal)-1] == 0 {
					nal = nal[:len(nal)-1]
				}
				if len(nal) > 0 {
					a.spsNAL = append([]byte(nil), nal...)
				}
			}
		case "PPS":
			a.HasPPS = true
		}
		if isKey {
			key = true
		}
		i += sc - 1
	}
	return key
}

// nextNALStart finds where the NAL unit starting at from ends: the offset of
// the next Annex-B start code, or len(es) when the NAL runs to the end.
func nextNALStart(es []byte, from int) int {
	for j := from; j+3 <= len(es); j++ {
		if es[j] == 0 && es[j+1] == 0 {
			if es[j+2] == 1 {
				return j
			}
			if j+4 <= len(es) && es[j+2] == 0 && es[j+3] == 1 {
				return j
			}
		}
	}
	return len(es)
}

// nalName maps a NAL header byte to a short readable name, whether it is a key
// frame, and whether the header is even a valid NAL for the codec. PS start codes
// (0xBA, 0xE0...) all have their high bit set, so they are rejected here instead
// of being counted as video.
func nalName(codec string, b byte) (name string, key, ok bool) {
	if b&0x80 != 0 { // forbidden_zero_bit set: not a NAL header
		return "", false, false
	}
	if codec == "H.265" || codec == "HEVC" {
		switch t := (b >> 1) & 0x3F; {
		case t == 32:
			return "VPS", false, true
		case t == 33:
			return "SPS", false, true
		case t == 34:
			return "PPS", false, true
		case t == 35:
			return "AUD", false, true
		case t == 39 || t == 40:
			return "SEI", false, true
		case t >= 16 && t <= 23: // IRAP pictures: BLA/IDR/CRA
			switch t {
			case 19, 20:
				return "IDR", true, true
			case 21:
				return "CRA", true, true
			}
			return "IRAP", true, true
		case t <= 9: // non-IRAP VCL slice
			return "SLICE", false, true
		}
		return "", false, false
	}
	// H.264
	switch t := b & 0x1F; t {
	case 7:
		return "SPS", false, true
	case 8:
		return "PPS", false, true
	case 9:
		return "AUD", false, true
	case 6:
		return "SEI", false, true
	case 5:
		return "IDR", true, true
	case 1:
		return "SLICE", false, true
	}
	return "", false, false
}

// findings turns the analysis into the same kind of Problem the event panel
// already shows, so a defective stream is called out with a cause and not just a
// number. It avoids re-reporting what buildStream already said (sequence gaps,
// missing video) to keep the panel readable.
func (a *StreamAnalysis) findings(probs *[]Problem) {
	if a == nil {
		return
	}
	if a.VideoFrames > 0 && a.KeyFrames == 0 {
		*probs = append(*probs, Problem{Level: LevelWarn, Code: CodeNoKeyframe})
	}
	if a.VideoFrames > 0 && (!a.HasSPS || !a.HasPPS) {
		*probs = append(*probs, Problem{
			Level: LevelWarn, Code: CodeNoParamSets, Args: []any{a.HasVPS, a.HasSPS, a.HasPPS},
		})
	}
	if a.MaxGOP > 10*time.Second {
		*probs = append(*probs, Problem{
			Level: LevelInfo, Code: CodeStreamBigGOP, Args: []any{a.MaxGOP.Seconds()},
		})
	}
	if a.TSBackward > 0 {
		*probs = append(*probs, Problem{Level: LevelWarn, Code: CodeRTPTSBackward, Args: []any{a.TSBackward}})
	}
	if a.TSJump > 0 {
		*probs = append(*probs, Problem{
			Level: LevelInfo, Code: CodeRTPTSJump, Args: []any{a.TSJump, a.MaxTSStep},
		})
	}
	if a.DTSBack > 0 {
		*probs = append(*probs, Problem{Level: LevelWarn, Code: CodePSDTSBackward, Args: []any{a.DTSBack}})
	}
	if a.DTSJump > 0 {
		*probs = append(*probs, Problem{
			Level: LevelWarn, Code: CodePSDTSJump, Args: []any{a.DTSJump, a.MaxDTSJump.Seconds()},
		})
	}
	if a.MaxWallGap > time.Second {
		*probs = append(*probs, Problem{
			Level: LevelWarn, Code: CodeWallGap, Args: []any{a.MaxWallGap.Seconds()},
		})
	}
	if a.HasWall && a.WallSpan > 0 && a.TSSpan > 0 {
		rate := a.TSSpan.Seconds() / a.WallSpan.Seconds()
		if rate < 0.5 {
			*probs = append(*probs, Problem{
				Level: LevelWarn, Code: CodeRateSlow,
				Args: []any{a.TSSpan.Seconds(), a.WallSpan.Seconds(), rate},
			})
		} else if rate > 2 {
			*probs = append(*probs, Problem{
				Level: LevelWarn, Code: CodeRateFast,
				Args: []any{a.TSSpan.Seconds(), a.WallSpan.Seconds(), rate},
			})
		}
	}
	if a.PESNoPTS > 0 {
		*probs = append(*probs, Problem{
			Level: LevelWarn, Code: CodePSNoPTS, Args: []any{a.PESNoPTS, a.PES},
		})
	}
	if a.HasSPS && !a.SPSOK && a.VideoFrames > 0 {
		*probs = append(*probs, Problem{Level: LevelInfo, Code: CodeSPSParse})
	}
	if a.SPSOK && a.SPSFPS > 0 && a.MeasuredFPS > 0 {
		diff := a.SPSFPS - a.MeasuredFPS
		if diff < 0 {
			diff = -diff
		}
		if diff/a.SPSFPS > 0.25 {
			*probs = append(*probs, Problem{
				Level: LevelInfo, Code: CodeFPSMismatch, Args: []any{a.SPSFPS, a.MeasuredFPS},
			})
		}
	}
}
