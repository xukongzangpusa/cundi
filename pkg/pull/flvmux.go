// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package pull

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/abema/go-mp4"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h265"
)

// flvVideoCodec is the picture codec an RTSP or RTMP pull carries into FLV.
type flvVideoCodec int

const (
	flvVideoH264 flvVideoCodec = iota
	flvVideoH265
)

// flvAudioCodec is the sound codec a pull carries into FLV. Unlike MPEG-TS,
// FLV can carry G711, which most cameras use.
type flvAudioCodec int

const (
	flvAudioAAC flvAudioCodec = iota
	flvAudioMP3
	flvAudioALaw
	flvAudioMuLaw
)

const (
	flvTagAudio = 8
	flvTagVideo = 9

	// flvMaxTag is the largest payload a tag can describe with its 24-bit size.
	flvMaxTag = 1<<24 - 1
)

// flvVideoParams and flvAudioParams describe what a pull found before opening.
type flvVideoParams struct {
	Codec    flvVideoCodec
	SPS, PPS []byte
	VPS      []byte
}

type flvAudioParams struct {
	Codec    flvAudioCodec
	Config   []byte
	Channels int
	SampleHz int
}

// flvMuxer repackages access units into FLV for FFmpeg. RTSP and RTMP deliver
// compressed frames already; the muxer writes the FLV header, restores parameter
// sets on a random access unit, and writes one tag per access unit. FLV is used
// rather than MPEG-TS because TS cannot carry G711, which cameras commonly send.
type flvMuxer struct {
	mu sync.Mutex
	w  io.Writer

	started  bool
	hasVideo bool
	hasAudio bool

	vcodec    flvVideoCodec
	vseqSent  bool
	randomRef bool
	sps       []byte
	pps       []byte
	vps       []byte

	acodec    flvAudioCodec
	aseqSent  bool
	aacConfig []byte
	channels  int
	sampleHz  int

	// lastTS is the highest tag timestamp written so far. A live RTSP session
	// that reconnects starts its RTP clock over, so the muxer shifts following
	// tags forward instead of handing FFmpeg a backwards timestamp.
	lastTS int64
}

// resetForReconnect prepares the muxer for a fresh RTSP session on the same
// pipe: fresh sequence headers and a fresh keyframe let FFmpeg's decoder pick
// up the new bitstream without closing the player or losing its stream info.
// The FLV signature is written only once, and timestamps stay monotonic.
func (m *flvMuxer) resetForReconnect(video *flvVideoParams, audio *flvAudioParams) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if video != nil {
		if len(video.SPS) >= 4 {
			m.sps = video.SPS
		}
		if len(video.PPS) > 0 {
			m.pps = video.PPS
		}
		if len(video.VPS) > 0 {
			m.vps = video.VPS
		}
	}
	if audio != nil {
		if len(audio.Config) > 0 {
			m.aacConfig = audio.Config
		}
		if audio.SampleHz > 0 {
			m.sampleHz = audio.SampleHz
		}
		if audio.Channels > 0 {
			m.channels = audio.Channels
		}
	}
	m.vseqSent = false
	m.aseqSent = false
	m.randomRef = false
}

// newFLVMuxer builds the writer for the tracks a pull found. At least one of the
// two must be present. Nothing is written until the first access unit arrives:
// the pipe has no reader while the pull is still opening.
func newFLVMuxer(dst io.Writer, video *flvVideoParams, audio *flvAudioParams) *flvMuxer {
	m := &flvMuxer{w: dst}
	if video != nil {
		m.hasVideo = true
		m.vcodec = video.Codec
		m.sps, m.pps, m.vps = video.SPS, video.PPS, video.VPS
	}
	if audio != nil {
		m.hasAudio = true
		m.acodec = audio.Codec
		m.aacConfig = audio.Config
		m.channels = audio.Channels
		m.sampleHz = audio.SampleHz
	}
	return m
}

// writeH264 takes one access unit. hasDTS is false for RTSP, where the transport
// provides no decoding timestamp; the picture is then timed as if it had none.
// Parameter sets may arrive in the unit instead of the SDP; they are kept and
// restored in front of every keyframe.
func (m *flvMuxer) writeH264(au [][]byte, pts, dts int64, hasDTS bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.ensureHeader(); err != nil {
		return err
	}

	filtered := make([][]byte, 0, len(au)+2)
	key := false
	for _, nalu := range au {
		if len(nalu) == 0 {
			continue
		}
		switch h264.NALUType(nalu[0] & 0x1F) {
		case h264.NALUTypeSPS:
			m.sps = nalu
			continue
		case h264.NALUTypePPS:
			m.pps = nalu
			continue
		case h264.NALUTypeIDR:
			key = true
		}
		filtered = append(filtered, nalu)
	}
	if len(filtered) == 0 || len(m.sps) < 4 || len(m.pps) == 0 {
		return nil
	}
	if !key && !m.randomRef {
		return nil
	}
	if key {
		filtered = append([][]byte{m.sps, m.pps}, filtered...)
		m.randomRef = true
	}
	if !m.vseqSent {
		// The AVC sequence header still carries the 5-byte FLV video header:
		// frame type/codec, AVC packet type, and the 24-bit composition time.
		// Omitting the composition time shifts the decoder config by three bytes
		// and FFmpeg then fails to parse the stream.
		seq := append([]byte{0x17, 0x00, 0x00, 0x00, 0x00}, avcDecoderConfig(m.sps, m.pps)...)
		if err := m.writeTag(flvTagVideo, m.lastTS, seq); err != nil {
			return err
		}
		m.vseqSent = true
	}

	if !hasDTS {
		dts = pts
	}
	if dts > pts {
		dts = pts
	}
	body := make([]byte, 0, 8+len(filtered)*4)
	if key {
		body = append(body, 0x17)
	} else {
		body = append(body, 0x27)
	}
	body = append(body, 0x01)
	body = appendInt24(body, int(pts-dts)*1000/90000)
	for _, nalu := range filtered {
		body = binary.BigEndian.AppendUint32(body, uint32(len(nalu)))
		body = append(body, nalu...)
	}
	return m.writeTag(flvTagVideo, timestamp(dts), body)
}

// writeH265 is writeH264 for HEVC, carried with the enhanced-FLV header FFmpeg
// understands ("hvc1" with a four-byte NAL length).
func (m *flvMuxer) writeH265(au [][]byte, pts, dts int64, hasDTS bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.ensureHeader(); err != nil {
		return err
	}

	filtered := make([][]byte, 0, len(au)+3)
	random := false
	for _, nalu := range au {
		if len(nalu) == 0 {
			continue
		}
		switch h265.NALUType((nalu[0] >> 1) & 0x3F) {
		case h265.NALUType_VPS_NUT:
			m.vps = nalu
			continue
		case h265.NALUType_SPS_NUT:
			m.sps = nalu
			continue
		case h265.NALUType_PPS_NUT:
			m.pps = nalu
			continue
		}
		filtered = append(filtered, nalu)
	}
	if len(filtered) == 0 || len(m.vps) == 0 || len(m.sps) == 0 || len(m.pps) == 0 {
		return nil
	}
	random = h265.IsRandomAccess(filtered)
	if !random && !m.randomRef {
		return nil
	}
	if random {
		filtered = append([][]byte{m.vps, m.sps, m.pps}, filtered...)
		m.randomRef = true
	}
	if !m.vseqSent {
		hvcc, err := hevcDecoderConfig(m.vps, m.sps, m.pps)
		if err != nil {
			return err
		}
		seq := append([]byte{0x90, 'h', 'v', 'c', '1'}, hvcc...)
		if err := m.writeTag(flvTagVideo, m.lastTS, seq); err != nil {
			return err
		}
		m.vseqSent = true
	}

	if !hasDTS {
		dts = pts
	}
	if dts > pts {
		dts = pts
	}
	body := make([]byte, 0, 9+len(filtered)*4)
	if random {
		body = append(body, 0x91)
	} else {
		body = append(body, 0xA1)
	}
	body = append(body, 'h', 'v', 'c', '1')
	body = appendInt24(body, int(pts-dts)*1000/90000)
	for _, nalu := range filtered {
		body = binary.BigEndian.AppendUint32(body, uint32(len(nalu)))
		body = append(body, nalu...)
	}
	return m.writeTag(flvTagVideo, timestamp(dts), body)
}

// writeAAC writes AAC access units; pts is in the 90 kHz clock.
func (m *flvMuxer) writeAAC(aus [][]byte, pts int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.ensureHeader(); err != nil {
		return err
	}
	if !m.aseqSent {
		if len(m.aacConfig) == 0 {
			return nil
		}
		seq := append([]byte{0xAF, 0x00}, m.aacConfig...)
		if err := m.writeTag(flvTagAudio, m.lastTS, seq); err != nil {
			return err
		}
		m.aseqSent = true
	}
	for _, au := range aus {
		body := make([]byte, 0, 2+len(au))
		body = append(body, 0xAF, 0x01)
		body = append(body, au...)
		if err := m.writeTag(flvTagAudio, timestamp(pts), body); err != nil {
			return err
		}
	}
	return nil
}

// writeMP3 writes MPEG-1 audio frames; pts is in the 90 kHz clock.
func (m *flvMuxer) writeMP3(frames [][]byte, pts int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.ensureHeader(); err != nil {
		return err
	}
	for _, frame := range frames {
		body := make([]byte, 0, 1+len(frame))
		body = append(body, 0x2F) // MP3, 44 kHz, 16-bit, stereo
		body = append(body, frame...)
		if err := m.writeTag(flvTagAudio, timestamp(pts), body); err != nil {
			return err
		}
	}
	return nil
}

// writeG711 writes A-law or mu-law samples; pts is in the 90 kHz clock.
func (m *flvMuxer) writeG711(samples []byte, pts int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.ensureHeader(); err != nil {
		return err
	}
	body := make([]byte, 0, 1+len(samples))
	if m.acodec == flvAudioMuLaw {
		body = append(body, 0x82)
	} else {
		body = append(body, 0x72)
	}
	if m.channels > 1 {
		body[0] |= 0x01
	}
	body = append(body, samples...)
	return m.writeTag(flvTagAudio, timestamp(pts), body)
}

// ensureHeader writes the nine-byte signature and the audio/video flags once.
func (m *flvMuxer) ensureHeader() error {
	if m.started {
		return nil
	}
	var flags byte
	if m.hasAudio {
		flags |= 0x04
	}
	if m.hasVideo {
		flags |= 0x01
	}
	header := []byte{'F', 'L', 'V', 0x01, flags, 0x00, 0x00, 0x00, 0x09,
		0x00, 0x00, 0x00, 0x00} // signature, then PreviousTagSize0
	if _, err := m.w.Write(header); err != nil {
		return err
	}
	m.started = true
	return nil
}

// writeTag frames one audio or video payload. ts is milliseconds.
func (m *flvMuxer) writeTag(tagType byte, ts int64, data []byte) error {
	if len(data) > flvMaxTag {
		return fmt.Errorf("pull: FLV tag too large (%d bytes)", len(data))
	}
	if ts < 0 {
		ts = 0
	}
	// A reconnecting source restarts its RTP clock while the FLV pipe stays
	// open; never hand FFmpeg a timestamp earlier than a tag already written.
	if ts < m.lastTS {
		ts = m.lastTS
	}
	m.lastTS = ts
	var hdr [11]byte
	hdr[0] = tagType
	hdr[1] = byte(len(data) >> 16)
	hdr[2] = byte(len(data) >> 8)
	hdr[3] = byte(len(data))
	hdr[4] = byte(ts >> 16)
	hdr[5] = byte(ts >> 8)
	hdr[6] = byte(ts)
	hdr[7] = byte(ts >> 24)
	// StreamID stays zero.
	if _, err := m.w.Write(hdr[:]); err != nil {
		return err
	}
	if _, err := m.w.Write(data); err != nil {
		return err
	}
	var prev [4]byte
	binary.BigEndian.PutUint32(prev[:], uint32(11+len(data)))
	_, err := m.w.Write(prev[:])
	return err
}

// timestamp converts the 90 kHz clock to the milliseconds an FLV tag stores.
func timestamp(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v * 1000 / 90000
}

// avcDecoderConfig builds the AVCDecoderConfigurationRecord FFmpeg expects.
func avcDecoderConfig(sps, pps []byte) []byte {
	out := make([]byte, 0, 11+len(sps)+len(pps))
	out = append(out,
		1,      // configurationVersion
		sps[1], // AVCProfileIndication
		sps[2], // profile_compatibility
		sps[3], // AVCLevelIndication
		0xFF,   // reserved(6) + lengthSizeMinusOne(2) = 3
		0xE1,   // reserved(3) + numOfSequenceParameterSets(5) = 1
		byte(len(sps)>>8), byte(len(sps)),
	)
	out = append(out, sps...)
	out = append(out, 1, byte(len(pps)>>8), byte(len(pps)))
	out = append(out, pps...)
	return out
}

// hevcDecoderConfig builds the HEVCDecoderConfigurationRecord FFmpeg expects.
func hevcDecoderConfig(vps, sps, pps []byte) ([]byte, error) {
	var parsed h265.SPS
	if err := parsed.Unmarshal(sps); err != nil {
		return nil, fmt.Errorf("pull: parse H265 SPS failed: %w", err)
	}
	// The constraint indicators are read as raw bytes, so they must come from
	// the RBSP: an emulation-prevention 0x03 inside the profile/level region
	// would otherwise shift every following byte. The RBSP starts with the
	// 2-byte NAL header, then sps_video_parameter_set_id/max_sub_layers/nesting,
	// then profile_space/tier/profile_idc, four compatibility bytes, and only
	// then the six constraint bytes.
	rbsp := h264.EmulationPreventionRemove(sps)
	if len(rbsp) < 14 {
		return nil, fmt.Errorf("pull: H265 SPS too short (%d bytes)", len(rbsp))
	}
	box := &mp4.HvcC{
		ConfigurationVersion:        1,
		GeneralProfileIdc:           parsed.ProfileTierLevel.GeneralProfileIdc,
		GeneralProfileCompatibility: parsed.ProfileTierLevel.GeneralProfileCompatibilityFlag,
		GeneralConstraintIndicator: [6]uint8{
			rbsp[8], rbsp[9], rbsp[10], rbsp[11], rbsp[12], rbsp[13],
		},
		GeneralLevelIdc:      parsed.ProfileTierLevel.GeneralLevelIdc,
		Reserved1:            0b1111,
		Reserved2:            0b111111,
		Reserved3:            0b111111,
		ChromaFormatIdc:      uint8(parsed.ChromaFormatIdc),
		Reserved4:            0b11111,
		BitDepthLumaMinus8:   uint8(parsed.BitDepthLumaMinus8),
		Reserved5:            0b11111,
		BitDepthChromaMinus8: uint8(parsed.BitDepthChromaMinus8),
		NumTemporalLayers:    parsed.MaxSubLayersMinus1 + 1,
		TemporalIdNested:     boolToUint8(parsed.TemporalIDNestingFlag),
		LengthSizeMinusOne:   3,
		NumOfNaluArrays:      3,
		NaluArrays: []mp4.HEVCNaluArray{
			{NaluType: byte(h265.NALUType_VPS_NUT), NumNalus: 1,
				Nalus: []mp4.HEVCNalu{{Length: uint16(len(vps)), NALUnit: vps}}},
			{NaluType: byte(h265.NALUType_SPS_NUT), NumNalus: 1,
				Nalus: []mp4.HEVCNalu{{Length: uint16(len(sps)), NALUnit: sps}}},
			{NaluType: byte(h265.NALUType_PPS_NUT), NumNalus: 1,
				Nalus: []mp4.HEVCNalu{{Length: uint16(len(pps)), NALUnit: pps}}},
		},
	}
	var buf bytes.Buffer
	if _, err := mp4.Marshal(&buf, box, mp4.Context{}); err != nil {
		return nil, fmt.Errorf("pull: build H265 config failed: %w", err)
	}
	// Marshal writes the record alone, without the box size/type header, which is
	// what FLV wants: an hvcC header belongs to MP4, not to this tag. Stripping
	// eight bytes here cut off configurationVersion, profile and constraints and
	// left FFmpeg with an unparsable record ("no start code").
	if buf.Len() == 0 {
		return nil, errors.New("pull: H265 config is empty")
	}
	return buf.Bytes(), nil
}

// appendInt24 appends a signed 24-bit big-endian value.
func appendInt24(b []byte, v int) []byte {
	return append(b, byte(v>>16), byte(v>>8), byte(v))
}

// boolToUint8 is the one-bit encoding mp4 boxes expect.
func boolToUint8(v bool) uint8 {
	if v {
		return 1
	}
	return 0
}
