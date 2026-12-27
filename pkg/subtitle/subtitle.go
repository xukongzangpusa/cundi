// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

// Package subtitle reads the text caption files that sit beside a local video
// (SubRip .srt, WebVTT .vtt and ASS/SSA .ass/.ssa) and finds them on disk.
//
// It is pure Go and depends on nothing of the player, so an external project
// can reuse it the way it reuses pkg/capture and pkg/record. Cues are looked up
// by the playback position the caller already tracks; the package never decodes
// video or draws text.
package subtitle

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Format is one caption file syntax.
type Format int

const (
	// FormatSRT is SubRip text.
	FormatSRT Format = iota
	// FormatVTT is WebVTT.
	FormatVTT
	// FormatASS is ASS/SSA, whose [Events] dialogue lines carry the text.
	FormatASS
)

// String names the format the way a picker shows it.
func (f Format) String() string {
	switch f {
	case FormatSRT:
		return "SRT"
	case FormatVTT:
		return "VTT"
	case FormatASS:
		return "ASS"
	default:
		return "?"
	}
}

// ErrUnsupportedFormat marks a file that is neither SRT, WebVTT nor ASS.
var ErrUnsupportedFormat = errors.New("subtitle: unsupported caption format")

// FormatOf reports the syntax a file name's extension names. The boolean is
// false for anything else, including a name without an extension.
func FormatOf(path string) (Format, bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".srt":
		return FormatSRT, true
	case ".vtt":
		return FormatVTT, true
	case ".ass", ".ssa":
		return FormatASS, true
	default:
		return FormatSRT, false
	}
}

// Cue is one caption shown between Start and End, its text split into lines.
type Cue struct {
	Start time.Duration
	End   time.Duration
	Lines []string
}

// Track is a parsed caption file: cues sorted by start time.
type Track struct {
	Cues []Cue
	// maxDur is the longest cue, so At can stop walking back once no earlier
	// cue can still be showing.
	maxDur time.Duration
}

// Len is how many cues the track holds.
func (t *Track) Len() int {
	if t == nil {
		return 0
	}
	return len(t.Cues)
}

// At returns the lines of every cue showing at d, in start order. A position
// before the first cue or after the last answers nil.
func (t *Track) At(d time.Duration) []string {
	if t == nil || len(t.Cues) == 0 || d < 0 {
		return nil
	}
	// First cue that starts after d.
	idx := sort.Search(len(t.Cues), func(i int) bool { return t.Cues[i].Start > d })
	var active []int
	for i := idx - 1; i >= 0; i-- {
		c := t.Cues[i]
		if c.End <= d {
			// Cues are sorted by start; once even the longest cue starting at
			// or before c.Start has ended, nothing earlier can still show.
			if d-c.Start >= t.maxDur {
				break
			}
			continue
		}
		if c.Start <= d {
			active = append(active, i)
		}
	}
	if len(active) == 0 {
		return nil
	}
	var out []string
	for k := len(active) - 1; k >= 0; k-- {
		out = append(out, t.Cues[active[k]].Lines...)
	}
	return out
}

// Parse parses data in the given syntax. Text that is not valid UTF-8 is read
// as GB18030, which is what Chinese caption files saved by older editors use.
func Parse(data []byte, f Format) (*Track, error) {
	text := decodeText(data)
	var cues []Cue
	switch f {
	case FormatSRT:
		cues = parseSRT(text)
	case FormatVTT:
		cues = parseVTT(text)
	case FormatASS:
		cues = parseASS(text)
	default:
		return nil, ErrUnsupportedFormat
	}
	if len(cues) == 0 {
		return nil, errors.New("subtitle: no caption cues found")
	}
	sort.SliceStable(cues, func(i, j int) bool { return cues[i].Start < cues[j].Start })
	t := &Track{Cues: cues}
	for _, c := range cues {
		if d := c.End - c.Start; d > t.maxDur {
			t.maxDur = d
		}
	}
	return t, nil
}

// ParseFile reads and parses one caption file. The syntax comes from the
// extension, falling back to sniffing the content for an unknown extension.
func ParseFile(path string) (*Track, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("subtitle: read %s: %w", filepath.Base(path), err)
	}
	f, ok := FormatOf(path)
	if !ok {
		f, ok = sniffFormat(data)
		if !ok {
			return nil, ErrUnsupportedFormat
		}
	}
	return Parse(data, f)
}

// sniffFormat guesses a caption syntax from the first bytes when the file name
// says nothing useful: WebVTT's header, an ASS script section or SubRip's arrow.
func sniffFormat(data []byte) (Format, bool) {
	text := strings.TrimSpace(decodeText(data))
	if text == "" {
		return FormatSRT, false
	}
	head := text
	if len(head) > 512 {
		head = head[:512]
	}
	upper := strings.ToUpper(head)
	switch {
	case strings.HasPrefix(upper, "WEBVTT"):
		return FormatVTT, true
	case strings.Contains(upper, "[SCRIPT INFO]") || strings.Contains(upper, "[EVENTS]"):
		return FormatASS, true
	case strings.Contains(head, "-->"):
		if strings.Contains(head, ".") && !strings.Contains(head, ",") {
			return FormatVTT, true
		}
		return FormatSRT, true
	}
	return FormatSRT, false
}

// decodeText turns the file's bytes into UTF-8 text: UTF-8 with or without a
// BOM, UTF-16 with a BOM, or GB18030 when the bytes are not valid UTF-8.
func decodeText(data []byte) string {
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		return string(data[3:])
	}
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
		return decodeUTF16(data[2:], false)
	}
	if len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF {
		return decodeUTF16(data[2:], true)
	}
	if utf8.Valid(data) {
		return string(data)
	}
	if out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data); err == nil {
		return string(out)
	}
	return strings.ToValidUTF8(string(data), "\uFFFD")
}

// decodeUTF16 decodes UTF-16 code units, little- or big-endian, into UTF-8.
func decodeUTF16(b []byte, big bool) string {
	if len(b)%2 != 0 {
		b = b[:len(b)-1]
	}
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if big {
			units = append(units, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			units = append(units, uint16(b[i+1])<<8|uint16(b[i]))
		}
	}
	return string(utf16.Decode(units))
}

// cleanLines trims each line, drops empty ones and collapses the result into
// the text a cue shows.
func cleanLines(lines []string) []string {
	var out []string
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln != "" {
			out = append(out, ln)
		}
	}
	return out
}
