// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/pkg/crash"
	"github.com/xukongzangpusa/cundi/pkg/player"
)

// captureSnapshot saves the picture the active window shows right now. The
// stream keeps running: the decoder copies its latest frame on demand, the PNG
// is written off the main thread, and the newest copy replaces the cell's
// snapshot, so a window that stops later shows what the operator last kept.
func (a *App) captureSnapshot() {
	i := a.playerPage.active
	if a.focusCell >= 0 {
		i = a.focusCell
	}
	a.captureCell(i)
}

// captureCell is captureSnapshot for the window the pointer named, so the
// per-cell hover button keeps its own picture instead of whatever happens to
// be active.
func (a *App) captureCell(i int) {
	if i < 0 || i >= len(a.playerPage.cells) {
		return
	}
	cell := &a.playerPage.cells[i]
	if cell.state != cellPlaying || cell.stream == nil {
		a.toast(T("err.noPictureToSnap"))
		return
	}
	img := cell.stream.Snapshot()
	if img == nil {
		a.toast(T("err.noPictureToSnap"))
		return
	}
	// Compose the caption on a copy owned by this snapshot if it is currently
	// visible; the player's frame buffer is never modified.
	spec := a.snapshotSubtitleSpec(cell, img)
	if spec.Text != "" || spec.Bitmap != nil {
		spec.apply(img)
	}
	addr := cell.addr
	name := snapshotName(cell)
	go func() {
		defer crash.Recover("gui.saveSnapshot")
		path, err := saveSnapshot(name, addr, img)
		a.post(func() {
			if err != nil {
				a.toast(T("err.snapshotFailed") + message(err))
				return
			}
			// The address must still be the one the picture came from: a window
			// bound to something else in the meantime keeps its own snapshot.
			if cell.addr == addr {
				cell.snap = ui.NewBitmap(img)
			}
			a.toast(T("msg.snapshotSaved") + filepath.Base(path))
			a.playerChanged()
		})
	}()
}

// composePausedStill captures the current frame with the visible caption
// composited into it, so a paused window shows the same picture as a manual
// snapshot while the live overlay stays hidden to avoid double drawing.
func (a *App) composePausedStill(cell *playerCell, s *player.Stream) {
	if s == nil {
		return
	}
	img := s.Snapshot()
	if img == nil {
		return
	}
	a.snapshotSubtitleSpec(cell, img).apply(img)
	cell.snap = ui.NewBitmap(img)
}

// snapshotName is what the stream calls itself: the bound source's name, the file
// name of a local path, or the readable part of a pasted address.
func snapshotName(cell *playerCell) string {
	switch {
	case cell.sourceName != "":
		return cell.sourceName
	case cell.local:
		return sourceNameFromPath(cell.addr)
	default:
		return sourceNameFromURL(cell.addr)
	}
}

// keepSnapshot writes a picture the view already shows — the first frame of a
// successful pull — off the main thread. A failure only tells the operator
// instead of interrupting the picture.
func (a *App) keepSnapshot(addr, name string, img *image.RGBA) {
	go func() {
		defer crash.Recover("gui.keepSnapshot")
		if _, err := saveSnapshot(name, addr, img); err != nil {
			a.post(func() { a.toast(T("err.snapshotSaveFailed") + message(err)) })
		}
	}()
}

// snapshotRoot is where kept pictures live: a snapshots folder beside the
// executable, so the stills stay with the build instead of hiding in the user
// profile. It is a variable so tests can point the writer at a temporary
// directory.
var snapshotRoot = func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(exe), "snapshots"), nil
}

// saveSnapshot writes the picture as a PNG under the snapshot root, one folder
// per stream, so every kept still stays on disk while the newest is the one a
// window shows when it is not playing.
func saveSnapshot(name, addr string, img image.Image) (string, error) {
	root, err := snapshotRoot()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, snapshotFolder(name, addr))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	// Two pictures can be taken within one clock tick, where the timestamp would
	// name both the same; the sequence number keeps every file and keeps names in
	// the order the pictures were taken.
	now := time.Now()
	prefix := fmt.Sprintf("%s-%09d", now.Format("20060102-150405"), now.Nanosecond())
	for seq := 0; seq < 1000; seq++ {
		path := filepath.Join(dir, fmt.Sprintf("%s-%03d.png", prefix, seq))
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if err := png.Encode(f, img); err != nil {
			_ = f.Close()
			_ = os.Remove(path)
			return "", err
		}
		if err := f.Close(); err != nil {
			return "", err
		}
		return path, nil
	}
	return "", fmt.Errorf(T("err.snapshotTooManyNames"), prefix)
}

// snapshotFolder names one stream's folder: the stream name, a readable tail of
// its address and a short hash. The name says what the folder holds, the tail
// separates two streams of the same name, and the hash separates two addresses
// that reduce to the same text.
func snapshotFolder(name, addr string) string {
	sum := sha1.Sum([]byte(addr))
	folder := sanitizeFolderName(name)
	if folder == "" {
		folder = T("info.stream")
	}
	if frag := sanitizeFolderName(addrFragment(addr)); frag != "" {
		folder += "-" + frag
	}
	return folder + "-" + hex.EncodeToString(sum[:4])
}

// addrFragment is the readable tail of an address: the last segment of its path
// or file name, with the query string dropped.
func addrFragment(addr string) string {
	a := addr
	if i := strings.IndexAny(a, "?#"); i >= 0 {
		a = a[:i]
	}
	a = strings.TrimRight(a, "/\\")
	if i := strings.LastIndexAny(a, "/\\"); i >= 0 {
		a = a[i+1:]
	}
	return a
}

// sanitizeFolderName keeps letters, digits, dashes, underscores and dots, turns
// everything else into a dash, and bounds the length. A URL carries characters
// a directory name cannot, while a Chinese stream name must survive as it is.
func sanitizeFolderName(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= 48 {
			break
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
		n++
	}
	return strings.Trim(b.String(), "-.")
}
