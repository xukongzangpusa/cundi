// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package player

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/asticode/go-astiav"
)

// TestPickPixelFormat checks the get_format answer: the hardware format when the
// decoder offers it, otherwise the first software format, with the stream
// marked as software so no frame is downloaded.
func TestPickPixelFormat(t *testing.T) {
	s, err := newStream()
	if err != nil {
		t.Fatal(err)
	}
	s.hwPixelFormat = astiav.PixelFormatD3D11
	if got := s.pickPixelFormat([]astiav.PixelFormat{astiav.PixelFormatYuv420P, astiav.PixelFormatD3D11}); got != astiav.PixelFormatD3D11 {
		t.Fatalf("pick = %s, want d3d11", got)
	}

	s.hwPixelFormat = astiav.PixelFormatD3D11
	if got := s.pickPixelFormat([]astiav.PixelFormat{astiav.PixelFormatYuv420P, astiav.PixelFormatNv12}); got != astiav.PixelFormatYuv420P {
		t.Fatalf("software pick = %s, want the first software format", got)
	}
	if s.hwPixelFormat != astiav.PixelFormatNone {
		t.Fatalf("hwPixelFormat = %s after a software-only offer, want none", s.hwPixelFormat)
	}

	// The retry that follows a refused device offers the hardware formats
	// again; returning one of them would just repeat the failure, so the answer
	// must be a software format even when it is not the first entry.
	s.hwPixelFormat = astiav.PixelFormatD3D11
	if got := s.pickPixelFormat([]astiav.PixelFormat{astiav.PixelFormatCuda, astiav.PixelFormatYuv420P}); got != astiav.PixelFormatYuv420P {
		t.Fatalf("retry pick = %s, want the software format after the hardware entries", got)
	}
}

// TestHardwareConfigSkipsNonVideoCodec proves a decoder without a device-context
// config never sets a hardware device, which is what keeps the audio decoder and
// exotic video codecs on the CPU.
func TestHardwareConfigSkipsNonVideoCodec(t *testing.T) {
	codec := astiav.FindDecoderByName("aac")
	if codec == nil {
		t.Skip("aac decoder unavailable")
	}
	s, err := newStream()
	if err != nil {
		t.Fatal(err)
	}
	s.codec = codec
	if _, _, ok := s.hardwareConfig(); ok {
		t.Fatal("aac reported a hardware config")
	}
}

// TestHardwareDecodeDisabled proves the configuration switch keeps a stream on
// the CPU even on a machine whose device works, and that the picture still plays.
func TestHardwareDecodeDisabled(t *testing.T) {
	s, err := OpenSource(context.Background(), pipeFixture(t), "flv", WithHardwareDecode(false))
	if err != nil {
		t.Fatalf("OpenSource: %v", err)
	}
	defer func() { _ = s.Close() }()
	if s.hwPixelFormat != astiav.PixelFormatNone {
		t.Fatalf("hwPixelFormat = %s with hardware disabled, want none", s.hwPixelFormat)
	}
	if _, err := s.Next(); err != nil && !errors.Is(err, io.EOF) {
		t.Fatalf("next frame: %v", err)
	}
}

// TestHardwareDecodeWhenAvailable decodes several frames through the hardware
// path when this machine has a device, and is skipped where it has none. The
// software fallback keeps the existing tests green on such machines.
func TestHardwareDecodeWhenAvailable(t *testing.T) {
	s, err := OpenSource(context.Background(), pipeFixture(t), "flv")
	if err != nil {
		t.Fatalf("OpenSource: %v", err)
	}
	defer func() { _ = s.Close() }()
	if s.hwPixelFormat == astiav.PixelFormatNone {
		t.Skip("no usable hardware decoder on this machine")
	}
	_, kind := sharedHardwareDevice()
	t.Logf("decoding with %s, pixel format %s", kind.Name(), s.hwPixelFormat)

	for i := 0; i < 5; i++ {
		f, err := s.Next()
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if f.Image == nil {
			t.Fatalf("frame %d has no picture", i)
		}
		if w, h := f.Image.Bounds().Dx(), f.Image.Bounds().Dy(); w != 320 || h != 240 {
			t.Fatalf("frame %d = %dx%d, want 320x240", i, w, h)
		}
	}
	if s.hwPixelFormat == astiav.PixelFormatNone {
		t.Fatal("stream silently fell back to software while decoding hardware frames")
	}
}
