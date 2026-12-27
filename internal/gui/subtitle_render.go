// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Snapshot subtitles are rasterized with pure Go (x/image/font) instead of
// FFmpeg drawtext: the slim FFmpeg build has no filters and no font dependency,
// and Go already renders the identical cue text on screen.

var (
	subFontMu    sync.Mutex
	subFont      *opentype.Font
	subFontTried bool
	subFontFaces = make(map[int]font.Face)
)

// subtitleFontPaths lists the system CJK fonts in discovery order. Linux
// installs fonts-noto-cjk as a runtime dependency; Windows ships Microsoft
// YaHei.
func subtitleFontPaths() []string {
	if runtime.GOOS == "windows" {
		win := os.Getenv("WINDIR")
		if win == "" {
			win = `C:\Windows`
		}
		return []string{
			filepath.Join(win, "Fonts", "msyh.ttc"),
			filepath.Join(win, "Fonts", "msyhbd.ttc"),
			filepath.Join(win, "Fonts", "Deng.ttf"),
			filepath.Join(win, "Fonts", "simhei.ttf"),
			filepath.Join(win, "Fonts", "simsun.ttc"),
		}
	}
	return []string{
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
	}
}

// subtitleFontFace returns a cached face at the requested pixel size, or an
// error when no usable system font was found.
func subtitleFontFace(sizePx float32) (font.Face, error) {
	key := int(math.Round(float64(sizePx)))
	if key < 6 {
		key = 6
	}
	if key > 128 {
		key = 128
	}
	subFontMu.Lock()
	defer subFontMu.Unlock()
	if !subFontTried {
		subFontTried = true
		for _, path := range subtitleFontPaths() {
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			coll, err := opentype.ParseCollection(data)
			if err != nil || coll.NumFonts() == 0 {
				continue
			}
			f, err := coll.Font(0)
			if err != nil {
				continue
			}
			subFont = f
			break
		}
	}
	if subFont == nil {
		return nil, fmt.Errorf("subtitle: no CJK system font found")
	}
	if face, ok := subFontFaces[key]; ok {
		return face, nil
	}
	face, err := opentype.NewFace(subFont, &opentype.FaceOptions{
		Size:    float64(key),
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil, err
	}
	subFontFaces[key] = face
	return face, nil
}

// subtitlePictureRect computes the displayed picture rectangle inside a cell
// under Fit(Contain), matching the overlay's letterbox math.
func subtitlePictureRect(cell *playerCell) (picX, picY, picW, picH float32) {
	cw, ch := cell.viewW, cell.viewH
	if cw <= 0 || ch <= 0 {
		cw, ch = 640, 360
	}
	picW, picH = cw, ch
	if cell.video != nil {
		if vw, vh := cell.video.Size(); vw > 0 && vh > 0 {
			cellAspect := cw / ch
			videoAspect := float32(vw) / float32(vh)
			if videoAspect > cellAspect {
				picH = cw / videoAspect
			} else {
				picW = picH * videoAspect
			}
		}
	}
	picX, picY = (cw-picW)/2, (ch-picH)/2
	return picX, picY, picW, picH
}

// subSnapshotSpec is the immutable description of what a snapshot should
// composite, captured on the main thread and applied to the decoded frame.
type subSnapshotSpec struct {
	Text        string
	Bitmap      *image.RGBA
	SizePx      float32
	BottomPx    float32
	BitmapX     float32
	BitmapY     float32
	BitmapW     float32
	BitmapH     float32
	ViewW       float32
	ViewH       float32
	PicW        float32
	PicH        float32
	FrameW      int
	FrameH      int
	SourceLabel string
}

// snapshotSubtitleSpec returns the subtitle to burn into a still, or a zero
// spec when captions are off or no cue is visible.
func (a *App) snapshotSubtitleSpec(cell *playerCell, img image.Image) subSnapshotSpec {
	var spec subSnapshotSpec
	if cell == nil || cell.sub == nil || cell.state != cellPlaying || cell.video == nil || !a.subtitleSnapshot {
		return spec
	}
	v := cell.subView
	if v.Text == "" && v.Bitmap == nil {
		return spec
	}
	_, _, picW, picH := subtitlePictureRect(cell)
	if picW <= 0 || picH <= 0 {
		return spec
	}
	b := img.Bounds()
	spec = subSnapshotSpec{
		Text:        v.Text,
		Bitmap:      v.Bitmap,
		SizePx:      v.Size,
		BottomPx:    v.Bottom,
		BitmapX:     v.BitmapX,
		BitmapY:     v.BitmapY,
		BitmapW:     v.BitmapW,
		BitmapH:     v.BitmapH,
		ViewW:       cell.viewW,
		ViewH:       cell.viewH,
		PicW:        picW,
		PicH:        picH,
		FrameW:      b.Dx(),
		FrameH:      b.Dy(),
		SourceLabel: cell.sourceName,
	}
	return spec
}

// apply composites the caption onto a frame copy. It never mutates the
// player's frame buffer.
func (s subSnapshotSpec) apply(dst *image.RGBA) *image.RGBA {
	if dst == nil || s.FrameW <= 0 || s.FrameH <= 0 {
		return dst
	}
	b := dst.Bounds()
	if b.Dx() != s.FrameW || b.Dy() != s.FrameH {
		s.FrameW, s.FrameH = b.Dx(), b.Dy()
	}
	scale := float32(s.FrameH) / s.PicH
	if scale <= 0 {
		return dst
	}
	// The overlay bottom includes the letterbox top offset; the snapshot frame
	// is only the picture, so subtract it before scaling.
	letterboxTop := (s.ViewH - s.PicH) / 2
	gap := s.BottomPx - letterboxTop
	if s.Bitmap != nil {
		drawBitmapSubtitle(dst, s, scale)
		return dst
	}
	if s.Text == "" {
		return dst
	}
	size := s.SizePx * scale
	face, err := subtitleFontFace(size)
	if err != nil {
		slog.Warn("subtitle snapshot: font unavailable", "err", err)
		return dst
	}
	bottom := gap * scale
	if bottom < 0 {
		bottom = 0
	}
	if err := renderSubtitleText(dst, s.Text, face, bottom); err != nil {
		slog.Warn("subtitle snapshot: render failed", "err", err)
	}
	return dst
}

// renderSubtitleText wraps text to 94% of the frame width, keeps at most two
// visual lines with an ellipsis and paints shadow, stroke and white fill over
// the frame's bottom area using the overlay's relative placement.
func renderSubtitleText(dst *image.RGBA, text string, face font.Face, bottom float32) error {
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	maxW := float64(w) * 0.94
	lines := wrapSubtitleLines(text, face, maxW)
	if len(lines) == 0 {
		return nil
	}
	metrics := face.Metrics()
	lineH := float64(metrics.Height) / 64
	ascent := float64(metrics.Ascent) / 64
	descent := float64(metrics.Descent) / 64
	if lineH <= 0 {
		lineH = float64(metrics.Ascent+metrics.Descent) / 64
	}
	blockH := float32(lineH * float64(len(lines)))
	baseline0 := float32(h) - bottom - float32(descent) - blockH + float32(ascent)
	if baseline0 < float32(ascent) {
		baseline0 = float32(ascent)
	}

	glyph := image.NewAlpha(dst.Bounds())
	stroke := image.NewAlpha(dst.Bounds())
	drawer := &font.Drawer{Dst: glyph, Src: image.Opaque, Face: face}
	for idx, ln := range lines {
		tw := font.MeasureString(face, ln).Ceil()
		x := fixed.I((w - tw) / 2)
		y := fixed.I(int(math.Round(float64(baseline0) + float64(idx)*lineH)))
		drawer.Dot = fixed.P(x.Round(), y.Round())
		drawer.DrawString(ln)
	}

	// Stroke: eight offsets around the glyph mask, matching the 2.5 px outline
	// on the live overlay.
	radius := int(math.Round(float64(lineH) * 0.09))
	if radius < 1 {
		radius = 1
	}
	for dy := -radius; dy <= radius; dy += radius {
		for dx := -radius; dx <= radius; dx += radius {
			if dx == 0 && dy == 0 {
				continue
			}
			draw.DrawMask(stroke, dst.Bounds(), image.Opaque, image.Point{}, glyph, image.Pt(dx, dy), draw.Over)
		}
	}

	shadowColor := color.RGBA{0, 0, 0, 210}
	strokeColor := color.RGBA{0, 0, 0, 200}
	textColor := color.RGBA{255, 255, 255, 247}
	draw.DrawMask(dst, dst.Bounds(), image.NewUniform(shadowColor), image.Point{}, glyph, image.Pt(0, 1), draw.Over)
	draw.DrawMask(dst, dst.Bounds(), image.NewUniform(strokeColor), image.Point{}, stroke, image.Point{}, draw.Over)
	draw.DrawMask(dst, dst.Bounds(), image.NewUniform(textColor), image.Point{}, glyph, image.Point{}, draw.Over)
	return nil
}

// wrapSubtitleLines mirrors the live overlay's 2-line, 94%-width presentation.
func wrapSubtitleLines(text string, face font.Face, maxW float64) []string {
	var out []string
	for _, logical := range strings.Split(text, "\n") {
		words := splitSubtitleWords(logical)
		cur := ""
		for _, w := range words {
			next := cur + w
			if cur != "" && measuredWidth(face, next) > maxW {
				out = appendTruncatedLine(out, cur, face, maxW)
				cur = strings.TrimLeft(w, " ")
				if measuredWidth(face, cur) > maxW {
					out = appendTruncatedLine(out, cur, face, maxW)
					cur = ""
				}
				continue
			}
			cur = next
		}
		if cur != "" {
			out = appendTruncatedLine(out, cur, face, maxW)
		}
	}
	if len(out) > 2 {
		out = out[:2]
		out[1] = truncateToWidth(out[1], face, maxW)
	}
	return out
}

// appendTruncatedLine keeps a cue's first two visual lines.
func appendTruncatedLine(out []string, line string, face font.Face, maxW float64) []string {
	if len(out) >= 2 {
		return out
	}
	return append(out, truncateToWidth(line, face, maxW))
}

func measuredWidth(face font.Face, s string) float64 {
	return float64(font.MeasureString(face, s).Ceil())
}

func truncateToWidth(s string, face font.Face, maxW float64) string {
	if measuredWidth(face, s) <= maxW {
		return s
	}
	runes := []rune(strings.TrimSpace(s))
	for len(runes) > 1 {
		runes = runes[:len(runes)-1]
		cand := strings.TrimSpace(string(runes)) + "…"
		if measuredWidth(face, cand) <= maxW {
			return cand
		}
	}
	return "…"
}

// splitSubtitleWords breaks Latin text at spaces and CJK text per rune so long
// Chinese captions wrap like the UI's label renderer.
func splitSubtitleWords(s string) []string {
	var out []string
	var buf []rune
	for _, r := range s {
		if r == ' ' {
			if len(buf) > 0 {
				out = append(out, string(buf))
				buf = nil
			}
			out = append(out, " ")
			continue
		}
		if r >= 0x2E80 && buf != nil {
			out = append(out, string(buf))
			buf = nil
		}
		buf = append(buf, r)
		if r >= 0x2E80 {
			out = append(out, string(buf))
			buf = nil
		}
	}
	if len(buf) > 0 {
		out = append(out, string(buf))
	}
	return out
}

// drawBitmapSubtitle scales one or more decoded bitmap caption rectangles from
// cell coordinates onto the snapshot's video frame.
func drawBitmapSubtitle(dst *image.RGBA, s subSnapshotSpec, scale float32) {
	if s.Bitmap == nil {
		return
	}
	// Bitmap positions are in cell DIPs relative to the picture's top-left.
	letterboxLeft := (s.ViewW - s.PicW) / 2
	letterboxTop := (s.ViewH - s.PicH) / 2
	x := int(math.Round(float64((s.BitmapX - letterboxLeft) * scale)))
	y := int(math.Round(float64((s.BitmapY - letterboxTop) * scale)))
	w := int(math.Round(float64(s.BitmapW * scale)))
	h := int(math.Round(float64(s.BitmapH * scale)))
	if w <= 0 || h <= 0 {
		return
	}
	// Nearest-neighbour scaling keeps straight alpha crisp without pulling in
	// external image libraries.
	scaled := image.NewRGBA(image.Rect(0, 0, w, h))
	src := s.Bitmap.Bounds()
	for dy := 0; dy < h; dy++ {
		sy := src.Min.Y + dy*src.Dy()/h
		for dx := 0; dx < w; dx++ {
			sx := src.Min.X + dx*src.Dx()/w
			scaled.Set(dx, dy, s.Bitmap.RGBAAt(sx, sy))
		}
	}
	draw.Draw(dst, image.Rect(x, y, x+w, y+h), scaled, image.Point{}, draw.Over)
}
