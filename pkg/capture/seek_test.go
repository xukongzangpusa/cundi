// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"testing"
	"time"
)

// psPayloadWith builds one frame's bytes: a pack header, a PES header and a NAL
// unit whose first byte is nal. A key frame is the one carrying an IDR.
func psPayloadWith(nal byte) []byte {
	p := []byte{0, 0, 1, 0xba, 0x44, 0x00, 0x04, 0x00, 0x04, 0x01, 0x00, 0x00, 0x03}
	p = append(p, 0, 0, 1, 0xe0, 0x00, 0x10, 0x80, 0x00, 0x00)
	p = append(p, 0, 0, 1, nal)
	return append(p, 0x88, 0x84, 0x21, 0xa0)
}

// gopStream is ten one-second frames at a 90 kHz clock with key frames at 0 s,
// 3 s and 7 s, which is the shape a camera sends.
func gopStream() *Stream {
	nals := []byte{0x65, 0x41, 0x41, 0x65, 0x41, 0x41, 0x41, 0x65, 0x41, 0x41}
	s := &Stream{}
	for i, nal := range nals {
		s.frames = append(s.frames, frame{
			ssrc: 1, seq: uint16(i), ts: uint32(i) * 90000,
			payload: psPayloadWith(nal),
		})
	}
	return s
}

func TestKeyFrameRecognisesEachCodec(t *testing.T) {
	cases := []struct {
		name string
		nal  byte
		want bool
	}{
		{"h264 idr", 0x65, true},
		{"h264 non-idr", 0x41, false},
		{"h265 idr_w_radl", 0x26, true},
		{"h265 cra", 0x2a, true},
		{"h265 trail_r", 0x02, false},
		{"mpeg2 sequence header", 0xb3, true},
	}
	for _, c := range cases {
		if got := keyFrame(psPayloadWith(c.nal)); got != c.want {
			t.Fatalf("%s: keyFrame = %v, want %v", c.name, got, c.want)
		}
	}
}

// A jump inside a GOP must land on that GOP's key frame, not on the frame the
// target second happens to sit on: decoding from a P-frame shows garbage.
func TestSeekToLandsOnTheGopKeyFrame(t *testing.T) {
	s := gopStream()
	s.seekTo(3500 * time.Millisecond)
	if len(s.frames) != 7 {
		t.Fatalf("frames kept = %d, want 7 (3 s through 9 s)", len(s.frames))
	}
	if s.start != 3*time.Second {
		t.Fatalf("start = %v, want 3s", s.start)
	}
	if got := s.frames[0].ts; got != 3*90000 {
		t.Fatalf("first ts = %d, want %d", got, 3*90000)
	}
	if !keyFrame(payloadOf(s.frames[0])) {
		t.Fatal("the first frame handed to the demuxer is not a key frame")
	}
}

// A jump before the second GOP walks back to the first key frame, which is the
// beginning of the recording.
func TestSeekToBeforeSecondGopRewindsToTheFirst(t *testing.T) {
	s := gopStream()
	s.seekTo(2500 * time.Millisecond)
	if s.start != 0 || len(s.frames) != 10 {
		t.Fatalf("start = %v, frames = %d; want 0s and 10", s.start, len(s.frames))
	}
}

// Seeking to zero, and a stream with no readable clock, must leave the stream
// exactly as it was.
func TestSeekToZeroChangesNothing(t *testing.T) {
	s := gopStream()
	s.seekTo(0)
	if s.start != 0 || len(s.frames) != 10 {
		t.Fatalf("start = %v, frames = %d; want 0s and 10", s.start, len(s.frames))
	}
}
