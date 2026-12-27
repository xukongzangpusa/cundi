// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package subtitle

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Source distinguishes caption files beside the video from tracks embedded in
// the container.
type Source uint8

const (
	// SourceExternal is a caption file on disk.
	SourceExternal Source = iota
	// SourceEmbedded is a subtitle elementary stream inside a local video.
	SourceEmbedded
)

// Candidate is one caption track available for a video: an external file or an
// embedded stream. Track is parsed when the caption was readable; Err says why a
// candidate the operator can still see in a picker could not be parsed.
type Candidate struct {
	// Path is the external caption file; empty for embedded tracks.
	Path string
	// Name is the file name or embedded track title shown in the picker.
	Name string
	// Format is the syntax the extension (or content) names.
	Format Format
	// Language is a coarse tag such as "zh-Hans", "zh-Hant", "en" or "ja";
	// empty means no tag the parser recognised.
	Language string
	// Forced marks a forced/signs-only track, listed after full captions.
	Forced bool
	// Track holds the parsed cues, nil when Err is set or for a bitmap track.
	Track *Track
	// Err is why the candidate could not be used.
	Err error

	// Source is external (default) or embedded in the video container.
	Source Source
	// StreamIndex is the FFmpeg stream index for embedded tracks, -1 otherwise.
	StreamIndex int
	// Title is the embedded stream's container title (may be empty).
	Title string
	// Default marks the container's default subtitle stream.
	Default bool
	// CodecLabel names the raw embedded codec (e.g. "mov_text", "pgssub").
	CodecLabel string
	// Bitmap marks an image-based embedded track (PGS/DVB/DVD), rendered as
	// pictures instead of text.
	Bitmap bool
}

// CueCount is how many cues the candidate holds, zero when it failed to parse.
func (c Candidate) CueCount() int {
	if c.Track == nil {
		return 0
	}
	return c.Track.Len()
}

// CandidateID returns the stable key used to remember an operator's choice.
// External files stay keyed by their path so prefs written by phase 1 keep
// working; embedded tracks use a composed key that survives reopens.
func (c Candidate) CandidateID() string {
	if c.Source == SourceExternal || c.Path != "" {
		return c.Path
	}
	return fmt.Sprintf("embedded:%d:%s:%s:%s",
		c.StreamIndex, strings.ToLower(c.CodecLabel), c.Language,
		strings.ToLower(strings.TrimSpace(c.Title)))
}

// Discover lists every caption file beside videoPath: files whose base name is
// the video's followed by nothing or by a separator ('.' or '_') and optional
// language/forced tags, with .srt, .vtt, .ass or .ssa extensions. The result is
// ordered for the default pick: Chinese before untagged before English, full
// captions before forced ones, SRT before VTT before ASS, then by name.
//
// A missing directory or unreadable file yields nil; a candidate whose file
// exists but does not parse is still listed with Err set, so the operator sees
// it and its reason instead of wondering where it went.
func Discover(videoPath string) []Candidate {
	dir := filepath.Dir(videoPath)
	base := strings.TrimSuffix(filepath.Base(videoPath), filepath.Ext(videoPath))
	if dir == "" || base == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Candidate
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		format, ok := FormatOf(name)
		if !ok {
			continue
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if len(stem) < len(base) || !strings.EqualFold(stem[:len(base)], base) {
			continue
		}
		rest := stem[len(base):]
		if rest != "" && rest[0] != '.' && rest[0] != '_' && rest[0] != ' ' {
			continue
		}
		lang, forced := parseTags(rest)
		path := filepath.Join(dir, name)
		c := Candidate{
			Path:        path,
			Name:        name,
			Format:      format,
			Language:    lang,
			Forced:      forced,
			Source:      SourceExternal,
			StreamIndex: -1,
		}
		track, perr := ParseFileLang(path, lang)
		if perr != nil {
			c.Err = perr
		} else {
			c.Track = track
		}
		out = append(out, c)
	}
	SortCandidates(out)
	return out
}

// SortCandidates orders external and embedded candidates for the default pick.
// External files come first (the operator placed them deliberately), then
// embedded tracks by default flag, full-before-forced, text-before-bitmap,
// language preference, format, stream index and name.
func SortCandidates(cands []Candidate) {
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if a.Source != b.Source {
			return a.Source == SourceExternal
		}
		if a.Source == SourceEmbedded && a.Default != b.Default {
			return a.Default
		}
		if a.Forced != b.Forced {
			return !a.Forced
		}
		if a.Bitmap != b.Bitmap {
			return !a.Bitmap
		}
		if ra, rb := languageRank(a.Language), languageRank(b.Language); ra != rb {
			return ra < rb
		}
		if a.Format != b.Format {
			return a.Format < b.Format
		}
		if a.StreamIndex != b.StreamIndex {
			return a.StreamIndex < b.StreamIndex
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
}

// languageRank is the default-pick preference: Simplified Chinese, Traditional
// Chinese, an untagged file, English, then any other named language.
func languageRank(lang string) int {
	switch lang {
	case "zh-Hans":
		return 0
	case "zh-Hant":
		return 1
	case "":
		return 2
	case "en":
		return 3
	default:
		return 4
	}
}

// parseTags reads the separator-led suffix after the video's base name, e.g.
// ".zh-Hans.forced", "_en", and returns the language and forced flag it names.
// Tokens it does not know (release group, "sdh", "default") are ignored.
func parseTags(rest string) (lang string, forced bool) {
	rest = strings.TrimSpace(rest)
	// Split on every separator a subtitle name uses. A compound token such as
	// "zh-Hans" keeps its hyphen because that hyphen is part of the tag.
	fields := strings.FieldsFunc(rest, func(r rune) bool {
		return r == '.' || r == '_' || r == ' ' || r == '&' || r == '+' || r == '/'
	})
	for _, raw := range fields {
		tok := strings.ToLower(strings.TrimSpace(raw))
		if tok == "" {
			continue
		}
		if isForcedToken(tok) {
			forced = true
			continue
		}
		if l := languageOfToken(tok); l != "" && lang == "" {
			lang = l
		}
	}
	return lang, forced
}

func isForcedToken(tok string) bool {
	switch tok {
	case "forced", "force", "forc", "forcedonly", "强制":
		return true
	}
	return false
}

// languageOfToken maps one lowercased tag to a coarse language. Chinese wins
// over the other half of a bilingual name like "chs&eng", because that is the
// caption a Chinese interface reads first.
func languageOfToken(tok string) string {
	switch tok {
	case "zh", "zho", "chi", "chs", "cn", "sc", "zh-cn", "zh-hans", "zh-sg", "gb", "gb2312", "简体", "简体中文", "中文", "简中":
		return "zh-Hans"
	case "zh-tw", "zh-hk", "zh-mo", "zh-hant", "cht", "tc", "tw", "hk", "big5", "繁体", "繁体中文", "繁中":
		return "zh-Hant"
	case "en", "eng", "english", "英文":
		return "en"
	case "ja", "jpn", "jp", "japanese", "日文", "日语":
		return "ja"
	case "ko", "kor", "kr", "korean", "韩文", "韩语":
		return "ko"
	case "fr", "fra", "fre", "french":
		return "fr"
	case "de", "deu", "ger", "german":
		return "de"
	case "es", "spa", "spanish":
		return "es"
	case "ru", "rus", "russian":
		return "ru"
	case "pt", "por", "portuguese":
		return "pt"
	case "it", "ita", "italian":
		return "it"
	}
	return ""
}
