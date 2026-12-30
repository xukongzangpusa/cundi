// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

// Package capture turns a packet capture written by Wireshark or tcpdump into
// the continuous MPEG-PS byte stream FFmpeg can demux, so a GB28181 recording
// can be played straight from the file it was saved in.
//
// The bytes are not copied into a new container: the RTP payloads of the
// capture are the PS stream the sender put on the wire, so concatenating them
// in capture order reproduces that stream. The package also reports what the
// capture holds and what is wrong with it, which the event panel shows beside
// the picture instead of leaving a silent black window.
package capture

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Kind is the capture file format.
type Kind string

const (
	KindUnknown   Kind = ""
	KindPCAP      Kind = "pcap"
	KindPCAPNG    Kind = "pcapng"
	KindRTPDump   Kind = "rtpdump"
	KindSugarDump Kind = "sugardump"
	KindPS        Kind = "ps"
)

// Level is how a problem affects playback.
type Level int

const (
	// LevelInfo is worth telling the operator but does not spoil playback.
	LevelInfo Level = iota
	// LevelWarn marks a capture that plays with a visible defect, such as a
	// recording that starts mid-stream.
	LevelWarn
	// LevelError marks a capture that cannot play at all.
	LevelError
)

// Problem is one finding about a capture. Code is an i18n key the event panel
// resolves; Args fill its placeholders. The package never carries UI wording.
type Problem struct {
	Level Level
	Code  string
	Args  []any
}

// Problem codes.
const (
	CodeTooLarge        = "capture.tooLarge"
	CodeNoRTP           = "capture.noRtp"
	CodeNotPS           = "capture.notPs"
	CodeMidStream       = "capture.midStream"
	CodeGaps            = "capture.gaps"
	CodeMultiSSRC       = "capture.multiSsrc"
	CodePSMMissing      = "capture.psmMissing"
	CodeAudioUnknown    = "capture.audioUnknown"
	CodeLinkUnsupported = "capture.linkUnsupported"
	CodeTruncated       = "capture.truncated"
	CodeTCPGap          = "capture.tcpGap"
	CodeTCPResync       = "capture.tcpResync"
	CodeNoVideo         = "capture.noVideo"
	CodeRTPVideoDamaged = "capture.rtpVideoDamaged"

	// Deeper stream-analysis findings (RTP / PS / elementary-stream layers).
	CodeNoKeyframe    = "capture.noKeyframe"
	CodeNoParamSets   = "capture.noParamSets"
	CodeStreamBigGOP  = "capture.bigGop"
	CodeRTPTSBackward = "capture.rtpTsBack"
	CodeRTPTSJump     = "capture.rtpTsJump"
	CodePSDTSBackward = "capture.psDtsBack"
	CodePSDTSJump     = "capture.psDtsJump"
	CodePSNoPTS       = "capture.psNoPts"

	// Signalling and stream-parameter findings.
	CodeSIPNoMedia      = "capture.sipNoMedia"
	CodeSDPSSRCMismatch = "capture.sdpSsrcMismatch"
	CodeFPSMismatch     = "capture.fpsMismatch"
	CodeSPSParse        = "capture.spsParse"
	CodeWallGap         = "capture.wallGap"
	CodeRateSlow        = "capture.rateSlow"
	CodeRateFast        = "capture.rateFast"
)

// StreamInfo is one RTP stream (one SSRC) the capture carries.
type StreamInfo struct {
	SSRC        uint32
	Packets     int
	Bytes       int64
	PayloadType uint8
	// SrcPort and DstPort are the UDP ports of the stream's first packet, so
	// the event panel can show what was captured beside what SDP negotiated.
	SrcPort int
	DstPort int
	// Primary is a PS stream that is actually played.
	Primary bool
}

// Info is the result of reading a capture: what it holds, what can be played
// and what is wrong with it.
type Info struct {
	Kind       Kind
	Path       string
	Size       int64
	Packets    int
	RTPPackets int
	UDPPackets int
	TCPPackets int
	Streams    []StreamInfo
	VideoCodec string
	AudioCodec string
	Duration   time.Duration
	TrimBytes  int64
	Problems   []Problem
	// Analysis is the three-layer RTP / MPEG-PS / elementary-stream breakdown of
	// the primary playable stream. Nil when no stream was playable.
	Analysis *StreamAnalysis
	// SIPEvents are the SIP messages found in the capture, in capture order.
	SIPEvents []SIPEvent
	// Playable reports whether at least one PS stream was found.
	Playable bool
}

// Error is a capture that cannot be played. Info still carries the findings, so
// the caller can localize the reason instead of showing a generic failure, and
// Err names the sentinel cause for errors.Is / errors.As.
type Error struct {
	Info *Info
	Err  error
	Why  string
}

func (e *Error) Error() string { return e.Why }
func (e *Error) Unwrap() error { return e.Err }

// Errors this package answers. Callers can map them to localized UI text.
var (
	ErrNotCapture  = errors.New("capture: not a recognized capture file (pcap / pcapng / rtpdump)")
	ErrClosed      = errors.New("capture: playback closed")
	ErrMalformed   = errors.New("capture: malformed capture file")
	ErrUnreadable  = errors.New("capture: cannot read capture file")
	ErrTooLarge    = errors.New("capture: file exceeds the 1 GiB playback limit")
	ErrNoRTP       = errors.New("capture: no RTP media stream")
	ErrNotPlayable = errors.New("capture: RTP payload is not playable PS or H.264/H.265")
)

// maxCaptureSize bounds what Open will load. A capture is held in memory while
// it plays, so an oversized one is refused with a sentence instead of a swap
// storm.
const maxCaptureSize = 1 << 30

// mediaScans bounds the bytes scanned for PS markers while the file is
// classified. A capture that starts mid-GOP keeps its first pack header tens of
// kilobytes in, so a small window would misread a valid file as non-PS.
const mediaScanBudget = 1 << 20

// codecScanBudget bounds the bytes concatenated to read the PSM and the video
// elementary stream's parameter sets.
const codecScanBudget = 4 << 20

// psPackStart is the MPEG-PS pack header. Its presence is what tells a PS
// transport stream apart from a bare H.264/H.265 RTP payload.
var psPackStart = []byte{0x00, 0x00, 0x01, 0xBA}

// IsCaptureFile reports whether a path names a capture this package opens. The
// extension is the only signal available before the file is read, and the file
// picker and the wall both need it without touching the disk.
func IsCaptureFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pcap", ".cap", ".pcapng", ".rtp", ".ps":
		return true
	}
	return false
}

// SniffFile reports whether the file at path is a capture this package can open,
// reading only its head. The extension gets a file in the door; content is what
// decides, so a renamed or extensionless capture - a Sugar dump written without
// an extension, say - still opens and plays instead of being handed to FFmpeg as
// a raw container it cannot demux.
func SniffFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 32)
	n, _ := io.ReadFull(f, head)
	if n < 12 {
		return false
	}
	_, err = sniff(head[:n])
	return err == nil
}

// KindOf names the format an extension promises. The content still decides:
// Open sniffs the bytes.
func KindOf(path string) Kind {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pcap", ".cap":
		return KindPCAP
	case ".pcapng":
		return KindPCAPNG
	case ".rtp":
		return KindRTPDump
	case ".ps":
		return KindPS
	}
	return KindUnknown
}

// sniff reads the magic at the head of a capture.
func sniff(data []byte) (Kind, error) {
	switch {
	case len(data) >= 24 && (bytes.Equal(data[:4], []byte{0xD4, 0xC3, 0xB2, 0xA1}) ||
		bytes.Equal(data[:4], []byte{0xA1, 0xB2, 0xC3, 0xD4}) ||
		bytes.Equal(data[:4], []byte{0x4D, 0x3C, 0xB2, 0xA1}) ||
		bytes.Equal(data[:4], []byte{0xA1, 0xB2, 0x3C, 0x4D})):
		return KindPCAP, nil
	case len(data) >= 12 && bytes.Equal(data[:4], []byte{0x0A, 0x0D, 0x0D, 0x0A}):
		return KindPCAPNG, nil
	case bytes.HasPrefix(data, []byte("#!rtpplay")):
		return KindRTPDump, nil
	case isSugarDump(data):
		return KindSugarDump, nil
	case len(data) >= 4 && bytes.Equal(data[:4], psPackStart):
		return KindPS, nil
	}
	return KindUnknown, ErrNotCapture
}

// frame is one RTP payload selected for playback, with where its useful bytes
// begin (skip drops the head that precedes the first PS pack header).
type frame struct {
	ssrc    uint32
	seq     uint16
	ts      uint32
	payload []byte
	skip    int
	wall    int64
	hasWall bool
}

// Stream is the byte stream handed to player.OpenSource. Read yields the
// concatenated RTP payloads of the capture in order, which is the MPEG-PS
// stream the sender produced.
type Stream struct {
	format  string
	useWall bool // bare H.264/H.265 clock from capture timestamps, not RTP ts
	info    *Info
	// start is the media time of the first frame this stream will read: zero
	// when it begins at the recording's first pack header, and the key frame's
	// own time after OpenFrom moved the start.
	start time.Duration
	// paramSets caches the VPS/SPS/PPS NAL units extracted at open time, so
	// a seek to a key frame can prepend them without rewinding far back.
	paramSets []byte

	mu     sync.Mutex
	frames []frame
	next   int
	cur    []byte
	closed bool
}

// Format is the FFmpeg demuxer that understands the bytes Read yields.
func (s *Stream) Format() string { return s.format }

// Info is what the capture held when it was opened.
func (s *Stream) Info() *Info { return s.info }

// Read hands the captured PS bytes to FFmpeg, one frame at a time.
func (s *Stream) Read(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, ErrClosed
	}
	for len(s.cur) == 0 {
		if s.next >= len(s.frames) {
			return 0, io.EOF
		}
		f := s.frames[s.next]
		s.next++
		if f.skip < 0 || f.skip >= len(f.payload) {
			continue
		}
		s.cur = f.payload[f.skip:]
	}
	n := copy(p, s.cur)
	s.cur = s.cur[n:]
	return n, nil
}

// Close releases the capture. It is safe to call twice and from inside a read.
func (s *Stream) Close() error {
	s.mu.Lock()
	s.closed = true
	s.frames = nil
	s.cur = nil
	s.mu.Unlock()
	return nil
}

// Start is the media time of the first frame this stream will read: zero when
// it begins at the recording's first pack header, and the key frame's own time
// after OpenFrom moved the start. The transport adds it to the decoder's
// position so the clock stays the recording's, not the piece's.
func (s *Stream) Start() time.Duration { return s.start }

// Open reads a capture from its beginning, reports what it holds, and returns
// the stream that yields its PS bytes. A capture without a playable stream
// answers *Error with the Info attached, so the caller can name every finding.
func Open(path string) (*Stream, *Info, error) { return OpenFrom(path, 0) }

// OpenFrom reads a capture and starts it at the key frame nearest before at.
// A PS stream cannot be entered anywhere else: a picture decoded from a P-frame
// whose references were skipped is garbage until the next I-frame arrives, so
// the start is pulled back to one. Start names where that is, and a capture
// with no key frame at all (a recording stitched from slices) falls back to its
// beginning.
func OpenFrom(path string, at time.Duration) (*Stream, *Info, error) {
	s, info, err := open(path)
	if err != nil || s == nil || at <= 0 {
		return s, info, err
	}
	s.seekTo(at)
	return s, info, nil
}

func open(path string) (*Stream, *Info, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrUnreadable, err)
	}
	if fi.Size() > maxCaptureSize {
		info := &Info{Path: path, Size: fi.Size(), Problems: []Problem{{
			Level: LevelError, Code: CodeTooLarge, Args: []any{humanSize(fi.Size())},
		}}}
		return nil, info, &Error{Info: info, Err: ErrTooLarge, Why: ErrTooLarge.Error()}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrUnreadable, err)
	}

	info := &Info{Path: path, Size: int64(len(data))}
	kind, err := sniff(data)
	if err != nil {
		return nil, info, err
	}
	info.Kind = kind

	var records []record
	switch kind {
	case KindPCAP:
		records, err = parsePCAP(data, info)
	case KindPCAPNG:
		records, err = parsePCAPNG(data, info)
	case KindRTPDump:
		records, err = parseRTPDump(data, info)
	case KindSugarDump:
		records, err = parseSugarDump(data, info)
	case KindPS:
		return openPS(data, info)
	}
	if err != nil {
		return nil, info, err
	}
	info.Packets = len(records)

	frames := extractFrames(records, info, &info.Problems)
	info.RTPPackets = len(frames)
	if info.RTPPackets == 0 {
		correlateSDP(info, &info.Problems)
		info.Problems = append(info.Problems, Problem{
			Level: LevelError, Code: CodeNoRTP,
			Args: []any{info.Packets, info.UDPPackets, info.TCPPackets},
		})
		return nil, info, &Error{Info: info, Err: ErrNoRTP, Why: ErrNoRTP.Error()}
	}

	playFrames, format, ok := buildStream(frames, info, &info.Problems)
	if !ok {
		return nil, info, &Error{Info: info, Err: ErrNotPlayable, Why: ErrNotPlayable.Error()}
	}
	info.Playable = true
	correlateSDP(info, &info.Problems)

	sort.SliceStable(playFrames, func(i, j int) bool { return playFrames[i].order < playFrames[j].order })
	out := make([]frame, 0, len(playFrames))
	for _, f := range playFrames {
		out = append(out, frame{ssrc: f.ssrc, seq: f.seq, ts: f.ts, payload: f.payload, skip: f.skip, wall: f.wall, hasWall: f.hasWall})
	}
	if info.TrimBytes > 0 && info.Kind != KindRTPDump {
		info.Problems = append(info.Problems, Problem{
			Level: LevelWarn, Code: CodeMidStream, Args: []any{info.TrimBytes},
		})
	}

	return &Stream{
		format:    format,
		useWall:   format == "hevc" || format == "h264",
		info:      info,
		paramSets: extractParamSets(out),
		frames:  out,
	}, info, nil
}

// openPS reads a raw MPEG-PS file (not a capture of RTP packets): the bytes
// are the PS stream itself. parsePSData splits it into PES frames with
// timestamps, fixBrokenFirstGOP drops a broken first GOP if present, and the
// stream yields the fixed frames so seeking works per-frame.
func openPS(data []byte, info *Info) (*Stream, *Info, error) {
	frames := parsePSData(data)
	if len(frames) == 0 {
		frames = []playFrame{{payload: data, skip: 0}}
	}
	frames, trimmed := fixBrokenFirstGOP(frames)
	info.TrimBytes += trimmed
	video, audio, hasPSM, hasVideo, hasAudio := inspectPS(frames)
	info.VideoCodec, info.AudioCodec = video, audio
	if hasAudio && audio == "" {
		code := CodeAudioUnknown
		if !hasPSM {
			code = CodePSMMissing
		}
		info.Problems = append(info.Problems, Problem{Level: LevelWarn, Code: code})
	}
	if !hasVideo {
		info.Problems = append(info.Problems, Problem{Level: LevelWarn, Code: CodeNoVideo})
	}
	info.Playable = true
	info.RTPPackets = len(frames)
	info.Duration = durationFrom(frames)
	correlateSDP(info, &info.Problems)
	out := make([]frame, 0, len(frames))
	for _, f := range frames {
		out = append(out, frame{ts: f.ts, payload: f.payload, skip: f.skip})
	}
	return &Stream{format: "mpeg", info: info, paramSets: extractParamSets(out), frames: out}, info, nil
}

// humanSize renders a byte count the way the event lines read it.
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}
