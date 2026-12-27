// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package record

import (
	"bytes"
	"testing"
)

// TestBytesPerSample pins the size each FLAC bit depth occupies. The old
// formula (1 << depth/8) reported 4 bytes for 16-bit samples, which halved the
// sample count of every verbatim frame and broke the byte-order fix below.
func TestBytesPerSample(t *testing.T) {
	for _, tc := range []struct {
		depth uint8
		want  int
	}{
		{8, 1}, {16, 2}, {24, 3}, {32, 4},
	} {
		if got := bytesPerSample(tc.depth); got != tc.want {
			t.Errorf("bytesPerSample(%d) = %d, want %d", tc.depth, got, tc.want)
		}
	}
}

// TestPCMNormalizeSwapsLittleEndian checks that each little-endian sample is
// actually reversed into FLAC's big-endian order. Assignment straight across
// left the bytes untouched, so G.711 and raw PCM recordings were silent noise.
func TestPCMNormalizeSwapsLittleEndian(t *testing.T) {
	if got := pcmNormalize([]byte{0x01, 0x02, 0x03, 0x04}, 16, true); !bytes.Equal(got, []byte{0x02, 0x01, 0x04, 0x03}) {
		t.Errorf("16-bit swap = % x", got)
	}
	if got := pcmNormalize([]byte{1, 2, 3, 4, 5, 6}, 24, true); !bytes.Equal(got, []byte{3, 2, 1, 6, 5, 4}) {
		t.Errorf("24-bit swap = % x", got)
	}
	if got := pcmNormalize([]byte{1, 2, 3, 4}, 32, true); !bytes.Equal(got, []byte{4, 3, 2, 1}) {
		t.Errorf("32-bit swap = % x", got)
	}
	// An 8-bit sample and a big-endian source stay byte-identical.
	if got := pcmNormalize([]byte{1, 2, 3}, 8, true); !bytes.Equal(got, []byte{1, 2, 3}) {
		t.Errorf("8-bit swap = % x", got)
	}
	if got := pcmNormalize([]byte{1, 2, 3, 4}, 16, false); !bytes.Equal(got, []byte{1, 2, 3, 4}) {
		t.Errorf("big-endian input changed = % x", got)
	}
}

// TestFLACUTF8SampleNumber checks the frame header's sample counter past the
// 21-bit ceiling of Go's utf8.EncodeRune. A one-hour 48 kHz track reaches
// 172 million; the old encoder turned everything past 2 million into U+FFFD.
func TestFLACUTF8SampleNumber(t *testing.T) {
	for _, n := range []uint64{0, 127, 128, 16383, 16384, 3_000_000, 1<<36 - 1} {
		got := flacUTF8(n)
		decoded, used := decodeFLACSampleNumber(got)
		if used != len(got) || decoded != n {
			t.Errorf("flacUTF8(%d) = % x, decoded %d (%d bytes)", n, got, decoded, used)
		}
	}
	// 3,000,000 needs 22 bits: five FLAC bytes, which Go's four-byte UTF-8
	// could never express. A switch back to utf8.EncodeRune fails loudly here.
	if got := flacUTF8(3_000_000); !bytes.Equal(got, []byte{0xF8, 0x8B, 0x9C, 0x9B, 0x80}) {
		t.Errorf("sample number 3000000 = % x, want F8 8B 9C 9B 80", got)
	}
}

// decodeFLACSampleNumber reads FLAC's seven-byte UTF-8 variant for the test.
func decodeFLACSampleNumber(b []byte) (uint64, int) {
	if len(b) == 0 {
		return 0, 0
	}
	c := b[0]
	var n int
	var v uint64
	switch {
	case c&0x80 == 0:
		return uint64(c), 1
	case c&0xE0 == 0xC0:
		v, n = uint64(c&0x1F), 2
	case c&0xF0 == 0xE0:
		v, n = uint64(c&0x0F), 3
	case c&0xF8 == 0xF0:
		v, n = uint64(c&0x07), 4
	case c&0xFC == 0xF8:
		v, n = uint64(c&0x03), 5
	case c&0xFE == 0xFC:
		v, n = uint64(c&0x01), 6
	case c&0xFF == 0xFE:
		n = 7
	default:
		return 0, 0
	}
	if len(b) < n {
		return 0, 0
	}
	for i := 1; i < n; i++ {
		if b[i]&0xC0 != 0x80 {
			return 0, 0
		}
		v = v<<6 | uint64(b[i]&0x3F)
	}
	return v, n
}

// TestFLACEncodeFrameBounds checks the frame header's blocksize limits: an
// empty packet yields no frame (blocksize-1 would wrap to 0xFF), and a packet
// over 65536 samples is cut to the 16-bit maximum instead of truncating the
// field into a size that disagrees with the subframe.
func TestFLACEncodeFrameBounds(t *testing.T) {
	if frame := flacEncodeFrame(nil, 8000, 1, 16, 0); frame != nil {
		t.Fatalf("empty packet encoded to % x, want nil", frame)
	}
	if frame := flacEncodeFrame([]byte{1}, 8000, 1, 16, 0); frame != nil {
		t.Fatalf("partial sample encoded to % x, want nil", frame)
	}
	// 65537 mono 16-bit samples: one more than the header can declare.
	pcm := bytes.Repeat([]byte{0x12, 0x34}, flacMaxBlockSize+1)
	frame := flacEncodeFrame(pcm, 48000, 1, 16, 0)
	if len(frame) == 0 {
		t.Fatal("oversized packet produced no frame")
	}
	if code := frame[2] >> 4; code != 0x7 {
		t.Fatalf("blocksize code = %#x, want 0x7", code)
	}
	if got := uint16(frame[5])<<8 | uint16(frame[6]); got != flacMaxBlockSize-1 {
		t.Fatalf("blocksize-1 = %d, want %d", got, flacMaxBlockSize-1)
	}
	// sync(2) + flags(1) + code/depth(1) + sample number(1) + blocksize(2) +
	// crc8(1) + subframe header(1) + 65536*2 sample bytes + crc16(2).
	if want := 11 + flacMaxBlockSize*2; len(frame) != want {
		t.Fatalf("frame length = %d, want %d", len(frame), want)
	}
}

// TestFLACEncodeFrameRateEscape checks a rate the four-bit header field cannot
// express. The 16-bit Hz value must follow the blocksize byte, before CRC-8.
func TestFLACEncodeFrameRateEscape(t *testing.T) {
	frame := flacEncodeFrame(bytes.Repeat([]byte{0}, 4), 11025, 1, 16, 0)
	// sync(2), blocksize/rate(1), channel/depth(1), sample number(1),
	// blocksize byte(1), then 11025 = 0x2B01.
	if len(frame) < 8 {
		t.Fatalf("frame too short: % x", frame)
	}
	if frame[2] != 0x6D {
		t.Errorf("header byte = %#x, want 0x6D (blocksize 0x6, rate escape 0xD)", frame[2])
	}
	if !bytes.Equal(frame[6:8], []byte{0x2B, 0x11}) {
		t.Errorf("rate escape missing: frame = % x", frame)
	}
	// A common rate uses the table: header FF F9 64 08, sample number 00,
	// blocksize 01, then the verbatim subframe marker 02 — no rate bytes.
	frame = flacEncodeFrame(bytes.Repeat([]byte{0}, 4), 8000, 1, 16, 0)
	if frame[2] != 0x64 || frame[5] != 0x01 || frame[7] != 0x02 {
		t.Errorf("8000 Hz frame header = % x", frame[:8])
	}
}
