// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/capture"
	"github.com/xukongzangpusa/cundi/internal/pull"
)

// The 播放器 page pulls addresses the operator types instead of channels a node
// answers: every cell owns one pull, one decoder and (when audible) one output
// device, so stopping or clearing a cell releases exactly that cell. The page's
// global audio switch owns every audio chain: while it is off no audio decoder,
// resampler or waveOut handle exists anywhere on the page.

// playerSplits are the grid sizes the toolbar offers.
var playerSplits = []int{1, 4, 9, 16, 25, 36, 49, 64}

// playerCols is the number of columns and rows of a split: every split is a
// perfect square, so both are its root.
func playerCols(split int) int {
	n := int(math.Round(math.Sqrt(float64(split))))
	if n < 1 {
		return 1
	}
	if n > 8 {
		return 8
	}
	return n
}

// protocolLabel is what the address bar shows for a detected transport.
func protocolLabel(p pull.Protocol) string {
	switch p {
	case pull.ProtoFLV:
		return "HTTP-FLV"
	case pull.ProtoWSFLV:
		return "WS-FLV"
	case pull.ProtoHLS:
		return "HLS"
	case pull.ProtoRTMP:
		return "RTMP"
	case pull.ProtoRTSP:
		return "RTSP"
	case pull.ProtoWebRTC:
		return "WebRTC"
	case pull.ProtoGB28181:
		return "GB28181"
	default:
		return ""
	}
}

// videoExtensions are the local containers FFmpeg can demux here.
var videoExtensions = map[string]bool{
	".mp4": true, ".mkv": true, ".mov": true, ".avi": true, ".webm": true,
	".m4v": true, ".wmv": true, ".flv": true, ".ts": true, ".mpg": true,
	".mpeg": true, ".3gp": true, ".rmvb": true, ".rm": true, ".asf": true,
	".vob": true, ".m2ts": true, ".mts": true, ".ogv": true, ".divx": true,
	".f4v": true, ".3g2": true, ".m2v": true, ".mxf": true, ".wtv": true,
	// A packet capture is read back into the PS stream it recorded, so the wall
	// accepts it where it accepts any other local file.
	".pcap": true, ".cap": true, ".pcapng": true, ".rtp": true,
}

// localFilePath turns a file:// URL into the path FFmpeg opens, including the
// Windows /C:/ form a browser produces.
func localFilePath(raw string) string {
	if !strings.HasPrefix(strings.ToLower(raw), "file://") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	p := u.Path
	if runtime.GOOS == "windows" {
		if len(p) > 2 && p[0] == '/' && p[2] == ':' {
			p = p[1:]
		}
		p = filepath.FromSlash(p)
	}
	return p
}

// isVideoFile reports whether an address is a local file this build can play.
func isVideoFile(raw string) bool {
	if strings.Contains(raw, "://") && !strings.HasPrefix(strings.ToLower(raw), "file://") {
		return false
	}
	p := localFilePath(raw)
	if videoExtensions[strings.ToLower(filepath.Ext(p))] {
		return true
	}
	// A capture the media server wrote (e.g. the /api/ctrl/rtp_dump endpoint) may
	// carry no known extension; let the header decide before refusing the file, so
	// an extensionless dump still counts as a local file and opens as a capture.
	return capture.SniffFile(p)
}

// addressLabel is the chip a source row shows: a transport, or 本地 for a file.
func addressLabel(addr string) string {
	if p := pull.Detect(addr); p != "" {
		return protocolLabel(p)
	}
	if isVideoFile(addr) {
		return T("wall.local")
	}
	return ""
}

// ---- page layout ----

func (a *App) playerPageView(c *ui.Context) {
	// The wall is framed the way Trae frames its content: the top bar, the play
	// list and the chrome above are one fill, and the pictures sit in a single
	// rounded black card. The card fills the workspace edge to edge — bottom, left
	// and right — so its corners round exactly like the window's; only the top
	// keeps the chrome gap under the menu.
	ui.Column(c).Fill().FillWidth().Background(c.Theme().Background).
		Padding(8, 0, 0, 0).Children(func() {
		ui.Column(c).Grow(1).FillWidth().Background(a.stageFill()).
			Clip().Children(func() {
			a.playerGridArea(c)
			a.playerToolbar(c)
		})
	})
}

// wallIdle is how long the transport stays after the pointer stops moving.
const wallIdle = 2 * time.Second

// playerGridArea is the picture area with the transport floating over its foot.
// Any pointer movement over the pictures brings it up; it fades when the pointer
// leaves or rests still for wallIdle. A file shows a seekable bar with its total
// duration; a live window shows a full bar and the time it has played.
func (a *App) playerGridArea(c *ui.Context) {
	area := ui.Box(c).Grow(1).FillWidth()
	area.Children(func() {
		areaRect := area.Bounds()
		if areaRect.W > 0 {
			a.playerOrigin = [2]float32{areaRect.X, areaRect.Y}
		}
		x, y, over := area.PointerPosition()
		now := c.Now()
		if over {
			if !a.wallPointerOn || x != a.wallPointerX || y != a.wallPointerY {
				a.wallPointerAt = now
			}
			a.wallPointerOn = true
			a.wallPointerX, a.wallPointerY = x, y
		} else {
			a.wallPointerOn = false
		}
		near := over && now.Sub(a.wallPointerAt) < wallIdle
		if near {
			// Wake once more when the idle period is up, so the bar hides even
			// with the pointer resting still on the picture.
			c.After(wallIdle - now.Sub(a.wallPointerAt))
		}
		// A key seek wakes the bar as if the pointer had moved: the arrows are
		// how a film is scrubbed without reaching for the mouse.
		held := a.transportKeyHold(c)
		alpha := a.chromeOpacityAfter(near || held, held, 0, c)
		// The picked window's outline rides with the bar: it is settled before
		// the pictures paint, so both appear and clear at the same speed and the
		// wall always names its selection while the controls are on it.
		a.chromeAlpha = alpha
		a.playerGrid(c)
		if alpha <= 0.01 {
			return
		}
		target := a.transportTarget()
		if target < 0 {
			return
		}
		// Dense walls dock the transport in the toolbar, so the picture area
		// draws no floating capsule at all.
		if a.transportInToolbar() {
			return
		}
		w := areaRect.W
		// The capsule keeps the picture visible on both sides: three fifths of
		// the wall, and never wider than a player window's own bar.
		width := w * 0.60
		if width > 660 {
			width = 660
		}
		if width < 300 {
			width = 300
		}
		if w-24 < width {
			width = w - 24
		}
		// 44 clears the bottom row's own label and switches, so the transport
		// never sits on top of the controls the pointer came for.
		a.transportWidth = width
		ui.Box(c).Absolute().Left((w - width) / 2).Width(width).Bottom(44).
			Opacity(alpha).Children(func() {
			cell := &a.playerPage.cells[target]
			switch {
			case cell.local && cell.video != nil && cell.stream != nil:
				a.localTransport(c, target)
			case !cell.local && cell.video != nil && cell.state == cellPlaying:
				a.liveTransport(c, target)
			default:
				a.idleTransport(c, target)
			}
		})
	})
}

// transportTarget is the selected window: the bar controls that window's
// timeline and sound, whether it is playing, stopped or still empty.
func (a *App) transportTarget() int {
	st := &a.playerPage
	if st.active < 0 || st.active >= st.split {
		return -1
	}
	return st.active
}

func (a *App) playerGrid(c *ui.Context) {
	n := playerCols(a.playerPage.split)
	// The prototype tiles the pictures with a 4px gutter and a 6px inset: enough
	// room for a slot's own rounded corner, no more. 播放模式 and
	// 多画面全屏 go edge to edge, so the picture is the window.
	pad, gap := float32(6), float32(4)
	if a.bareMode || a.gridFullScreen {
		pad, gap = 0, 0
	}
	a.gridEnter = a.gridSplitSeen != a.playerPage.split
	a.gridSplitSeen = a.playerPage.split
	// The grid takes the page above the docked control bar; the transport
	// floats over the foot while the pointer is moving over the pictures.
	ui.Column(c).Grow(1).FillWidth().Gap(gap).Padding(pad).Background(a.stageFill()).Children(func() {
		for r := 0; r < n; r++ {
			r := r
			ui.Row(c).Grow(1).FillWidth().Gap(gap).Children(func() {
				for col := 0; col < n; col++ {
					a.playerCellView(c, r*n+col)
				}
			})
		}
	})
}

func (a *App) playerCellView(c *ui.Context, i int) {
	p := colors(c)
	st := &a.playerPage
	cell := &st.cells[i]
	sk := a.inkSet(c, cell)
	// A live stream that stops — a dropped connection reads EOF, a decode gives
	// up with an error — frees the cell here, on the main thread, before this
	// frame paints it, and starts the reconnect that keeps the window alive.
	if cell.state == cellPlaying && cell.video != nil {
		if err := cell.video.Err(); err != nil {
			a.playerCellFailed(i, err)
		} else if cell.video.Ended() {
			// Only a finished play ends the cell; a paused one keeps its picture,
			// its transport and its place.
			a.playerCellFailed(i, errStreamEnded)
		}
	}
	// No slot wears a frame at rest: the bed tone alone places it on the stage,
	// and the pointer answers with a wash, not a line. Selection is not a frame
	// at all — four corner brackets carry it (see cellBrackets).
	t := c.Theme()
	radius := float32(6)
	if a.bareMode || a.gridFullScreen {
		radius = 0
	}
	box := ui.Box(c).Grow(1).FillHeight().Background(a.cellBed(cell)).Radius(radius).Clip().
		Cursor(ui.CursorPointer).
		OnClick(func() { a.selectPlayerCell(i) })
	hovered := box.Hovered()
	// A jump from the event panel flashes the window, so the operator can find
	// the one an entry named.
	if a.flashCell == i {
		if time.Now().Before(a.flashUntil) {
			box.Border(2, p.liveTag)
			c.After(time.Until(a.flashUntil))
		} else {
			a.flashCell = -1
		}
	}
	// A new split slides its slots up into place once, 5px over a quarter second.
	if a.gridEnter {
		box.Jump("cellin", 5)
	}
	if dy := box.AnimateTo("cellin", 0, ui.Animation{Duration: 250 * time.Millisecond}); dy != 0 {
		box.Translate(0, dy)
	}
	dropOver := false
	if over, ok := ui.DragOver[sourceDrag](box); ok && over != "" {
		dropOver = true
	}
	box = box.Children(func() {
		if hovered {
			ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
				Background(t.Text.Alpha(0.05)).IgnoreInput(true)
		}
		a.playerCellStage(c, i)
		a.cellBrackets(c, i, radius)
		// Up/Down answer on the window that owns the sound: the speaker and the
		// level ride in the picture's top-left corner, and the picture itself is
		// the label, so no window number travels with them.
		showedLevel := a.volumePill(c, i)
		// A recording is announced in the window's top-right corner, always on:
		// the operator wants to see it without hunting for a button, and the
		// hover actions sit a row below so the two never fight over the corner.
		// 播放模式 keeps it too — the recording is happening whatever the chrome says.
		//
		// 录像在窗口右上角常显：操作员不用找按钮就能看到，hover 操作退到下一行，
		// 两者不抢角落。播放模式同样显示——录像正在发生，与界面chrome无关。
		if cell.recording {
			ui.Row(c).Absolute().Right(6).Top(6).Gap(5).AlignItems(ui.Center).IgnoreInput(true).Children(func() {
				dot(c, ui.Hex("#ff453a"), 7)
				ui.Text(c, T("wall.recording")).FontSize(11).Bold().
					TextColor(ui.RGBA(255, 255, 255, 0.95)).TextShadow(0, 1, 3, ui.RGBA(0, 0, 0, 0.7)).SingleLine()
			})
		}
		// 播放模式 shows the picture alone: no source name and no per-cell
		// buttons over the image.
		if a.bareMode {
			return
		}
		playing := cell.state == cellPlaying && !cell.paused
		// The picked window states itself with one 6px dot of the accent while
		// it plays; the brackets around it say which window is picked.
		if !showedLevel && playing && i == st.active {
			ui.Box(c).Absolute().Left(8).Top(8).Size(6, 6).Radius(999).
				Background(t.Accent).IgnoreInput(true)
		}
		// The sound follows one window: a small speaker and a green dot in the
		// free top-right corner, gone while the pointer is on the window so the
		// hover actions own that corner alone.
		if !showedLevel && st.audioOn && i == st.audioFocus && cell.audio && playing && !box.Hovered() {
			ui.Row(c).Absolute().Right(8).Top(7).Gap(4).AlignItems(ui.Center).
				IgnoreInput(true).Children(func() {
				icon(c, "volume", 13, ui.RGBA(255, 255, 255, 0.8))
				dot(c, ui.Hex("#30d158"), 4)
			})
		}
		// The name is plain text on the picture with one soft shadow behind it —
		// no chip, no seal. A slot with no picture wears the panel's muted ink
		// instead, where white would paint nothing on paper.
		if cell.sourceName != "" {
			ink, shade := ui.RGBA(255, 255, 255, 0.78), ui.RGBA(0, 0, 0, 0.7)
			if !a.cellShowsPicture(cell) {
				ink, shade = sk.muted, ui.Transparent
			}
			meta := ""
			if cell.local && cell.video != nil {
				if d := cell.video.Duration(); d > 0 {
					meta = mediaClock(d)
				}
			}
			ui.Row(c).Absolute().Left(9).Bottom(7).MaxWidthPercent(82).Gap(6).
				AlignItems(ui.Center).Children(func() {
				ui.Text(c, cell.sourceName).FontSize(11).TextColor(ink).
					TextShadow(0, 1, 3, shade).SingleLine().Ellipsis("…").Tooltip(cell.sourceName)
				if meta != "" {
					ui.Text(c, meta).FontSize(10).TextColor(ui.RGBA(255, 255, 255, 0.5)).
						TextShadow(0, 1, 3, shade).SingleLine()
				}
			})
		}
		// The per-window switches fade in with the pointer and out after it, so
		// an idle wall is nothing but pictures. Sound moved to the floating
		// transport, which controls whichever window is selected.
		want := float32(0)
		if box.Hovered() {
			want = 1
		}
		if strings.TrimSpace(cell.addr) != "" || cell.sourceID != "" {
			// A recording occupies the corner's first row, so the hover actions
			// drop down a row rather than paint under the always-on badge.
			// 录像占着角落第一行，hover 操作下移一行，而不是画在常显标记下面。
			topY := float32(6)
			if cell.recording {
				topY = 32
			}
			top := ui.Box(c).Absolute().Right(6).Top(topY)
			op := top.AnimateTo("acts", want, ui.Animation{Duration: 150 * time.Millisecond})
			top.Opacity(op).IgnoreInput(op < 0.05)
			if op > 0.01 {
				top.Children(func() {
					ui.Row(c).Gap(4).Children(func() {
						// 多画面全屏 already owns the screen, so a per-window 全屏
						// there has nothing to switch: both buttons would be fighting
						// over the same full screen, one of them saying 全屏 while the
						// screen is already full. The grid keeps only 清空, and the
						// way out stays the single disc at the bottom right.
						if !a.gridFullScreen {
							focused := a.focusCell == i
							maxTip, maxName := T("wall.playFullScreen"), "maximize"
							if focused {
								maxTip, maxName = T("wall.exitFullScreen"), "shrink"
							}
							a.playerCellButton(c, maxName, fmt.Sprintf(T("msg.windowFullScreen"), i+1), maxTip, focused, false,
								func() { a.toggleFocusCell(i) })
						}
						a.playerCellButton(c, "close", fmt.Sprintf(T("msg.windowCleared"), i+1),
							T("wall.clearHint"), false, false, func() {
								a.clearPlayerCell(i)
								a.invalidate()
							})
					})
				})
			}
		}
		// The bottom-right hover actions move up while 多画面全屏 owns the corner:
		// the exit disc there never fades out, so the two would sit on top of
		// each other and the disc would swallow the clicks. A lifted row keeps
		// 快照/录像 one button-height above it.
		//
		// 多画面全屏占着右下角时，hover 操作上移：那里的退出圆盘常显不淡出，
		// 两者叠在一起时圆盘会吞掉点击。抬高一排，快照/录像就在圆盘上方。
		botY := float32(6)
		if a.gridFullScreen {
			botY = 38
		}
		bot := ui.Box(c).Absolute().Right(6).Bottom(botY)
		bop := bot.AnimateTo("acts", want, ui.Animation{Duration: 150 * time.Millisecond})
		bot.Opacity(bop).IgnoreInput(bop < 0.05)
		if bop > 0.01 {
			bot.Children(func() {
				ui.Row(c).Gap(4).Children(func() {
					shotTip := T("wall.snapshotHint")
					shotOff := cell.state != cellPlaying || cell.stream == nil
					if shotOff {
						shotTip = T("err.noPictureToSnap")
					}
					a.playerCellButton(c, "camera", fmt.Sprintf(T("msg.windowSnapshot"), i+1), shotTip, false, shotOff,
						func() { a.captureCell(i) })
					// A recording is stopped with the same button that started it,
					// so the button stays clickable while one runs — even on a
					// window whose stream is dark, where the start would refuse.
					// 录像用开启它的同一按钮停止：录像中按钮保持可点——哪怕窗口
					// 的流正断着（那时开启会被拒绝）。
					recTip := T("wall.startRecord")
					recOff := cell.state != cellPlaying || cell.stream == nil
					if cell.recording {
						recTip, recOff = T("wall.stopRecord"), false
					}
					a.playerCellButton(c, "disk", fmt.Sprintf(T("msg.windowRecord"), i+1), recTip,
						cell.recording, recOff, func() { a.toggleCellRecording(i) })
				})
			})
		}
		// A row held over the slot dashes its edge in the accent, the one moment
		// the cell borrows a whole frame.
		if dropOver {
			ui.Box(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).IgnoreInput(true).
				Draw(func(pt *ui.Painter, r ui.Rect) {
					pt.StrokeDashed(r, t.Accent, radius, 1.5)
				})
		}
	})
	// A window that has an address but no picture starts on a double click; the
	// menu's 开始播放 and the play link still work, but the wall reads like a
	// player when double clicking it plays. 播放模式 gives the gesture to the
	// full screen switch instead, as a player window does.
	if a.bareMode {
		if box.DoubleClicked() {
			a.toggleBareFullScreen()
		}
	} else if box.DoubleClicked() && (cell.state == cellEmpty || cell.state == cellError) &&
		strings.TrimSpace(cell.addr) != "" {
		a.playPlayerCell(i)
		a.invalidate()
	}
	// A row dragged from the play list lands here and replaces this window's
	// source, swapping with the slot the source came from.
	if id, ok := ui.Drop[sourceDrag](box); ok {
		a.assignSourceToCell(string(id), i)
	}
	// A video file dropped on this window plays here; the rest joins the library.
	if !a.lib.importOpen {
		if drop, ok := ui.DropData(box, fileDropOptions()); ok {
			if paths, err := drop.Data.Files(); err == nil && len(paths) > 0 {
				a.dropFiles(paths, i)
			}
		}
	}
	// The context menu works in 播放模式 too: the cell is clickable anyway, and
	// the menu is where 停止并释放 and 流信息 live for a mouse-only viewer.
	if box.RightClicked() {
		a.selectPlayerCell(i)
		st.cellMenuFor = i
		// The menu opens where the press was, not at the cell's corner.
		if x, y, over := box.PointerPosition(); over {
			st.cellMenuX, st.cellMenuY = x, y
		} else {
			st.cellMenuX, st.cellMenuY = 0, 0
		}
		st.cellMenuOpen = true
		a.invalidate()
	}
	if st.cellMenuOpen && st.cellMenuFor == i {
		a.cellMenuAt(c, box, i)
	}
}

// cellBrackets draws the selection: four corner brackets hugging the slot's own
// four corners, on its border rather than inset over the picture. Each bracket
// is one stroked path whose elbow rides the slot's corner arc, inset half the
// stroke so its outer edge lands on the border: a square elbow would poke past
// the rounded clip and lose its corner. The arms fade in and out with the
// selection and follow the slot's corner radius, so a full-screen wall draws
// them square. A light look lifts them with a white halo instead of the dark
// drop shadow, which would paint nothing on paper.
// listedMarkHold is how long the play list's row click keeps its mark on the
// windows showing that source. It matches the transport's idle period, so the
// mark leaves with the controls instead of staying pinned to the pictures.
const listedMarkHold = 2 * time.Second

// cellListed reports whether the play list's selected row is bound to this
// window. Every slot playing that source answers yes, so one stream shown in
// several windows carries one selection.
func (a *App) cellListed(i int) bool {
	st := &a.playerPage
	return a.lib.selected != "" && i >= 0 && i < st.split && st.cells[i].sourceID == a.lib.selected
}

// listedHighlight reports whether the row click's mark should still outline
// this window. The click shows it for listedMarkHold so the operator sees which
// window answered, then it fades the way the transport does.
func (a *App) listedHighlight(i int) bool {
	return a.cellListed(i) && time.Now().Before(a.listedUntil)
}

func (a *App) cellBrackets(c *ui.Context, i int, radius float32) {
	st := &a.playerPage
	// The row picked in the play list marks every window showing that source, so
	// a stream playing in several slots reads as one selection. The mark is
	// transient: a click raises it for a moment, then it clears like the bar.
	listed := a.listedHighlight(i)
	if listed {
		c.After(time.Until(a.listedUntil))
	}
	// A listed window ignores the pointer (the operator is over the panel); any
	// other window rides the transport's opacity, so the mark clears with the bar
	// when the pointer leaves or rests still.
	want := float32(0)
	if listed {
		want = 1
	} else if i == st.active {
		want = a.chromeAlpha
	}
	t := c.Theme()
	ov := ui.Box(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).IgnoreInput(true)
	op := ov.AnimateTo("brk", want, ui.Animation{Duration: 200 * time.Millisecond})
	ov.Opacity(op)
	if op <= 0.01 {
		return
	}
	shadow, sx, sy := ui.RGBA(0, 0, 0, 0.55), float32(0), float32(1)
	if !t.Dark {
		shadow, sx, sy = ui.RGBA(255, 255, 255, 0.55), 0, 0
	}
	ov.Draw(func(pt *ui.Painter, r ui.Rect) {
		const arm, thick = float32(16), float32(2)
		in := thick / 2
		cr := radius - in
		if cr < 0 {
			cr = 0
		}
		straight := arm - cr
		if straight < 6 {
			straight = 6
		}
		const k = 0.5523 // quarter-arc cubic handle
		build := func(ox, oy float32) ui.Path {
			var p ui.Path
			p.Cap(ui.ButtCap)
			corner := func(cx, cy, dx, dy float32) {
				cx += ox
				cy += oy
				if cr <= 0 {
					p.MoveTo(cx, cy+dy*arm).LineTo(cx, cy).LineTo(cx+dx*arm, cy)
					return
				}
				p.MoveTo(cx, cy+dy*(cr+straight)).
					LineTo(cx, cy+dy*cr).
					CubeTo(cx, cy+dy*cr*(1-k), cx+dx*cr*(1-k), cy, cx+dx*cr, cy).
					LineTo(cx+dx*(cr+straight), cy)
			}
			x0, y0 := r.X+in, r.Y+in
			x1, y1 := r.X+r.W-in, r.Y+r.H-in
			corner(x0, y0, 1, 1)
			corner(x1, y0, -1, 1)
			corner(x0, y1, 1, -1)
			corner(x1, y1, -1, -1)
			return p
		}
		if t.Dark {
			sh := build(sx, sy)
			pt.StrokePath(&sh, thick, shadow)
		} else {
			halo := build(0, 0)
			pt.StrokePath(&halo, thick+2, shadow)
		}
		fg := build(0, 0)
		pt.StrokePath(&fg, thick, t.Accent)
	})
}

// cellMenuAt is the wall cell's right-click menu; 添加源 opens the import dialog
// with this window as its target.
func (a *App) cellMenuAt(c *ui.Context, anchor ui.Element, i int) {
	st := &a.playerPage
	cell := &st.cells[i]
	// The panel opens at the press point, kept inside the window so it never
	// lands past the bottom edge.
	x, y := st.cellMenuX, st.cellMenuY
	w, h := c.Size()
	if x > w-200 {
		x = w - 200
	}
	if y > h-320 {
		y = h - 320
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	// Rows are built the same way the menu bar's drop-downs are, so a right
	// click reads like 视频 → 流信息 and not like a second menu style. The icons
	// are the menu's own, so both menus read as one system.
	items := []menuEntry{
		{icon: "plus", label: T("wall.addSource"), onClick: func() {
			st.cellMenuOpen = false
			a.openImport(i)
		}},
		{icon: "play", label: T("wall.start"), onClick: func() {
			st.cellMenuOpen = false
			a.playPlayerCell(i)
		}},
	}
	if cell.local {
		items = append(items, menuEntry{icon: "refresh", label: T("wall.playFromStart"), onClick: func() {
			st.cellMenuOpen = false
			a.restartLocalCell(i)
		}})
	}
	items = append(items,
		menuEntry{icon: "stop", label: T("wall.stopRelease"), onClick: func() {
			st.cellMenuOpen = false
			a.stopPlayerCell(i)
			a.invalidate()
		}},
		menuSep(),
		menuEntry{icon: "info", label: T("menu.streamInfo"), onClick: func() {
			st.cellMenuOpen = false
			a.openStreamInfo(i)
		}},
		menuEntry{icon: "edit", label: T("wall.windowProps"), onClick: func() {
			st.cellMenuOpen = false
			a.openProps(i)
		}},
		menuSep(),
		menuEntry{icon: "trash", label: T("wall.clear"), onClick: func() {
			st.cellMenuOpen = false
			a.clearPlayerCell(i)
		}},
	)
	surface := popoverSurface(c, 190, func() { a.menuDrop(c, items) })
	ui.PopoverBase(c, anchor, &st.cellMenuOpen, func(panel ui.Element) {
		surface(panel)
		panel.AttachTo(anchor, ui.AnchorTopLeft, ui.AnchorTopLeft).Left(x).Top(y)
	})
	if !st.cellMenuOpen {
		st.cellMenuFor = -1
	}
}

// playerCellButton is the prototype's hover action: a 22px glass square with a
// white hairline over the picture, brightening to a white wash under the
// pointer. A disabled one keeps its icon at a third of the ink.
func (a *App) playerCellButton(c *ui.Context, name, label, tip string, active, disabled bool, fn func()) ui.Element {
	ink := ui.RGBA(255, 255, 255, 0.85)
	bg := ui.RGBA(0, 0, 0, 0.5)
	cursor := ui.CursorPointer
	e := ui.ButtonBase(c).Size(22, 22).Center().Radius(6).Background(bg).
		Border(1, ui.RGBA(255, 255, 255, 0.10)).Label(label).Tooltip(tip)
	if disabled {
		cursor = ui.CursorDefault
		e = e.Opacity(0.35).Disabled(true)
	} else {
		e = e.OnClick(fn)
		if e.Hovered() || active {
			e = e.Background(ui.RGBA(255, 255, 255, 0.16))
			ink = ui.Hex("#ffffff")
		}
	}
	return e.Cursor(cursor).Children(func() { icon(c, name, 13, ink) })
}

// playerCellStage draws the state layer an empty or waking slot shows.
func (a *App) playerCellStage(c *ui.Context, i int) {
	cell := &a.playerPage.cells[i]
	p := colors(c)
	// A picture keeps a black bed: a tinted letterbox would stain the film it
	// frames. Only an empty, waking or failed window is recessed into the skin.
	fill := a.cellBed(cell)
	ui.Box(c).Fill().Background(fill).Center().Children(func() {
		if cell.state == cellPlaying && cell.video != nil {
			// A held local file shows the snapshot it started from, with the mark
			// and the play button on it, instead of a frozen last frame.
			if cell.paused && cell.snap != nil {
				a.cellSnapshotStage(c, cell)
				return
			}
			ui.Video(c, cell.video).Fill().Fit(ui.Contain)
			return
		}
		// A window that has played before keeps its picture when it stops: the
		// snapshot stands in for the empty slot.
		if cell.state == cellEmpty && cell.snap != nil && strings.TrimSpace(cell.addr) != "" {
			a.cellSnapshotStage(c, cell)
			return
		}
		// The prototype puts a faint brand mark behind every slot that is not
		// showing a picture, so an empty wall still reads as this player.
		a.cellWatermark(c)
		switch cell.state {
		case cellLoading:
			ui.Column(c).Center().Gap(8).Children(func() {
				ui.Spinner(c)
				ui.Text(c, T("state.pulling")).FontSize(12).TextColor(p.emptyMuted)
			})
		case cellReconnecting:
			ui.Column(c).Center().Gap(8).Padding(16).Children(func() {
				ui.Spinner(c)
				ui.Textf(c, T("state.reconnectingAttempt"), cell.attempt).FontSize(12).TextColor(p.emptyWarn)
				if cell.err != nil {
					ui.Text(c, message(cell.err)).FontSize(11).TextColor(p.emptyMuted).Wrap().SingleLine().Ellipsis("…")
				}
			})
		case cellError:
			msg := T("state.playFailed")
			if cell.err != nil {
				msg = message(cell.err)
			}
			ui.Column(c).Center().Gap(6).Padding(16).Children(func() {
				icon(c, "bell", 18, p.emptyDanger)
				ui.Text(c, msg).FontSize(12).TextColor(p.emptyMuted).Wrap()
				a.cellLink(c, T("common.retry"), func() { a.playPlayerCell(i) })
			})
		case cellEmpty:
			// A stopped window keeps only the watermark: starting again is a
			// double click in the play list or 播放 on the toolbar, so the picture
			// never carries a button.
		}
	})
}

// cellSnapshotStage paints what a window last played when it has no live frame
// to show: the snapshot fills the cell, and nothing else. The picture carries no
// button; starting again is a double click in the play list or 播放 on the
// toolbar.
func (a *App) cellSnapshotStage(c *ui.Context, cell *playerCell) {
	ui.Box(c).Fill().Children(func() {
		ui.Image(c, cell.snap).Fill().Fit(ui.Cover)
	})
}

// cellWatermark is the faint mark behind a slot without a picture; it scales
// down as the grid gets denser so a 64-way wall stays legible. The label keeps
// the mark nameable for tests and assistive technology; it paints nothing.
func (a *App) cellWatermark(c *ui.Context) {
	size := watermarkSize(a.playerPage.split)
	w, h := mark.Size()
	// The mark is the window's own text ink at a whisper — seven percent on the
	// dark looks, a touch more on paper — so it belongs to the appearance
	// without ever competing with a picture.
	l := lookFor(a.effectiveMode())
	ui.Column(c).AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Icon(c, mark).Size(size*w/h, size).TextColor(c.Theme().Text).
			Opacity(l.wm).Label("Cundi")
	})
}

func watermarkSize(split int) float32 {
	n := playerCols(split)
	switch {
	case n <= 1:
		return 86
	case n == 2:
		return 56
	case n == 3:
		return 38
	case n == 4:
		return 28
	case n == 5:
		return 22
	case n == 6:
		return 18
	case n == 7:
		return 15
	default:
		return 13
	}
}

// cellLink is the inline action a placeholder offers: 播放 or 重试.
func (a *App) cellLink(c *ui.Context, label string, fn func()) {
	t := c.Theme()
	ui.Text(c, label).FontSize(12).TextColor(t.Accent).Cursor(ui.CursorPointer).OnClick(fn)
}

// playerToolbar is the docked control bar at the foot of the page, in the row
// the local transport used to take. Split, patrol, audio and errors get a fixed
// strip; the transport itself floats over the pictures only while the pointer
// is there, so it never shares this row.
func (a *App) playerToolbar(c *ui.Context) {
	t := c.Theme()
	st := &a.playerPage
	tools := func() {
		a.splitTool(c)
		// The tip names the action exactly as the 播放 menu does; the carousel
		// one says what it cycles through, and the audio one flips with its
		// state.
		toolbarTool(c, "play", T("menu.playAll"), false, a.startAllCells)
		toolbarTool(c, "stop", T("menu.stopAll"), false, a.stopAllCells)
		toolbarTool(c, "refresh", T("toolbar.carouselGroup"), a.patrol, a.togglePatrol, func() {
			if a.patrol {
				a.patrolRing(c)
			}
		})
		toolbarSep(c)
		// The global audio switch: off means no audio chain anywhere, not muted
		// playback. One square control states it, the same size as the tools
		// beside it.
		audioName, audioTip := "volume", T("toolbar.mute")
		if !st.audioOn {
			audioName, audioTip = "mute", T("toolbar.unmute")
		}
		toolbarTool(c, audioName, audioTip, st.audioOn, func() {
			st.audioOn = !st.audioOn
			a.applyPlayerAudio()
		})
		ui.Spacer(c)
		// The wall's own clock: a green dot and the running second. The split
		// selector on the left already states how many pictures the grid holds,
		// so the clock does not repeat it. It asks for the next second boundary
		// so the hand moves even on a still wall.
		now := time.Now()
		c.After(time.Second - now.Sub(now.Truncate(time.Second)))
		ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(0, 6).Children(func() {
			dot(c, ui.Hex("#30d158"), 4)
			ui.Text(c, now.Format("15:04:05")).FontSize(11).TextColor(t.TextMuted).SingleLine()
		})
		// The trailing switch shows or hides the play list, which is always on the
		// window's right.
		listTip := T("wall.hidePlaylist")
		if !a.treeVisible {
			listTip = T("wall.showPlaylist")
		}
		lb := ui.ButtonBase(c).Height(26).Width(30).Center().Radius(6).
			Cursor(ui.CursorPointer).Tooltip(listTip)
		listInk := t.TextMuted
		if a.treeVisible {
			listInk = t.Accent
			lb = lb.Background(t.Accent.Alpha(0.10))
		} else if lb.Hovered() {
			lb = lb.Background(colors(c).wash)
			listInk = t.Text
		}
		lb.OnClick(a.toggleTreeVisible).Children(func() {
			icon(c, "list", 13, listInk)
		})
	}
	// The strip stays on the look's own surface, separated from the stage by tone
	// alone: quiet enough to sit under the pictures for hours, tinted only by the
	// controls that are on.
	barFill, _ := a.footChrome(c)
	ui.Column(c).FillWidth().Background(barFill).Children(func() {
		if a.transportInToolbar() {
			a.toolbarTransport(c)
		}
		ui.Row(c).Height(36).FillWidth().Padding(0, 10).Gap(2).AlignItems(ui.Center).Children(tools)
	})
}

// toolbarTool is one strip tool, icon only in a fixed cell: the pointer only
// tints it and the tooltip names it, so the strip never reflows and the tools
// beside it never move. on paints the tool as engaged; extra draws a badge in
// the cell, like the patrol ring.
func toolbarTool(c *ui.Context, name, tip string, on bool, fn func(), extra ...func()) ui.Element {
	t := c.Theme()
	ink := t.TextMuted
	e := ui.ButtonBase(c).Height(26).Width(30).Padding(0).Center().Radius(6).
		Cursor(ui.CursorPointer).Tooltip(tip).OnClick(fn)
	if len(extra) > 0 {
		// The countdown ring rides in the cell; it is part of the layout in
		// either state, so turning the carousel on never shifts the strip.
		e = e.Width(34)
	}
	if on {
		ink = t.Accent
		e = e.Background(t.Accent.Alpha(0.10))
	} else if e.Hovered() {
		ink = t.Text
		e = e.Background(colors(c).wash)
	}
	return e.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			icon(c, name, 13, ink)
			for _, f := range extra {
				f()
			}
		})
	})
}

// patrolRing is the carousel's countdown: a conic ring of the accent turning
// over the track colour, the seconds left inside on the foot's own surface.
func (a *App) patrolRing(c *ui.Context) {
	t := c.Theme()
	total := a.patrolSeconds()
	left := a.patrolLeft
	if left < 0 {
		left = 0
	}
	if left > total {
		left = total
	}
	frac := float32(0)
	if total > 0 {
		frac = float32(total-left) / float32(total)
	}
	fill, _ := a.footChrome(c)
	track := colors(c).track
	ui.Box(c).Size(15, 15).Center().Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.FillConicGradient(r, ui.ConicGradient{
			Stops: []ui.GradientStop{
				{Color: t.Accent, At: 0},
				{Color: t.Accent, At: frac},
				{Color: track, At: frac},
				{Color: track, At: 1},
			},
		}, r.W/2)
		pt.Fill(ui.Rect{X: r.X + 2, Y: r.Y + 2, W: r.W - 4, H: r.H - 4}, fill, (r.W-4)/2)
	}).Children(func() {
		ui.Text(c, fmt.Sprintf("%d", left)).FontSize(8.5).TextColor(t.TextMuted)
	})
}

// splitTool is the prototype's split picker: an icon, the current grid size and
// a caret that opens a menu of the eight splits, instead of a framed select.
func (a *App) splitTool(c *ui.Context) {
	t := c.Theme()
	ink := t.TextMuted
	btn := ui.ButtonBase(c).Height(26).Padding(0, 8).Center().Radius(6).Cursor(ui.CursorPointer).
		Tooltip(T("menu.splitPresets")).Border(1, t.Border)
	if btn.Hovered() || a.splitOpen {
		btn = btn.Background(colors(c).wash)
	}
	btn = btn.OnClick(func() {
		a.splitOpen = !a.splitOpen
		a.invalidate()
	}).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			icon(c, "grid", 15, ink)
			ui.Textf(c, T("menu.splitN"), a.playerPage.split).FontSize(12).TextColor(ink)
			icon(c, "down", 10, t.TextMuted)
		})
	})
	open := a.splitOpen
	ui.PopoverBase(c, btn, &open, popoverSurface(c, 160, func() { a.splitDrop(c) }))
	a.splitOpen = open
}

// splitDrop lists the eight grids with the current one ticked.
func (a *App) splitDrop(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).FillWidth().Children(func() {
		for _, n := range playerSplits {
			n := n
			item := ui.ButtonBase(c).FillWidth().Height(28).Padding(0, 8).
				Cursor(ui.CursorPointer)
			if a.playerPage.split == n || item.Hovered() {
				item = item.Background(colors(c).wash)
			}
			item.OnClick(func() {
				a.splitOpen = false
				a.setPlayerSplit(n)
				a.invalidate()
			}).Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					if a.playerPage.split == n {
						ui.Text(c, "✓").FontSize(12).TextColor(t.Accent).Width(12)
					} else {
						ui.Box(c).Width(12)
					}
					ui.Textf(c, T("menu.splitN"), n).FontSize(12).TextColor(t.Text).Grow(1)
				})
			})
		}
	})
}
