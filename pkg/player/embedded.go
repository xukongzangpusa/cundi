// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package player

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"strings"
	"time"

	"github.com/asticode/go-astikit"
	"github.com/asticode/go-astiav"
)

const (
	// maxEmbeddedCues bounds extraction on malformed or huge caption tracks.
	maxEmbeddedCues = 100000
	// defaultEmbeddedCueDur is used when a decoder reports no display duration.
	defaultEmbeddedCueDur = 3 * time.Second
)

// BitmapRect is one decoded image-based caption rectangle, positioned in video
// pixel coordinates.
type BitmapRect struct {
	X, Y, W, H int
	Image      *image.RGBA
}

// EmbeddedCue is one caption interval from a container subtitle track. Lines
// holds text cues; Rects holds bitmap cues.
type EmbeddedCue struct {
	Start, End time.Duration
	Lines      []string
	Rects      []BitmapRect
}

// EmbeddedSubtitle is one subtitle elementary stream in a local video file.
// Bitmap tracks carry their metadata and stream index; their pictures are
// decoded lazily at playback time (see ExtractBitmapCue).
type EmbeddedSubtitle struct {
	Index    int
	Codec    string
	Language string
	Title    string
	Default  bool
	Forced   bool
	Bitmap   bool
	Cues     []EmbeddedCue
	Err      error
}

// ErrNotLocalFile marks a path that cannot be probed as a local video file.
var ErrNotLocalFile = errors.New("player: embedded subtitles require a local file")

// isTextSubtitleCodec reports whether FFmpeg's native decoder yields text for
// this codec id.
func isTextSubtitleCodec(id astiav.CodecID) bool {
	switch id {
	case astiav.CodecIDSubrip, astiav.CodecIDSrt,
		astiav.CodecIDAss, astiav.CodecIDSsa,
		astiav.CodecIDWebvtt, astiav.CodecIDMovText,
		astiav.CodecIDText, astiav.CodecIDHdmvTextSubtitle:
		return true
	}
	return false
}

// isBitmapSubtitleCodec reports image-based subtitle codecs (PGS/DVB/DVD/XSUB).
func isBitmapSubtitleCodec(id astiav.CodecID) bool {
	switch id {
	case astiav.CodecIDHdmvPgsSubtitle, astiav.CodecIDDvbSubtitle,
		astiav.CodecIDDvdSubtitle, astiav.CodecIDXsub:
		return true
	}
	return false
}

// embeddedCodecName names a subtitle codec canonically. decoderName would pick
// FFmpeg's deprecated "srt" alias ahead of "subrip".
func embeddedCodecName(id astiav.CodecID) string {
	switch id {
	case astiav.CodecIDSubrip, astiav.CodecIDSrt:
		return "subrip"
	case astiav.CodecIDAss, astiav.CodecIDSsa:
		return "ass"
	case astiav.CodecIDWebvtt:
		return "webvtt"
	case astiav.CodecIDMovText:
		return "mov_text"
	case astiav.CodecIDText:
		return "text"
	case astiav.CodecIDHdmvTextSubtitle:
		return "hdmv_text"
	case astiav.CodecIDHdmvPgsSubtitle:
		return "pgssub"
	case astiav.CodecIDDvbSubtitle:
		return "dvbsub"
	case astiav.CodecIDDvdSubtitle:
		return "dvdsub"
	case astiav.CodecIDXsub:
		return "xsub"
	default:
		return decoderName(id)
	}
}

// dictValue looks up one metadata key in an FFmpeg dictionary.
func dictValue(d *astiav.Dictionary, key string) string {
	if d == nil {
		return ""
	}
	e := d.Get(key, nil, 0)
	if e == nil {
		return ""
	}
	return strings.TrimSpace(e.Value())
}

// embeddedLanguage maps an ISO-639 container language tag onto the coarse tags
// the subtitle picker uses.
func embeddedLanguage(code string) string {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "zho", "chi", "zh", "zh-cn", "zh-hans", "chs":
		return "zh-Hans"
	case "zht", "zh-tw", "zh-hk", "zh-hant", "cht":
		return "zh-Hant"
	case "eng", "en":
		return "en"
	case "jpn", "ja":
		return "ja"
	case "kor", "ko":
		return "ko"
	case "fra", "fre", "fr":
		return "fr"
	case "deu", "ger", "de":
		return "de"
	case "spa", "es":
		return "es"
	case "rus", "ru":
		return "ru"
	case "por", "pt":
		return "pt"
	case "ita", "it":
		return "it"
	default:
		return ""
	}
}

// openLocalFormat opens a local file with a cancellable interrupter and returns
// its cleanup function. Network URLs are rejected: pkg/pull owns all network IO.
func openLocalFormat(ctx context.Context, path string) (*astiav.FormatContext, func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(path) == "" || strings.Contains(path, "://") {
		return nil, nil, ErrNotLocalFile
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, nil, err
	}
	if info.IsDir() {
		return nil, nil, ErrNotLocalFile
	}
	interrupter := astiav.NewIOInterrupter()
	fc := astiav.AllocFormatContext()
	if fc == nil {
		interrupter.Free()
		return nil, nil, errors.New("player: cannot allocate format context")
	}
	fc.SetIOInterrupter(interrupter)
	stop := make(chan struct{})
	watcherDone := make(chan struct{})
	go func() {
		defer close(watcherDone)
		select {
		case <-ctx.Done():
			interrupter.Interrupt()
		case <-stop:
		}
	}()
	cleanup := func() {
		close(stop)
		<-watcherDone
		fc.CloseInput()
		fc.Free()
		interrupter.Free()
	}
	if err := fc.OpenInput(path, nil, nil); err != nil {
		cleanup()
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		return nil, nil, fmt.Errorf("player: cannot open %s: %w", path, err)
	}
	if err := fc.FindStreamInfo(nil); err != nil {
		cleanup()
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		return nil, nil, fmt.Errorf("player: find stream info failed: %w", err)
	}
	return fc, cleanup, nil
}

// ExtractSubtitles reads local video file's embedded subtitle streams and
// decodes their text cues. Bitmap streams are listed with Bitmap set and their
// stream index, without pre-allocating pixels for the whole film.
//
// Only local files are accepted: FFmpeg never opens a network URL here, which
// stays the responsibility of pkg/pull.
func ExtractSubtitles(ctx context.Context, path string) ([]EmbeddedSubtitle, error) {
	fc, cleanup, err := openLocalFormat(ctx, path)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	byIndex := make(map[int]*EmbeddedSubtitle)
	var tracks []*EmbeddedSubtitle
	videoW, videoH := 0, 0
	for _, st := range fc.Streams() {
		cp := st.CodecParameters()
		if cp == nil {
			continue
		}
		if cp.MediaType() == astiav.MediaTypeVideo && videoW == 0 {
			videoW, videoH = cp.Width(), cp.Height()
		}
		if cp.MediaType() != astiav.MediaTypeSubtitle {
			continue
		}
		id := cp.CodecID()
		if !isTextSubtitleCodec(id) && !isBitmapSubtitleCodec(id) {
			continue
		}
		meta := st.Metadata()
		title := dictValue(meta, "title")
		if title == "" {
			title = dictValue(meta, "handler_name")
		}
		flags := astikit.BitFlags(st.DispositionFlags())
		tr := &EmbeddedSubtitle{
			Index:    st.Index(),
			Codec:    embeddedCodecName(id),
			Language: embeddedLanguage(dictValue(meta, "language")),
			Title:    title,
			Default:  flags&astikit.BitFlags(astiav.DispositionFlagDefault) != 0,
			Forced:   flags&astikit.BitFlags(astiav.DispositionFlagForced) != 0,
			Bitmap:   isBitmapSubtitleCodec(id),
		}
		byIndex[tr.Index] = tr
		tracks = append(tracks, tr)
	}
	if len(tracks) == 0 {
		return nil, nil
	}

	pkt := astiav.AllocPacket()
	if pkt == nil {
		return nil, errors.New("player: cannot allocate packet")
	}
	defer pkt.Free()

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		rerr := fc.ReadFrame(pkt)
		if errors.Is(rerr, astiav.ErrEof) {
			break
		}
		if rerr != nil {
			if errors.Is(rerr, astiav.ErrEagain) {
				continue
			}
			return nil, fmt.Errorf("player: read subtitle packet: %w", rerr)
		}
		tr := byIndex[pkt.StreamIndex()]
		if tr == nil || tr.Bitmap || tr.Err != nil || len(tr.Cues) >= maxEmbeddedCues {
			pkt.Unref()
			continue
		}
		st := fc.Streams()[pkt.StreamIndex()]
		cp := st.CodecParameters()
		ptsUS := int64(0)
		if pkt.Pts() != astiav.NoPtsValue {
			ptsUS = astiav.RescaleQ(pkt.Pts(), st.TimeBase(), astiav.NewRational(1, 1000000))
		}
		durationMS := int64(0)
		if pkt.Duration() > 0 {
			durationMS = astiav.RescaleQ(pkt.Duration(), st.TimeBase(), astiav.NewRational(1, 1000))
		}
		frames, derr := decodeSubtitlePacket(cp.CodecID(), cp.ExtraData(), videoW, videoH, pkt.Data(), ptsUS, durationMS)
		pkt.Unref()
		if derr != nil {
			tr.Err = derr
			continue
		}
		if len(frames) == 0 {
			continue
		}
		var lines []string
		var start, end time.Duration
		for _, f := range frames {
			if f.start > 0 {
				start = f.start
			}
			if f.end > end {
				end = f.end
			}
			if f.text != "" {
				lines = append(lines, strings.Split(strings.ReplaceAll(f.text, `\N`, "\n"), "\n")...)
			}
		}
		if len(lines) == 0 {
			continue
		}
		base := time.Duration(ptsUS) * time.Microsecond
		cue := EmbeddedCue{
			Start: base + start,
			End:   base + end,
			Lines: lines,
		}
		if cue.Start < 0 {
			cue.Start = 0
		}
		tr.Cues = append(tr.Cues, cue)
	}

	out := make([]EmbeddedSubtitle, 0, len(tracks))
	for _, tr := range tracks {
		finishEmbeddedCues(tr.Cues)
		out = append(out, *tr)
	}
	return out, nil
}

// finishEmbeddedCues fills open-ended intervals (decoders that report end==0)
// from the next cue's start or a short default.
func finishEmbeddedCues(cues []EmbeddedCue) {
	for i := range cues {
		if cues[i].End > cues[i].Start {
			continue
		}
		end := defaultEmbeddedCueDur
		if i+1 < len(cues) && cues[i+1].Start > cues[i].Start {
			end = cues[i+1].Start - cues[i].Start
		}
		cues[i].End = cues[i].Start + end
	}
}

// BitmapCue is one displayed interval of an image-based subtitle track.
type BitmapCue struct {
	Start, End time.Duration
	Rects      []BitmapRect
}

// ExtractBitmapCue decodes bitmap subtitle rectangles around pos from a local
// file. PGS/DVB tracks are indexed lazily this way instead of decoding every
// frame of a two-hour film up front.
func ExtractBitmapCue(ctx context.Context, path string, streamIndex int, pos time.Duration) ([]BitmapCue, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	fc, cleanup, err := openLocalFormat(ctx, path)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	var st *astiav.Stream
	videoW, videoH := 0, 0
	for _, s := range fc.Streams() {
		cp := s.CodecParameters()
		if cp == nil {
			continue
		}
		if cp.MediaType() == astiav.MediaTypeVideo && videoW == 0 {
			videoW, videoH = cp.Width(), cp.Height()
		}
		if s.Index() == streamIndex && cp.MediaType() == astiav.MediaTypeSubtitle {
			st = s
		}
	}
	if st == nil {
		return nil, fmt.Errorf("player: subtitle stream %d not found", streamIndex)
	}
	cp := st.CodecParameters()
	if pos < 0 {
		pos = 0
	}
	seekTS := astiav.RescaleQ(pos.Microseconds(), astiav.NewRational(1, 1000000), st.TimeBase())
	if serr := fc.SeekFrame(streamIndex, seekTS, astiav.NewSeekFlags(astiav.SeekFlagBackward)); serr != nil {
		return nil, fmt.Errorf("player: seek subtitle stream: %w", serr)
	}

	pkt := astiav.AllocPacket()
	if pkt == nil {
		return nil, errors.New("player: cannot allocate packet")
	}
	defer pkt.Free()

	var cues []BitmapCue
	var gaps []time.Duration
	window := pos + 4*time.Second
	for len(cues) < 64 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		rerr := fc.ReadFrame(pkt)
		if errors.Is(rerr, astiav.ErrEof) {
			break
		}
		if rerr != nil {
			if errors.Is(rerr, astiav.ErrEagain) {
				continue
			}
			return nil, fmt.Errorf("player: read bitmap subtitle: %w", rerr)
		}
		if pkt.StreamIndex() != streamIndex {
			pkt.Unref()
			continue
		}
		ptsUS := int64(0)
		if pkt.Pts() != astiav.NoPtsValue {
			ptsUS = astiav.RescaleQ(pkt.Pts(), st.TimeBase(), astiav.NewRational(1, 1000000))
		}
		pts := time.Duration(ptsUS) * time.Microsecond
		if pts > window {
			pkt.Unref()
			break
		}
		durationMS := int64(0)
		if pkt.Duration() > 0 {
			durationMS = astiav.RescaleQ(pkt.Duration(), st.TimeBase(), astiav.NewRational(1, 1000))
		}
		frames, derr := decodeSubtitlePacket(cp.CodecID(), cp.ExtraData(), videoW, videoH, pkt.Data(), ptsUS, durationMS)
		pkt.Unref()
		if derr != nil {
			return nil, derr
		}
		if len(frames) == 0 {
			gaps = append(gaps, pts)
			continue
		}
		cue := BitmapCue{Start: pts}
		for _, f := range frames {
			if f.start > 0 {
				cue.Start = pts + f.start
			}
			if f.end > 0 && pts+f.end > cue.End {
				cue.End = pts + f.end
			}
			if f.isBitmap && f.rgba != nil {
				cue.Rects = append(cue.Rects, BitmapRect{
					X: f.x, Y: f.y, W: f.w, H: f.h, Image: f.rgba,
				})
			}
		}
		if len(cue.Rects) > 0 {
			cues = append(cues, cue)
		} else {
			gaps = append(gaps, pts)
		}
	}
	// PGS has no explicit end time: close each cue at the next cue or clear.
	for i := range cues {
		if cues[i].End > cues[i].Start {
			continue
		}
		end := defaultEmbeddedCueDur
		for _, g := range gaps {
			if g > cues[i].Start && g-cues[i].Start < end {
				end = g - cues[i].Start
			}
		}
		if i+1 < len(cues) && cues[i+1].Start > cues[i].Start && cues[i+1].Start-cues[i].Start < end {
			end = cues[i+1].Start - cues[i].Start
		}
		cues[i].End = cues[i].Start + end
	}
	return cues, nil
}
