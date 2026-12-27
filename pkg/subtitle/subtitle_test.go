// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package subtitle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/traditionalchinese"
)

func TestParseSRT(t *testing.T) {
	raw := "\ufeff1\r\n00:00:01,000 --> 00:00:03,500\r\n<i>Hello</i>\r\nWorld\r\n\r\n" +
		"2\r\n00:00:04,000 --> 00:00:06,000\r\n{\\an8}Second line\r\n\r\n" +
		"3\r\n00:00:07.250 --> 00:00:09.000\r\nThird\r\n"
	track, err := Parse([]byte(raw), FormatSRT)
	if err != nil {
		t.Fatal(err)
	}
	if track.Len() != 3 {
		t.Fatalf("cues = %d, want 3", track.Len())
	}
	if got := track.At(2 * time.Second); len(got) != 2 || got[0] != "Hello" || got[1] != "World" {
		t.Fatalf("At(2s) = %v", got)
	}
	if got := track.At(500 * time.Millisecond); len(got) != 0 {
		t.Fatalf("At(0.5s) = %v, want none", got)
	}
	if got := track.At(5 * time.Second); len(got) != 1 || got[0] != "Second line" {
		t.Fatalf("At(5s) = %v", got)
	}
	if got := track.At(7*time.Second + 300*time.Millisecond); len(got) != 1 || got[0] != "Third" {
		t.Fatalf("At(7.3s) = %v", got)
	}
	if got := track.At(10 * time.Second); len(got) != 0 {
		t.Fatalf("At(10s) = %v, want none", got)
	}
}

func TestParseVTT(t *testing.T) {
	raw := "WEBVTT - sample\nKind: captions\n\n" +
		"NOTE this is a comment\n\n" +
		"STYLE\n::cue { color: red }\n\n" +
		"cue-1\n00:01.000 --> 00:04.000 align:start\n<v Speaker>Hi &amp; <b>bye</b></v>\n\n" +
		"00:00:05.500 --> 00:00:07.000\n<00:00:05.600>Later\n"
	track, err := Parse([]byte(raw), FormatVTT)
	if err != nil {
		t.Fatal(err)
	}
	if track.Len() != 2 {
		t.Fatalf("cues = %d, want 2", track.Len())
	}
	if got := track.At(2 * time.Second); len(got) != 1 || got[0] != "Hi & bye" {
		t.Fatalf("At(2s) = %v", got)
	}
	if got := track.At(6 * time.Second); len(got) != 1 || got[0] != "Later" {
		t.Fatalf("At(6s) = %v", got)
	}
}

func TestParseASS(t *testing.T) {
	raw := "[Script Info]\nTitle: demo\n\n[Events]\n" +
		"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		"Dialogue: 0,0:00:01.00,0:00:04.50,Default,,0,0,0,,{\\an8}Top line\\NSecond, with comma\n" +
		"Comment: 0,0:00:05.00,0:00:06.00,Default,,0,0,0,,ignored\n" +
		"Dialogue: 0,0:00:07.00,0:00:09.00,Default,,0,0,0,,Third\\hword\n"
	track, err := Parse([]byte(raw), FormatASS)
	if err != nil {
		t.Fatal(err)
	}
	if track.Len() != 2 {
		t.Fatalf("cues = %d, want 2", track.Len())
	}
	if got := track.At(2 * time.Second); len(got) != 2 || got[0] != "Top line" || got[1] != "Second, with comma" {
		t.Fatalf("At(2s) = %v", got)
	}
	if got := track.At(7*time.Second + 500*time.Millisecond); len(got) != 1 || got[0] != "Third word" {
		t.Fatalf("At(7.5s) = %v", got)
	}
}

func TestParseEncodings(t *testing.T) {
	body := "1\r\n00:00:01,000 --> 00:00:02,000\r\n中文台词\r\n"
	units := utf16.Encode([]rune(body))
	// UTF-16 LE with BOM.
	le := []byte{0xFF, 0xFE}
	for _, u := range units {
		le = append(le, byte(u), byte(u>>8))
	}
	tr, err := Parse(le, FormatSRT)
	if err != nil {
		t.Fatal(err)
	}
	if got := tr.At(1500 * time.Millisecond); len(got) != 1 || got[0] != "中文台词" {
		t.Fatalf("UTF-16 LE text = %v", got)
	}
	// UTF-16 BE with BOM.
	be := []byte{0xFE, 0xFF}
	for _, u := range units {
		be = append(be, byte(u>>8), byte(u))
	}
	tr, err = Parse(be, FormatSRT)
	if err != nil {
		t.Fatal(err)
	}
	if got := tr.At(1500 * time.Millisecond); len(got) != 1 || got[0] != "中文台词" {
		t.Fatalf("UTF-16 BE text = %v", got)
	}
	// GBK bytes (invalid UTF-8) for 中文台词.
	gbk := []byte("1\r\n00:00:01,000 --> 00:00:02,000\r\n\xd6\xd0\xce\xc4\xcc\xa8\xb4\xca\r\n")
	tr, err = Parse(gbk, FormatSRT)
	if err != nil {
		t.Fatal(err)
	}
	if got := tr.At(1500 * time.Millisecond); len(got) != 1 || got[0] != "中文台词" {
		t.Fatalf("GBK text = %v", got)
	}
}

func TestAtOverlappingCues(t *testing.T) {
	raw := "1\n00:00:01,000 --> 00:00:08,000\nLong\n\n2\n00:00:03,000 --> 00:00:05,000\nShort\n"
	track, err := Parse([]byte(raw), FormatSRT)
	if err != nil {
		t.Fatal(err)
	}
	if got := track.At(4 * time.Second); len(got) != 2 || got[0] != "Long" || got[1] != "Short" {
		t.Fatalf("At(4s) = %v", got)
	}
	// The short cue ended at 5s; the long one still shows at 6s.
	if got := track.At(6 * time.Second); len(got) != 1 || got[0] != "Long" {
		t.Fatalf("At(6s) = %v", got)
	}
	if got := track.At(9 * time.Second); len(got) != 0 {
		t.Fatalf("At(9s) = %v, want none", got)
	}
}

func TestParseFileSniffsUnknownExtension(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(p, []byte("WEBVTT\n\n00:01.000 --> 00:02.000\nHi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	track, err := ParseFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if got := track.At(1500 * time.Millisecond); len(got) != 1 || got[0] != "Hi" {
		t.Fatalf("At = %v", got)
	}
	bad := filepath.Join(dir, "empty.srt")
	if err := os.WriteFile(bad, []byte("nothing here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseFile(bad); err == nil {
		t.Fatal("unparseable file should error")
	}
}

func TestDiscoverOrderAndMatching(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	srt := "1\n00:00:01,000 --> 00:00:02,000\nHi\n"
	write("movie.mp4", "not a real video")
	write("movie.en.srt", srt)
	write("movie.zh-Hant.srt", srt)
	write("movie.zh-Hans.srt", srt)
	write("movie.zh-Hans.ass", "[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Hi\n")
	write("movie.forced.srt", srt)
	write("movie.vtt", "WEBVTT\n\n00:01.000 --> 00:02.000\nHi\n")
	write("movie2.zh.srt", srt)
	write("other.srt", srt)
	write("movie.broken.srt", "garbage")

	cands := Discover(filepath.Join(dir, "movie.mp4"))
	var names []string
	for _, c := range cands {
		names = append(names, c.Name)
	}
	want := []string{
		"movie.zh-Hans.srt",
		"movie.zh-Hans.ass",
		"movie.zh-Hant.srt",
		"movie.broken.srt",
		"movie.vtt",
		"movie.en.srt",
		"movie.forced.srt",
	}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v\nwant   %v", names, want)
	}
	if cands[0].Language != "zh-Hans" || cands[0].Format != FormatSRT || cands[0].CueCount() != 1 {
		t.Fatalf("first candidate = %+v", cands[0])
	}
	if cands[2].Language != "zh-Hant" {
		t.Fatalf("traditional tag = %q", cands[2].Language)
	}
	// The unreadable file stays listed with its error and no cues.
	if cands[3].Err == nil || cands[3].Track != nil || cands[3].CueCount() != 0 {
		t.Fatalf("broken candidate = %+v", cands[3])
	}
	if cands[4].Language != "" || cands[4].Format != FormatVTT {
		t.Fatalf("untagged VTT = %+v", cands[4])
	}
	if !cands[6].Forced || cands[6].Language != "" {
		t.Fatalf("forced candidate = %+v", cands[6])
	}
}

func TestParseTags(t *testing.T) {
	cases := []struct {
		rest   string
		lang   string
		forced bool
	}{
		{"", "", false},
		{".zh-Hans", "zh-Hans", false},
		{"_chs&eng", "zh-Hans", false},
		{".zh-TW.forced", "zh-Hant", true},
		{".en.sdh", "en", false},
		{".简体", "zh-Hans", false},
		{".强制", "", true},
		{".jpn", "ja", false},
	}
	for _, tc := range cases {
		lang, forced := parseTags(tc.rest)
		if lang != tc.lang || forced != tc.forced {
			t.Errorf("parseTags(%q) = (%q, %v), want (%q, %v)", tc.rest, lang, forced, tc.lang, tc.forced)
		}
	}
}

func TestLegacyEncodings(t *testing.T) {
	body := "1\n00:00:00,100 --> 00:00:01,000\n"
	cases := []struct {
		lang string
		text string
		enc  encoding.Encoding
	}{
		{"zh-Hant", "繁體中文測試", traditionalchinese.Big5},
		{"ja", "日本語テスト", japanese.ShiftJIS},
		{"ko", "한국어 테스트", korean.EUCKR},
	}
	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			raw, err := tc.enc.NewEncoder().Bytes([]byte(body + tc.text + "\n"))
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "movie."+tc.lang+".srt")
			if err := os.WriteFile(path, raw, 0o644); err != nil {
				t.Fatal(err)
			}
			track, err := ParseFileLang(path, tc.lang)
			if err != nil {
				t.Fatal(err)
			}
			if track.Len() != 1 || strings.Join(track.Cues[0].Lines, "") != tc.text {
				t.Fatalf("decoded = %+v, want %q", track.Cues, tc.text)
			}
		})
	}
}

func TestCleanLines(t *testing.T) {
	got := CleanLines([]string{`{\b1}Hello\N<b>world</b>`, "", `  &amp; done  `})
	want := []string{"Hello", "world", "& done"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("CleanLines = %q, want %q", got, want)
	}
}
