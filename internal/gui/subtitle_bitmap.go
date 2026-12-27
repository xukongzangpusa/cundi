// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"image"
	"image/draw"
	"math"
	"time"

	"github.com/xukongzangpusa/cundi/pkg/crash"
	"github.com/xukongzangpusa/cundi/pkg/player"
)

const subBitmapCacheLimit = 16

// bitmapCacheEntry holds one decoded bitmap cue and its rendered view.
type bitmapCacheEntry struct {
	cue  player.BitmapCue
	view subView
	key  string // viewW/viewH the view was laid out for
}

// bitmapTrackState is the per-cell runtime for an embedded bitmap subtitle
// track. All fields are main-thread only.
type bitmapTrackState struct {
	video       string
	streamIndex int
	cues        []bitmapCacheEntry
	loading     bool
	seq         uint64 // changed when the track is picked or the video changes
	lastLoadAt  time.Time
	lastLoadPos time.Duration
}

// bitmapSubtitleView finds the cue at the player's position or asks for a lazy
// decode around it. Returning an empty view hides the overlay until the cue
// arrives.
func (a *App) bitmapSubtitleView(cell *playerCell) subView {
	bt := cell.subBitmap
	if bt == nil || bt.video != cell.subVideo || cell.state != cellPlaying ||
		cell.video == nil || (cell.paused && cell.snap != nil) {
		return subView{}
	}
	pos := a.localPosition(cell) + cell.subDelay
	if pos < 0 {
		pos = 0
	}
	layoutKey := bitmapLayoutKey(cell)
	for i := range bt.cues {
		cue := bt.cues[i].cue
		if cue.Start <= pos && pos < cue.End {
			if bt.cues[i].key != layoutKey {
				bt.cues[i].view = bitmapRectsView(cell, cue.Rects)
				bt.cues[i].key = layoutKey
			}
			return bt.cues[i].view
		}
	}
	// Avoid seeking and decoding FFmpeg on every 100 ms watchdog tick when the
	// current position has no cue: retry after a short pause, or at once on a
	// seek far from the last attempt.
	jump := pos > bt.lastLoadPos+time.Second || pos+time.Second < bt.lastLoadPos
	if !bt.loading && (bt.lastLoadAt.IsZero() || jump || time.Since(bt.lastLoadAt) > 400*time.Millisecond) {
		bt.lastLoadAt = time.Now()
		bt.lastLoadPos = pos
		a.startBitmapCueLoad(a.cellIndexOf(cell), bt.video, bt.streamIndex, pos, bt.seq)
	}
	return subView{}
}

func bitmapLayoutKey(cell *playerCell) string {
	return image.Pt(int(cell.viewW), int(cell.viewH)).String()
}

// startBitmapCueLoad decodes nearby bitmap cues off the main thread and merges
// them into the cell's small LRU cache when it still shows the same track.
func (a *App) startBitmapCueLoad(i int, video string, streamIndex int, pos time.Duration, seq uint64) {
	if i < 0 || i >= len(a.playerPage.cells) {
		return
	}
	bt := a.playerPage.cells[i].subBitmap
	if bt == nil || bt.loading {
		return
	}
	bt.loading = true
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer crash.Recover("gui.loadBitmapCue")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cues, _ := player.ExtractBitmapCue(ctx, video, streamIndex, pos)
		a.post(func() {
			<-done
			if i >= len(a.playerPage.cells) {
				return
			}
			cell := &a.playerPage.cells[i]
			cur := cell.subBitmap
			if cur == nil || cur.seq != seq || cell.subVideo != video {
				return
			}
			cur.loading = false
			for _, cue := range cues {
				if len(cue.Rects) == 0 {
					continue
				}
				dup := false
				for _, existing := range cur.cues {
					if existing.cue.Start == cue.Start {
						dup = true
						break
					}
				}
				if !dup {
					cur.cues = append(cur.cues, bitmapCacheEntry{cue: cue})
				}
			}
			for len(cur.cues) > subBitmapCacheLimit {
				cur.cues = cur.cues[1:]
			}
			a.updateCellSubtitle(cell)
		})
	}()
}

// bitmapRectsView scales decoded bitmap rectangles (in video pixel
// coordinates) into cell DIPs, combining multi-region cues into one image.
func bitmapRectsView(cell *playerCell, rects []player.BitmapRect) subView {
	if len(rects) == 0 || cell.video == nil {
		return subView{}
	}
	picX, picY, picW, picH := subtitlePictureRect(cell)
	vw, vh := cell.video.Size()
	if vw <= 0 || vh <= 0 {
		vw, vh = 1920, 1080
	}
	type placed struct {
		img        *image.RGBA
		x, y, w, h float32
	}
	var items []placed
	minX, minY, maxX, maxY := float32(math.MaxFloat32), float32(math.MaxFloat32), float32(0), float32(0)
	for _, r := range rects {
		if r.Image == nil || r.W <= 0 || r.H <= 0 {
			continue
		}
		x := picX + float32(r.X)*picW/float32(vw)
		y := picY + float32(r.Y)*picH/float32(vh)
		w := float32(r.W) * picW / float32(vw)
		h := float32(r.H) * picH / float32(vh)
		if w < 1 {
			w = 1
		}
		if h < 1 {
			h = 1
		}
		items = append(items, placed{r.Image, x, y, w, h})
		if x < minX {
			minX = x
		}
		if y < minY {
			minY = y
		}
		if x+w > maxX {
			maxX = x + w
		}
		if y+h > maxY {
			maxY = y + h
		}
	}
	if len(items) == 0 {
		return subView{}
	}
	uw, uh := maxX-minX, maxY-minY
	if len(items) == 1 {
		it := items[0]
		return subView{
			Bitmap:  it.img,
			BitmapX: it.x, BitmapY: it.y,
			BitmapW: it.w, BitmapH: it.h,
		}
	}
	cw, ch := int(math.Ceil(float64(uw))), int(math.Ceil(float64(uh)))
	if cw <= 0 || ch <= 0 {
		return subView{}
	}
	combined := image.NewRGBA(image.Rect(0, 0, cw, ch))
	for _, it := range items {
		dx := int(math.Round(float64(it.x - minX)))
		dy := int(math.Round(float64(it.y - minY)))
		dw := int(math.Round(float64(it.w)))
		dh := int(math.Round(float64(it.h)))
		if dw <= 0 || dh <= 0 {
			continue
		}
		scaled := image.NewRGBA(image.Rect(0, 0, dw, dh))
		src := it.img.Bounds()
		for y := 0; y < dh; y++ {
			sy := src.Min.Y + y*src.Dy()/dh
			for x := 0; x < dw; x++ {
				sx := src.Min.X + x*src.Dx()/dw
				scaled.Set(x, y, it.img.RGBAAt(sx, sy))
			}
		}
		draw.Draw(combined, image.Rect(dx, dy, dx+dw, dy+dh), scaled, image.Point{}, draw.Over)
	}
	return subView{
		Bitmap:  combined,
		BitmapX: minX, BitmapY: minY,
		BitmapW: uw, BitmapH: uh,
	}
}
