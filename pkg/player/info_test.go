// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package player

import (
	"context"
	"path/filepath"
	"testing"
)

// TestInfoReportsRealParameters checks the values the stream information dialog
// shows against the committed audio+video clip, not against constants: the
// codec, size and frame rate are whatever FFmpeg read from the file.
func TestInfoReportsRealParameters(t *testing.T) {
	path, err := filepath.Abs("testdata/av.flv")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	info := s.Info()
	if info.Container != "flv" {
		t.Errorf("container = %q, want flv", info.Container)
	}
	if info.Video.Codec != "h264" {
		t.Errorf("video codec = %q, want h264", info.Video.Codec)
	}
	if info.Video.Width != 320 || info.Video.Height != 240 {
		t.Errorf("video size = %dx%d, want 320x240", info.Video.Width, info.Video.Height)
	}
	if info.Video.FrameRate <= 0 {
		t.Errorf("frame rate = %v, want positive", info.Video.FrameRate)
	}
	if info.Video.PixelFormat == "" {
		t.Error("pixel format is empty")
	}
	if !info.HasAudio {
		t.Fatal("fixture has no audio track")
	}
	if info.Audio.SampleRate <= 0 || info.Audio.Channels <= 0 {
		t.Errorf("audio = %+v, want a real sample rate and channel count", info.Audio)
	}
	if info.Decoded == 0 {
		t.Error("decoded = 0 after Open decoded the first frame")
	}
	// More frames must advance the real counter (the first Next replays the
	// picture Open decoded, so ask for three).
	before := s.Info().Decoded
	for i := 0; i < 3; i++ {
		if _, err := s.Next(); err != nil {
			t.Fatalf("Next: %v", err)
		}
	}
	if after := s.Info().Decoded; after <= before {
		t.Errorf("decoded = %d after Next, want more than %d", after, before)
	}
}
