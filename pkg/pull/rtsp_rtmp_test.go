// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package pull

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/asticode/go-astiav"
	"github.com/bluenviron/gortmplib"
	gcodecs "github.com/bluenviron/gortmplib/pkg/codecs"
	"github.com/bluenviron/gortsplib/v5"
	"github.com/bluenviron/gortsplib/v5/pkg/base"
	"github.com/bluenviron/gortsplib/v5/pkg/description"
	"github.com/bluenviron/gortsplib/v5/pkg/format"
	"github.com/bluenviron/gortsplib/v5/pkg/format/rtph264"
	"github.com/bluenviron/gortsplib/v5/pkg/format/rtph265"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
	"github.com/pion/rtp"
)

// testSPS and testPPS come from a real 1920x1080 baseline stream (as mediamtx's
// test fixtures use); testIDR is one slice of a keyframe.
var (
	testSPS = []byte{
		0x67, 0x42, 0xc0, 0x28, 0xd9, 0x00, 0x78, 0x02,
		0x27, 0xe5, 0x84, 0x00, 0x00, 0x03, 0x00, 0x04,
		0x00, 0x00, 0x03, 0x00, 0xf0, 0x3c, 0x60, 0xc9, 0x20,
	}
	testPPS = []byte{0x08, 0x06, 0x07, 0x08}
	testIDR = []byte{0x65, 0x88, 0x84, 0x00, 0x21, 0xff, 0xee, 0x3c}
)

// testHEVC* come from a real 64x64 x265 keyframe, so FFmpeg sees the same
// profile, level and slice headers a camera's H265 carries.
var (
	testHEVCVPS = []byte{
		0x40, 0x01, 0x0c, 0x01, 0xff, 0xff, 0x01, 0x60,
		0x00, 0x00, 0x03, 0x00, 0x90, 0x00, 0x00, 0x03,
		0x00, 0x00, 0x03, 0x00, 0x1e, 0x95, 0x98, 0x09,
	}
	testHEVCSPS = []byte{
		0x42, 0x01, 0x01, 0x01, 0x60, 0x00, 0x00, 0x03,
		0x00, 0x90, 0x00, 0x00, 0x03, 0x00, 0x00, 0x03,
		0x00, 0x1e, 0xa0, 0x20, 0x81, 0x05, 0x96, 0x56,
		0x69, 0x24, 0xca, 0xf0, 0x16, 0x80, 0x80, 0x00,
		0x00, 0x03, 0x00, 0x80, 0x00, 0x00, 0x03, 0x02,
		0x84,
	}
	testHEVCPPS = []byte{0x44, 0x01, 0xc1, 0x72, 0xb4, 0x22, 0x40}
	testHEVCIDR = []byte{
		0x28, 0x01, 0xaf, 0x06, 0x58, 0xfd, 0xfc, 0x56,
		0x9e, 0xe3, 0xec, 0x92, 0x2e, 0x2a, 0x21, 0xcb,
		0xc7, 0xbb, 0x77, 0xc3, 0xed, 0xb7, 0x45, 0xc5,
		0xaf, 0xeb, 0xfc, 0xf0, 0xc2, 0x27, 0x6a, 0x05,
		0xa1, 0x38, 0x94, 0x7b, 0xaa, 0xb2, 0x91, 0xe1,
		0x1a, 0x7d, 0xfe, 0x80, 0xcb, 0xe5, 0xc8, 0x76,
		0x5c, 0x34, 0x88, 0xe1, 0x0e, 0x7d, 0x0e, 0xbe,
		0x9a, 0x60, 0xb4, 0xdb, 0x6a, 0xf5, 0x98, 0xbd,
		0x30, 0x77, 0x7b, 0x0d, 0xc6, 0x2f, 0x61, 0xf2,
		0xa7, 0x70, 0x08, 0x9e, 0x1f, 0x7f, 0xf4, 0xc6,
		0xb9, 0x20, 0x10, 0x97, 0x19, 0xca, 0x1c, 0xf4,
		0xa5, 0x23, 0x77, 0x1e, 0x40, 0xd4, 0x15, 0xb6,
		0xe6, 0xf7, 0xdc, 0x87, 0x98, 0x23, 0x9c, 0xa0,
		0x58, 0x67, 0x52, 0x98, 0x7f, 0x1f, 0xd8, 0xb1,
		0xc0, 0x85, 0x50, 0x2e, 0xcc, 0xc8, 0xd5, 0x29,
		0x24, 0x74, 0x40, 0x23, 0x3d, 0xe8, 0xe0, 0xb9,
		0x55,
	}
)

// testMP3Frame is one MPEG-1 Layer III frame (the encoder's Xing header frame),
// which is what the RTMP writer accepts and the reader hands back.
var testMP3Frame = []byte{
	0xff, 0xfb, 0x50, 0xc0, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x49, 0x6e, 0x66,
	0x6f, 0x00, 0x00, 0x00, 0x0f, 0x00, 0x00, 0x00,
	0x4e, 0x00, 0x00, 0x40, 0x7c, 0x00, 0x06, 0x09,
	0x0c, 0x10, 0x10, 0x13, 0x16, 0x19, 0x1d, 0x1d,
	0x20, 0x23, 0x26, 0x26, 0x2a, 0x2d, 0x30, 0x33,
	0x33, 0x37, 0x3a, 0x3d, 0x3d, 0x40, 0x44, 0x47,
	0x4a, 0x4a, 0x4d, 0x50, 0x54, 0x54, 0x57, 0x5a,
	0x5d, 0x61, 0x61, 0x64, 0x67, 0x6a, 0x6a, 0x6e,
	0x71, 0x74, 0x77, 0x77, 0x7b, 0x7e, 0x81, 0x84,
	0x84, 0x88, 0x8b, 0x8e, 0x8e, 0x91, 0x95, 0x98,
	0x9b, 0x9b, 0x9e, 0xa2, 0xa5, 0xa5, 0xa8, 0xab,
	0xae, 0xb2, 0xb2, 0xb5, 0xb8, 0xbb, 0xbb, 0xbf,
	0xc2, 0xc5, 0xc8, 0xc8, 0xcc, 0xcf, 0xd2, 0xd2,
	0xd5, 0xd9, 0xdc, 0xdf, 0xdf, 0xe2, 0xe6, 0xe9,
	0xe9, 0xec, 0xef, 0xf3, 0xf6, 0xf6, 0xf9, 0xfc,
	0xff, 0x00, 0x00, 0x00, 0x00, 0x4c, 0x61, 0x76,
	0x63, 0x36, 0x33, 0x2e, 0x31, 0x2e, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x24, 0x04, 0x38, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x40, 0x7c, 0x51, 0x40, 0xea,
	0x29, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
}

// TestFLVMuxerAVCSequenceHeader pins the five-byte video header on the AVC
// sequence tag. FFmpeg reads the 24-bit composition time even on that tag; a
// missing field shifts the decoder config three bytes and the stream no longer
// demuxes ("Stream not found").
func TestFLVMuxerAVCSequenceHeader(t *testing.T) {
	var buf bytes.Buffer
	m := newFLVMuxer(&buf, &flvVideoParams{Codec: flvVideoH264, SPS: testSPS, PPS: testPPS}, nil)
	if err := m.writeH264([][]byte{testSPS, testPPS, testIDR}, 0, 0, false); err != nil {
		t.Fatal(err)
	}
	tags := parseFLV(t, buf.Bytes())
	if len(tags) == 0 || tags[0].typ != flvTagVideo {
		t.Fatalf("first tag is not video: %+v", tags)
	}
	seq := tags[0].data
	want := []byte{0x17, 0x00, 0x00, 0x00, 0x00, avcDecoderConfig(testSPS, testPPS)[0]}
	if len(seq) < len(want) || !bytes.Equal(seq[:len(want)], want) {
		t.Fatalf("AVC sequence header = %x, want prefix %x", seq, want)
	}
	// The config record itself must start right after the five-byte header.
	if cfg := avcDecoderConfig(testSPS, testPPS); !bytes.Equal(seq[5:], cfg) {
		t.Fatalf("decoder config = %x, want %x", seq[5:], cfg)
	}
}

// TestRTSPTarget checks the configured default, the per-address override and
// rtsps's TLS constraint, and that the transport parameter is removed before
// the address reaches the server.
func TestRTSPTarget(t *testing.T) {
	cases := []struct {
		in       string
		fallback string
		udp      bool
		want     string
	}{
		{"rtsp://cam/live", "", false, "rtsp://cam/live"},
		{"rtsp://cam/live", "tcp", false, "rtsp://cam/live"},
		{"rtsp://cam/live", "udp", true, "rtsp://cam/live"},
		{"rtsp://cam/live?transport=udp", "", true, "rtsp://cam/live"},
		{"rtsp://cam/live?transport=udp", "tcp", true, "rtsp://cam/live"},
		{"rtsp://cam/live?transport=TCP", "udp", false, "rtsp://cam/live"},
		{"rtsp://cam/live?channel=1&transport=UDP&subtype=1", "tcp", true, "rtsp://cam/live?channel=1&subtype=1"},
		{"rtsps://cam/live", "udp", false, "rtsps://cam/live"},
		{"rtsps://cam/live?transport=udp", "udp", false, "rtsps://cam/live"},
	}
	for _, tc := range cases {
		got, proto, err := rtspTarget(tc.in, tc.fallback)
		if err != nil {
			t.Fatalf("rtspTarget(%q, %q): %v", tc.in, tc.fallback, err)
		}
		if (proto == gortsplib.ProtocolUDP) != tc.udp {
			t.Errorf("rtspTarget(%q, %q) udp = %v, want %v", tc.in, tc.fallback, proto == gortsplib.ProtocolUDP, tc.udp)
		}
		if got != tc.want {
			t.Errorf("rtspTarget(%q, %q) = %q, want %q", tc.in, tc.fallback, got, tc.want)
		}
	}
	if _, _, err := rtspTarget("http://cam/live", "tcp"); err == nil {
		t.Error("rtspTarget accepted an HTTP address")
	}
}

// TestWithRTSPTransport pins the pull option normalization so a configuration
// value can be handed straight through from pkg/conf.
func TestWithRTSPTransport(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"", "tcp"},
		{"tcp", "tcp"},
		{" UDP ", "udp"},
		{"HTTP", "tcp"},
	} {
		var o Options
		WithRTSPTransport(tc.in)(&o)
		if o.RTSPTransport != tc.want {
			t.Errorf("WithRTSPTransport(%q) = %q, want %q", tc.in, o.RTSPTransport, tc.want)
		}
	}
}

// TestRTMPTarget checks RTMP addresses get the ports the servers listen on and
// are rewritten into gortmplib's app-path form: the first path segment is the
// app and the rest is the stream key, because the library plays the fragment
// and would otherwise play an empty name.
func TestRTMPTarget(t *testing.T) {
	cases := []struct {
		in       string
		host     string
		path     string
		fragment string
		rawQuery string
	}{
		{"rtmp://cam/live/test", "cam:1935", "/live", "test", ""},
		{"rtmp://cam:30355/live/key?expired=1", "cam:30355", "/live", "key?expired=1", ""},
		{"rtmp://cam/live?token=1", "cam:1935", "/live", "", "token=1"},
		{"rtmp://cam/app/a/b", "cam:1935", "/app", "a/b", ""},
		{"rtmp://cam/live#key?expired=1", "cam:1935", "/live", "key?expired=1", ""},
		{"rtmps://cam/live", "cam:1936", "/live", "", ""},
	}
	for _, tc := range cases {
		u, err := rtmpTarget(tc.in)
		if err != nil {
			t.Fatalf("rtmpTarget(%q): %v", tc.in, err)
		}
		if u.Host != tc.host || u.Path != tc.path || u.Fragment != tc.fragment || u.RawQuery != tc.rawQuery {
			t.Errorf("rtmpTarget(%q) = host %q path %q fragment %q query %q, want %q %q %q %q",
				tc.in, u.Host, u.Path, u.Fragment, u.RawQuery, tc.host, tc.path, tc.fragment, tc.rawQuery)
		}
	}
	if _, err := rtmpTarget("rtsp://cam/live"); err == nil {
		t.Error("rtmpTarget accepted an RTSP address")
	}
}

// TestFLVMuxerG711ReadableByFFmpeg is the check that matters for the man who
// refused to lose the sound: FFmpeg itself must open our FLV and find A-law
// audio, not a private data stream it cannot play.
func TestFLVMuxerG711ReadableByFFmpeg(t *testing.T) {
	path := filepath.Join(t.TempDir(), "g711.flv")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	m := newFLVMuxer(f, nil, &flvAudioParams{Codec: flvAudioALaw, Channels: 1, SampleHz: 8000})
	for i := 0; i < 25; i++ {
		if err := m.writeG711(bytes.Repeat([]byte{0xD5}, 160), int64(i)*1800); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	fc := astiav.AllocFormatContext()
	defer fc.Free()
	if err := fc.OpenInput(path, nil, nil); err != nil {
		t.Fatalf("OpenInput: %v", err)
	}
	defer fc.CloseInput()
	if err := fc.FindStreamInfo(nil); err != nil {
		t.Fatalf("FindStreamInfo: %v", err)
	}
	for _, s := range fc.Streams() {
		p := s.CodecParameters()
		if p.MediaType() != astiav.MediaTypeAudio {
			continue
		}
		if p.CodecID() != astiav.CodecIDPcmAlaw {
			t.Fatalf("audio codec = %v, want pcm_alaw", p.CodecID())
		}
		if p.SampleRate() != 8000 {
			t.Fatalf("audio rate = %d, want 8000", p.SampleRate())
		}
		return
	}
	t.Fatal("FFmpeg found no audio stream in the FLV")
}

// TestFLVMuxerWritesH264 checks a keyframe reaches the writer as FLV, with the
// parameter sets restored even when the access unit did not carry them.
func TestFLVMuxerWritesH264(t *testing.T) {
	var buf bytes.Buffer
	m := newFLVMuxer(&buf, &flvVideoParams{Codec: flvVideoH264, SPS: testSPS, PPS: testPPS}, nil)
	if err := m.writeH264([][]byte{testIDR}, 0, 0, false); err != nil {
		t.Fatal(err)
	}
	tags := parseFLV(t, buf.Bytes())
	if len(tags) < 2 {
		t.Fatalf("tags = %d, want a sequence header and a frame", len(tags))
	}
	if tags[0].typ != flvTagVideo || tags[0].data[0] != 0x17 || tags[0].data[1] != 0x00 {
		t.Fatalf("first tag is not an AVC sequence header: %x", tags[0].data[:2])
	}
	if tags[1].typ != flvTagVideo || tags[1].data[0] != 0x17 || tags[1].data[1] != 0x01 {
		t.Fatalf("second tag is not an AVC keyframe: %x", tags[1].data[:2])
	}
}

// TestFLVMuxerWritesH265 pins the enhanced-FLV HEVC layout FFmpeg expects: the
// sequence tag carries the hvcC record itself, with configurationVersion first
// and the six constraint bytes after the compatibility flags; the coded tag
// carries length-prefixed NAL units in front of the access unit.
func TestFLVMuxerWritesH265(t *testing.T) {
	var buf bytes.Buffer
	m := newFLVMuxer(&buf, &flvVideoParams{
		Codec: flvVideoH265, VPS: testHEVCVPS, SPS: testHEVCSPS, PPS: testHEVCPPS,
	}, nil)
	if err := m.writeH265([][]byte{testHEVCIDR}, 0, 0, false); err != nil {
		t.Fatal(err)
	}
	tags := parseFLV(t, buf.Bytes())
	if len(tags) < 2 {
		t.Fatalf("tags = %d, want a sequence header and a frame", len(tags))
	}
	// 1: configurationVersion, 1: Main profile, 0x60000000 compatibility,
	// 0x900000000000 constraints (progressive, frame-only), 0x1e level 1.0.
	want := []byte{
		0x90, 'h', 'v', 'c', '1',
		0x01, 0x01, 0x60, 0x00, 0x00, 0x00, 0x90, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1e,
	}
	if !bytes.HasPrefix(tags[0].data, want) {
		t.Fatalf("HEVC sequence header = %x, want prefix %x", tags[0].data, want)
	}
	seqNalus := tags[0].data[5+23:]
	if len(seqNalus) == 0 || seqNalus[0] != 0x20 || !bytes.Equal(seqNalus[5:5+len(testHEVCVPS)], testHEVCVPS) {
		t.Fatalf("hvcC does not start with the VPS array: %x", seqNalus)
	}
	frame := tags[1].data
	if frame[0] != 0x91 || string(frame[1:5]) != "hvc1" {
		t.Fatalf("second tag is not an HEVC keyframe: %x", frame[:5])
	}
	if got := binary.BigEndian.Uint32(frame[8:12]); got != uint32(len(testHEVCVPS)) {
		t.Fatalf("first NAL length = %d, want the VPS (%d)", got, len(testHEVCVPS))
	}
}

// TestFLVMuxerH265ReadableByFFmpeg is the H265 counterpart of the G711 check:
// FFmpeg must open our FLV, read the decoder configuration from the sequence
// tag and decode pictures. A record truncated by eight bytes (the box header
// that mp4.Marshal never writes) leaves FFmpeg with a 0x0 stream and no frames.
func TestFLVMuxerH265ReadableByFFmpeg(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h265.flv")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	m := newFLVMuxer(f, &flvVideoParams{
		Codec: flvVideoH265, VPS: testHEVCVPS, SPS: testHEVCSPS, PPS: testHEVCPPS,
	}, nil)
	for i := 0; i < 25; i++ {
		if err := m.writeH265([][]byte{testHEVCIDR}, int64(i)*18000, 0, false); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	width, height, frames := readVideoStream(t, path, astiav.CodecIDHevc)
	if width != 64 || height != 64 {
		t.Fatalf("video size = %dx%d, want 64x64", width, height)
	}
	if frames == 0 {
		t.Fatal("FFmpeg decoded no HEVC picture from the FLV")
	}
}

// readVideoStream opens a file with FFmpeg, checks the first video stream's
// codec and decodes up to ten pictures from it.
func readVideoStream(t *testing.T, path string, want astiav.CodecID) (int, int, int) {
	t.Helper()
	fc := astiav.AllocFormatContext()
	defer fc.Free()
	if err := fc.OpenInput(path, nil, nil); err != nil {
		t.Fatalf("OpenInput: %v", err)
	}
	defer fc.CloseInput()
	if err := fc.FindStreamInfo(nil); err != nil {
		t.Fatalf("FindStreamInfo: %v", err)
	}
	var stream *astiav.Stream
	for _, s := range fc.Streams() {
		if s.CodecParameters().MediaType() == astiav.MediaTypeVideo {
			stream = s
			break
		}
	}
	if stream == nil {
		t.Fatal("FFmpeg found no video stream")
	}
	params := stream.CodecParameters()
	if params.CodecID() != want {
		t.Fatalf("video codec = %v, want %v", params.CodecID(), want)
	}
	codec := astiav.FindDecoder(params.CodecID())
	if codec == nil {
		t.Fatalf("no decoder for %v", params.CodecID())
	}
	cc := astiav.AllocCodecContext(codec)
	defer cc.Free()
	if err := cc.FromCodecParameters(params); err != nil {
		t.Fatalf("FromCodecParameters: %v", err)
	}
	if err := cc.Open(codec, nil); err != nil {
		t.Fatalf("Open decoder: %v", err)
	}
	pkt := astiav.AllocPacket()
	defer pkt.Free()
	frame := astiav.AllocFrame()
	defer frame.Free()
	frames := 0
	for frames < 10 {
		if err := fc.ReadFrame(pkt); err != nil {
			break
		}
		if pkt.StreamIndex() != stream.Index() {
			continue
		}
		if err := cc.SendPacket(pkt); err != nil {
			continue
		}
		for cc.ReceiveFrame(frame) == nil {
			frames++
		}
	}
	return params.Width(), params.Height(), frames
}

// TestFLVMuxerWritesG711 checks A-law samples become an audio tag FFmpeg reads
// as G711 instead of being dropped.
func TestFLVMuxerWritesG711(t *testing.T) {
	var buf bytes.Buffer
	m := newFLVMuxer(&buf, nil, &flvAudioParams{Codec: flvAudioALaw, Channels: 1, SampleHz: 8000})
	if err := m.writeG711([]byte{0xD5, 0xE0, 0x91}, 0); err != nil {
		t.Fatal(err)
	}
	tags := parseFLV(t, buf.Bytes())
	if len(tags) != 1 || tags[0].typ != flvTagAudio {
		t.Fatalf("tags = %v, want one audio tag", tags)
	}
	if tags[0].data[0] != 0x72 {
		t.Fatalf("sound format = %#x, want 0x72 (A-law, 8 kHz, mono)", tags[0].data[0])
	}
	if !bytes.Equal(tags[0].data[1:], []byte{0xD5, 0xE0, 0x91}) {
		t.Fatalf("payload = %x, want the raw samples", tags[0].data[1:])
	}
}

// rtspTestHandler serves one stream to every reader.
type rtspTestHandler struct {
	stream *gortsplib.ServerStream
}

func (*rtspTestHandler) OnConnOpen(*gortsplib.ServerHandlerOnConnOpenCtx)       {}
func (*rtspTestHandler) OnConnClose(*gortsplib.ServerHandlerOnConnCloseCtx)     {}
func (*rtspTestHandler) OnSessionOpen(*gortsplib.ServerHandlerOnSessionOpenCtx) {}
func (*rtspTestHandler) OnSessionClose(*gortsplib.ServerHandlerOnSessionCloseCtx) {
}
func (*rtspTestHandler) OnRequest(*gortsplib.ServerConn, *base.Request)   {}
func (*rtspTestHandler) OnResponse(*gortsplib.ServerConn, *base.Response) {}

func (h *rtspTestHandler) OnDescribe(*gortsplib.ServerHandlerOnDescribeCtx) (*base.Response, *gortsplib.ServerStream, error) {
	return &base.Response{StatusCode: base.StatusOK}, h.stream, nil
}

func (*rtspTestHandler) OnAnnounce(*gortsplib.ServerHandlerOnAnnounceCtx) (*base.Response, error) {
	return &base.Response{StatusCode: base.StatusOK}, nil
}

func (h *rtspTestHandler) OnSetup(*gortsplib.ServerHandlerOnSetupCtx) (*base.Response, *gortsplib.ServerStream, error) {
	return &base.Response{StatusCode: base.StatusOK}, h.stream, nil
}

func (*rtspTestHandler) OnPlay(*gortsplib.ServerHandlerOnPlayCtx) (*base.Response, error) {
	return &base.Response{StatusCode: base.StatusOK}, nil
}

func (*rtspTestHandler) OnRecord(*gortsplib.ServerHandlerOnRecordCtx) (*base.Response, error) {
	return &base.Response{StatusCode: base.StatusOK}, nil
}

func (*rtspTestHandler) OnPause(*gortsplib.ServerHandlerOnPauseCtx) (*base.Response, error) {
	return &base.Response{StatusCode: base.StatusOK}, nil
}

func (*rtspTestHandler) OnGetParameter(*gortsplib.ServerHandlerOnGetParameterCtx) (*base.Response, error) {
	return &base.Response{StatusCode: base.StatusOK}, nil
}

func (*rtspTestHandler) OnSetParameter(*gortsplib.ServerHandlerOnSetParameterCtx) (*base.Response, error) {
	return &base.Response{StatusCode: base.StatusOK}, nil
}
func (*rtspTestHandler) OnPacketsLost(*gortsplib.ServerHandlerOnPacketsLostCtx) {}
func (*rtspTestHandler) OnDecodeError(*gortsplib.ServerHandlerOnDecodeErrorCtx) {}
func (*rtspTestHandler) OnStreamWriteError(*gortsplib.ServerHandlerOnStreamWriteErrorCtx) {
}

// TestOpenRTSPPullsH264G711 runs the whole RTSP path against an in-process
// server: DESCRIBE/SETUP/PLAY, RTP depacketizing and FLV repackaging, including
// the G711 sound that MPEG-TS could not carry.
func TestOpenRTSPPullsH264G711(t *testing.T) {
	forma := &format.H264{PayloadTyp: 96, SPS: testSPS, PPS: testPPS, PacketizationMode: 1}
	videoMedi := &description.Media{Type: description.MediaTypeVideo, Formats: []format.Format{forma}}
	audioForma := &format.G711{PayloadTyp: 97, MULaw: true, SampleRate: 8000, ChannelCount: 1}
	audioMedi := &description.Media{Type: description.MediaTypeAudio, Formats: []format.Format{audioForma}}

	srv := &gortsplib.Server{Handler: &rtspTestHandler{}}
	h := srv.Handler.(*rtspTestHandler)
	srv.RTSPAddress = freeAddr(t)
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	// The stream belongs to a running server, so it is created after Start.
	h.stream = &gortsplib.ServerStream{
		Server: srv,
		Desc:   &description.Session{Medias: []*description.Media{videoMedi, audioMedi}},
	}
	if err := h.stream.Initialize(); err != nil {
		t.Fatal(err)
	}

	st, err := openRTSP(context.Background(), "rtsp://"+srv.RTSPAddress+"/live/test",
		Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("openRTSP: %v", err)
	}
	defer func() { _ = st.Close() }()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		enc := &rtph264.Encoder{PayloadType: 96, PacketizationMode: 1}
		if err := enc.Init(); err != nil {
			return
		}
		for i := 0; i < 200; i++ {
			pkts, err := enc.Encode([][]byte{testSPS, testPPS, testIDR})
			if err != nil {
				return
			}
			for _, pkt := range pkts {
				pkt.Timestamp = uint32(i * 3600)
				_ = h.stream.WritePacketRTP(videoMedi, pkt)
			}
			_ = h.stream.WritePacketRTP(audioMedi, &rtp.Packet{
				Header: rtp.Header{
					Version:        2,
					PayloadType:    97,
					SequenceNumber: uint16(i),
					Timestamp:      uint32(i * 160),
					SSRC:           0x1234,
				},
				Payload: bytes.Repeat([]byte{0xD5}, 160),
			})
			time.Sleep(10 * time.Millisecond)
		}
	}()

	tags := readFLVTags(t, st, 20000)
	requireFLV(t, tags, flvTagVideo, 0x17)
	requireFLV(t, tags, flvTagAudio, 0x82) // mu-law, 8 kHz, mono
	wg.Wait()
}

// startRTSP serves one stream from an in-process RTSP server on loopback.
func startRTSP(t *testing.T, medias ...*description.Media) (*gortsplib.Server, *gortsplib.ServerStream) {
	t.Helper()
	srv := &gortsplib.Server{Handler: &rtspTestHandler{}}
	srv.RTSPAddress = freeAddr(t)
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	// The stream belongs to a running server, so it is created after Start.
	h := srv.Handler.(*rtspTestHandler)
	h.stream = &gortsplib.ServerStream{
		Server: srv,
		Desc:   &description.Session{Medias: medias},
	}
	if err := h.stream.Initialize(); err != nil {
		t.Fatal(err)
	}
	return srv, h.stream
}

// TestOpenRTSPPullsH265 runs the RTSP path with HEVC, whose parameters travel
// in the SDP and whose frames must come out as enhanced FLV FFmpeg understands.
func TestOpenRTSPPullsH265(t *testing.T) {
	forma := &format.H265{PayloadTyp: 96, VPS: testHEVCVPS, SPS: testHEVCSPS, PPS: testHEVCPPS}
	medi := &description.Media{Type: description.MediaTypeVideo, Formats: []format.Format{forma}}
	srv, stream := startRTSP(t, medi)

	st, err := openRTSP(context.Background(), "rtsp://"+srv.RTSPAddress+"/live/hevc",
		Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("openRTSP: %v", err)
	}
	defer func() { _ = st.Close() }()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		enc := &rtph265.Encoder{PayloadType: 96}
		if err := enc.Init(); err != nil {
			return
		}
		for i := 0; i < 60; i++ {
			pkts, err := enc.Encode([][]byte{testHEVCIDR})
			if err != nil {
				return
			}
			for _, pkt := range pkts {
				pkt.Timestamp = uint32(i * 18000)
				_ = stream.WritePacketRTP(medi, pkt)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()

	tags := readFLVTags(t, st, 6000)
	requireFLV(t, tags, flvTagVideo, 0x90) // hvc1 sequence header
	requireFLV(t, tags, flvTagVideo, 0x91) // hvc1 keyframe
	wg.Wait()
}

// TestOpenRTSPPullsH264AAC checks the RTSP AAC branch: the decoder configuration
// taken from the SDP must reach FLV as an AudioSpecificConfig sequence tag, and
// the frames must follow as raw AAC access units.
func TestOpenRTSPPullsH264AAC(t *testing.T) {
	videoForma := &format.H264{PayloadTyp: 96, SPS: testSPS, PPS: testPPS, PacketizationMode: 1}
	videoMedi := &description.Media{Type: description.MediaTypeVideo, Formats: []format.Format{videoForma}}
	aacForma := &format.MPEG4Audio{
		PayloadTyp: 97,
		Config: &mpeg4audio.AudioSpecificConfig{
			Type: 2, SampleRate: 44100, ChannelConfig: 2, ChannelCount: 2,
		},
		SizeLength:       13,
		IndexLength:      3,
		IndexDeltaLength: 3,
	}
	audioMedi := &description.Media{Type: description.MediaTypeAudio, Formats: []format.Format{aacForma}}
	srv, stream := startRTSP(t, videoMedi, audioMedi)

	st, err := openRTSP(context.Background(), "rtsp://"+srv.RTSPAddress+"/live/aac",
		Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("openRTSP: %v", err)
	}
	defer func() { _ = st.Close() }()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		venc := &rtph264.Encoder{PayloadType: 96, PacketizationMode: 1}
		if err := venc.Init(); err != nil {
			return
		}
		aenc, err := aacForma.CreateEncoder()
		if err != nil {
			return
		}
		for i := 0; i < 60; i++ {
			pkts, err := venc.Encode([][]byte{testSPS, testPPS, testIDR})
			if err != nil {
				return
			}
			for _, pkt := range pkts {
				pkt.Timestamp = uint32(i * 18000)
				_ = stream.WritePacketRTP(videoMedi, pkt)
			}
			apkts, err := aenc.Encode([][]byte{{0x21, 0x10, 0x04, 0x60}})
			if err != nil {
				return
			}
			for _, pkt := range apkts {
				pkt.Timestamp = uint32(i * 2048)
				_ = stream.WritePacketRTP(audioMedi, pkt)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()

	tags := readFLVTags(t, st, 4000)
	requireFLV(t, tags, flvTagVideo, 0x17)
	requireFLV(t, tags, flvTagAudio, 0xAF)
	seq := false
	for _, tag := range tags {
		if tag.typ == flvTagAudio && len(tag.data) >= 2 && tag.data[0] == 0xAF && tag.data[1] == 0x00 {
			seq = true
		}
	}
	if !seq {
		t.Fatal("no AAC sequence header in the FLV")
	}
	wg.Wait()
}

// droppingHandler closes the first few PLAY connections so openRTSP has to
// replace them on the same pipe, as Puwell/EasyNVR relays do every few seconds.
type droppingHandler struct {
	*rtspTestHandler
	mu      sync.Mutex
	plays   int
	dropFor int
}

func (h *droppingHandler) OnPlay(ctx *gortsplib.ServerHandlerOnPlayCtx) (*base.Response, error) {
	h.mu.Lock()
	h.plays++
	drop := h.plays <= h.dropFor
	h.mu.Unlock()
	res, err := h.rtspTestHandler.OnPlay(ctx)
	if drop {
		go func() {
			time.Sleep(250 * time.Millisecond)
			ctx.Conn.Close()
		}()
	}
	return res, err
}

// TestOpenRTSPReconnectsTransparently proves a server that drops the RTSP
// connection repeatedly does not terminate the FLV byte stream: the muxer
// re-emits its sequence headers and keeps tag timestamps monotonic, so FFmpeg
// can go on decoding without the wall ever seeing a disconnect.
func TestOpenRTSPReconnectsTransparently(t *testing.T) {
	forma := &format.H264{PayloadTyp: 96, SPS: testSPS, PPS: testPPS, PacketizationMode: 1}
	videoMedi := &description.Media{Type: description.MediaTypeVideo, Formats: []format.Format{forma}}
	audioForma := &format.G711{PayloadTyp: 97, MULaw: false, SampleRate: 8000, ChannelCount: 1}
	audioMedi := &description.Media{Type: description.MediaTypeAudio, Formats: []format.Format{audioForma}}

	srv := &gortsplib.Server{Handler: &droppingHandler{
		rtspTestHandler: &rtspTestHandler{}, dropFor: 2,
	}}
	srv.RTSPAddress = freeAddr(t)
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	h := srv.Handler.(*droppingHandler)
	h.stream = &gortsplib.ServerStream{
		Server: srv,
		Desc:   &description.Session{Medias: []*description.Media{videoMedi, audioMedi}},
	}
	if err := h.stream.Initialize(); err != nil {
		t.Fatal(err)
	}

	st, err := openRTSP(context.Background(), "rtsp://"+srv.RTSPAddress+"/live/reconnect",
		Options{Timeout: 3 * time.Second})
	if err != nil {
		t.Fatalf("openRTSP: %v", err)
	}
	defer func() { _ = st.Close() }()

	done := make(chan struct{})
	go func() {
		defer close(done)
		enc := &rtph264.Encoder{PayloadType: 96, PacketizationMode: 1}
		if err := enc.Init(); err != nil {
			return
		}
		for i := 0; i < 200; i++ {
			pkts, err := enc.Encode([][]byte{testSPS, testPPS, testIDR})
			if err != nil {
				return
			}
			for _, pkt := range pkts {
				pkt.Timestamp = uint32(i * 3600)
				_ = h.stream.WritePacketRTP(videoMedi, pkt)
			}
			_ = h.stream.WritePacketRTP(audioMedi, &rtp.Packet{
				Header: rtp.Header{
					Version:        2,
					PayloadType:    97,
					SequenceNumber: uint16(i),
					Timestamp:      uint32(i * 160),
					SSRC:           0x1234,
				},
				Payload: bytes.Repeat([]byte{0xD5}, 160),
			})
			time.Sleep(10 * time.Millisecond)
		}
	}()

	// Read until three sessions have been played (two drops + one survivor).
	buf := make([]byte, 0, 65536)
	chunk := make([]byte, 4096)
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		h.mu.Lock()
		plays := h.plays
		h.mu.Unlock()
		if plays >= 3 && len(buf) > 12000 {
			break
		}
		n, err := st.Read(chunk)
		if err != nil {
			t.Fatalf("FLV pipe closed during reconnect: %v", err)
		}
		buf = append(buf, chunk[:n]...)
	}
	if bytes.Count(buf, []byte("FLV\x01")) != 1 {
		t.Fatalf("expected exactly one FLV header, got %d", bytes.Count(buf, []byte("FLV\x01")))
	}
	tags := parseFLV(t, buf)
	seqHeaders, video, audio := 0, 0, 0
	var lastTS int64
	for _, tag := range tags {
		if tag.ts < lastTS {
			t.Fatalf("tag timestamp went backwards: %d after %d", tag.ts, lastTS)
		}
		lastTS = tag.ts
		if tag.typ == flvTagVideo && len(tag.data) >= 2 && tag.data[0] == 0x17 && tag.data[1] == 0x00 {
			seqHeaders++
		}
		if tag.typ == flvTagVideo {
			video++
		}
		if tag.typ == flvTagAudio {
			audio++
		}
	}
	if seqHeaders < 2 {
		t.Fatalf("sequence headers = %d, want at least one per reconnected session", seqHeaders)
	}
	if video < 10 || audio < 10 {
		t.Fatalf("tags after reconnect: video=%d audio=%d", video, audio)
	}
	<-done
}

// TestOpenRTMPPullsH264AAC checks the RTMP path end to end with AAC sound. A
// gortmplib server plays the part of the publisher.
func TestOpenRTMPPullsH264AAC(t *testing.T) {
	tags := runRTMPTest(t, &gcodecs.MPEG4Audio{Config: &mpeg4audio.AudioSpecificConfig{
		Type: 2, SampleRate: 44100, ChannelConfig: 2, ChannelCount: 2,
	}}, func(w *gortmplib.Writer, pts time.Duration) {
		_ = w.WriteMPEG4Audio(w.Tracks[1], pts, []byte{0x21, 0x10, 0x04, 0x60})
	})
	requireFLV(t, tags, flvTagVideo, 0x17)
	requireFLV(t, tags, flvTagAudio, 0xAF)
}

// TestOpenRTMPPullsH264G711 checks the RTMP path carries G711 as well.
func TestOpenRTMPPullsH264G711(t *testing.T) {
	tags := runRTMPTest(t, &gcodecs.G711{MULaw: false, ChannelCount: 1},
		func(w *gortmplib.Writer, pts time.Duration) {
			_ = w.WriteG711(w.Tracks[1], pts, bytes.Repeat([]byte{0xD5}, 160))
		})
	requireFLV(t, tags, flvTagAudio, 0x72)
}

// TestOpenRTMPPullsH264MP3 checks the RTMP path carries MP3, which FLV signals
// with its own 44 kHz/stereo sound byte.
func TestOpenRTMPPullsH264MP3(t *testing.T) {
	tags := runRTMPTest(t, &gcodecs.MPEG1Audio{},
		func(w *gortmplib.Writer, pts time.Duration) {
			_ = w.WriteMPEG1Audio(w.Tracks[1], pts, testMP3Frame)
		})
	requireFLV(t, tags, flvTagAudio, 0x2F)
}

// runRTMPTest starts a one-connection RTMP server that publishes H264 plus the
// given audio track, then pulls it and returns the FLV tags it produced.
func runRTMPTest(t *testing.T, audio gcodecs.Codec, writeAudio func(*gortmplib.Writer, time.Duration)) []flvTag {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	done := make(chan struct{})
	go func() {
		defer close(done)
		nc, err := ln.Accept()
		if err != nil {
			return
		}
		defer nc.Close()
		conn := &gortmplib.ServerConn{RW: nc}
		if err := conn.Initialize(); err != nil {
			return
		}
		if err := conn.AcceptConn(); err != nil {
			return
		}
		w := &gortmplib.Writer{
			Conn: conn,
			Tracks: []*gortmplib.Track{
				{Codec: &gcodecs.H264{SPS: testSPS, PPS: testPPS}},
				{Codec: audio},
			},
		}
		if err := w.Initialize(); err != nil {
			return
		}
		for i := 0; i < 200; i++ {
			pts := time.Duration(i) * 40 * time.Millisecond
			_ = w.WriteH264(w.Tracks[0], pts, pts, [][]byte{testSPS, testPPS, testIDR})
			writeAudio(w, pts)
			time.Sleep(10 * time.Millisecond)
		}
	}()

	st, err := openRTMP(context.Background(), "rtmp://"+ln.Addr().String()+"/live/test",
		Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("openRTMP: %v", err)
	}
	defer func() { _ = st.Close() }()
	tags := readFLVTags(t, st, 20000)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("publisher did not finish")
	}
	return tags
}

// flvTag is one parsed FLV tag payload.
type flvTag struct {
	typ  byte
	ts   int64
	data []byte
}

// parseFLV splits an FLV byte stream into tags. It stops at the first partial
// tag, which is all a reader needs while the stream is still running.
func parseFLV(t *testing.T, b []byte) []flvTag {
	t.Helper()
	if len(b) < 13 || string(b[0:3]) != "FLV" {
		t.Fatalf("not an FLV stream: %x", b[:min(len(b), 13)])
	}
	off := int(binary.BigEndian.Uint32(b[5:9])) + 4
	var tags []flvTag
	for off+11 <= len(b) {
		size := int(b[off+1])<<16 | int(b[off+2])<<8 | int(b[off+3])
		if off+11+size > len(b) {
			break
		}
		ts := int64(b[off+4])<<24 | int64(b[off+5])<<16 | int64(b[off+6])<<8 | int64(b[off+7])
		tags = append(tags, flvTag{typ: b[off], ts: ts, data: b[off+11 : off+11+size]})
		off += 11 + size + 4
	}
	return tags
}

// readFLVTags reads one buffer from the pull and parses the tags inside it.
func readFLVTags(t *testing.T, st *Stream, n int) []flvTag {
	t.Helper()
	type result struct {
		buf []byte
		err error
	}
	ch := make(chan result, 1)
	go func() {
		buf := make([]byte, n)
		_, err := io.ReadFull(st, buf)
		ch <- result{buf: buf, err: err}
	}()
	select {
	case r := <-ch:
		if r.err != nil && r.err != io.ErrUnexpectedEOF {
			t.Logf("read: %v", r.err)
		}
		return parseFLV(t, r.buf)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for FLV")
		return nil
	}
}

// requireFLV fails unless some tag has the type and leading payload byte. The
// leading byte carries the codec (video) or sound format (audio).
func requireFLV(t *testing.T, tags []flvTag, typ, first byte) {
	t.Helper()
	for _, tag := range tags {
		if tag.typ == typ && len(tag.data) > 0 && tag.data[0] == first {
			return
		}
	}
	t.Fatalf("no tag type %d starting with %#x in %d tags", typ, first, len(tags))
}

// freeAddr reserves and releases a loopback port for a test server.
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}
