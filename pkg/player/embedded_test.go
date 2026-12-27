// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package player

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExtractEmbeddedTextMKV(t *testing.T) {
	tracks, err := ExtractSubtitles(context.Background(), filepath.Join("testdata", "embedded.mkv"))
	if err != nil {
		t.Fatalf("ExtractSubtitles: %v", err)
	}
	if len(tracks) != 2 {
		t.Fatalf("got %d subtitle tracks, want 2", len(tracks))
	}
	byLang := map[string]EmbeddedSubtitle{}
	for _, tr := range tracks {
		byLang[tr.Language] = tr
	}
	zh, ok := byLang["zh-Hans"]
	if !ok {
		t.Fatalf("missing Chinese track in %+v", byLang)
	}
	if zh.Codec != "subrip" || zh.Title != "Chinese" || zh.Bitmap {
		t.Errorf("Chinese track metadata = %+v", zh)
	}
	if len(zh.Cues) != 2 {
		t.Fatalf("Chinese cues = %d, want 2", len(zh.Cues))
	}
	if got := strings.Join(zh.Cues[0].Lines, ""); !strings.Contains(got, "第一句内嵌字幕") {
		t.Errorf("first Chinese cue = %q", got)
	}
	if zh.Cues[0].End <= zh.Cues[0].Start {
		t.Errorf("Chinese cue has empty interval: %+v", zh.Cues[0])
	}

	en, ok := byLang["en"]
	if !ok {
		t.Fatalf("missing English track in %+v", byLang)
	}
	if en.Codec != "ass" || en.Title != "English" {
		t.Errorf("English track metadata = %+v", en)
	}
	if len(en.Cues) != 2 {
		t.Fatalf("English cues = %d, want 2", len(en.Cues))
	}
	if got := strings.Join(en.Cues[0].Lines, " "); !strings.Contains(got, "Embedded") {
		t.Errorf("first English cue = %q", got)
	}
}

func TestExtractEmbeddedMovTextMP4(t *testing.T) {
	tracks, err := ExtractSubtitles(context.Background(), filepath.Join("testdata", "embedded.mp4"))
	if err != nil {
		t.Fatalf("ExtractSubtitles: %v", err)
	}
	if len(tracks) != 1 {
		t.Fatalf("got %d subtitle tracks, want 1", len(tracks))
	}
	tr := tracks[0]
	if tr.Codec != "mov_text" || tr.Language != "zh-Hans" || tr.Bitmap {
		t.Errorf("track metadata = %+v", tr)
	}
	if len(tr.Cues) != 2 {
		t.Fatalf("cues = %d, want 2 (track=%+v)", len(tr.Cues), tr)
	}
	if got := strings.Join(tr.Cues[0].Lines, ""); !strings.Contains(got, "第一句") {
		t.Errorf("first cue = %q", got)
	}
}

func TestExtractSubtitlesRejectsURL(t *testing.T) {
	_, err := ExtractSubtitles(context.Background(), "rtsp://127.0.0.1/live")
	if !errors.Is(err, ErrNotLocalFile) {
		t.Fatalf("err = %v, want ErrNotLocalFile", err)
	}
}

func TestExtractSubtitlesCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := ExtractSubtitles(ctx, filepath.Join("testdata", "embedded.mkv"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestExtractBitmapCuePGS(t *testing.T) {
	path := filepath.Join("testdata", "embedded_pgs.mkv")
	tracks, err := ExtractSubtitles(context.Background(), path)
	if err != nil {
		t.Fatalf("ExtractSubtitles: %v", err)
	}
	if len(tracks) != 1 || !tracks[0].Bitmap || tracks[0].Codec != "pgssub" {
		t.Fatalf("bitmap track metadata = %+v", tracks)
	}
	cues, err := ExtractBitmapCue(context.Background(), path, tracks[0].Index, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("ExtractBitmapCue: %v", err)
	}
	if len(cues) != 1 {
		t.Fatalf("cues = %d, want 1 active cue", len(cues))
	}
	c := cues[0]
	if c.Start > 500*time.Millisecond || c.End <= 500*time.Millisecond {
		t.Fatalf("cue does not cover 0.5s: %+v", c)
	}
	if len(c.Rects) != 1 || c.Rects[0].W != 40 || c.Rects[0].H != 10 {
		t.Fatalf("rects = %+v, want one 40x10 rect", c.Rects)
	}
	// Palette entry 1 is opaque white; verify the decoded pixel is not empty.
	p := c.Rects[0].Image.RGBAAt(5, 5)
	if p.R < 200 || p.G < 200 || p.B < 200 || p.A < 200 {
		t.Fatalf("decoded pixel = %+v, want opaque white", p)
	}
}

func TestEmbeddedLanguage(t *testing.T) {
	cases := map[string]string{
		"zho": "zh-Hans", "chi": "zh-Hans", "eng": "en", "jpn": "ja",
		"kor": "ko", "zht": "zh-Hant", "": "", "und": "",
	}
	for in, want := range cases {
		if got := embeddedLanguage(in); got != want {
			t.Errorf("embeddedLanguage(%q) = %q, want %q", in, got, want)
		}
	}
}
