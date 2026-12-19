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

	s "github.com/egoist/mygo/style"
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

func (a *App) playerPageView() {
	// The wall is framed the way Trae frames its content: the top bar, the play
	// list and the chrome above are one fill, and the pictures sit in a single
	// rounded black card. The card fills the workspace edge to edge — bottom, left
	// and right — so its corners round exactly like the window's; only the top
	// keeps the chrome gap under the menu.
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Padding(8, 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): .Background(a.stageFill()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Background(a.stageFill()), s.Overflow(s.Clip)).Children(func() {
			a.playerGridArea()
			a.playerToolbar()
		})
	})
}

// wallIdle is how long the transport stays after the pointer stops moving.
const wallIdle = 2 * time.Second

// playerGridArea is the picture area with the transport floating over its foot.
// Any pointer movement over the pictures brings it up; it fades when the pointer
// leaves or rests still for wallIdle. A file shows a seekable bar with its total
// duration; a live window shows a full bar and the time it has played.
func (a *App) playerGridArea() {
	c := ui.Current()
	area := ui.Box().Style(s.Grow(1), s.Width(s.Fill))
	area.Children(func() {
		areaRect := area.Bounds()
		if areaRect.W > 0 {
			a.playerOrigin = [2]float32{areaRect.X, areaRect.Y}
		}
		// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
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
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(wallIdle - now.Sub(a.wallPointerAt))
		}
		// A key seek wakes the bar as if the pointer had moved: the arrows are
		// how a film is scrubbed without reaching for the mouse.
		held := a.transportKeyHold()
		alpha := a.chromeOpacityAfter(near || held, held, 0)
		// The picked window's outline rides with the bar: it is settled before
		// the pictures paint, so both appear and clear at the same speed and the
		// wall always names its selection while the controls are on it.
		a.chromeAlpha = alpha
		a.playerGrid()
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
		// TODO(mygo 1.0): .Left((w - width) / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Opacity(alpha) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Position(s.Absolute), s.Left((w-width)/2), s.Width(width), s.Bottom(44), s.Opacity(alpha)).Children(func() {
			cell := &a.playerPage.cells[target]
			switch {
			case cell.local && cell.video != nil && cell.stream != nil:
				a.localTransport(target)
			case !cell.local && cell.video != nil && cell.state == cellPlaying:
				a.liveTransport(target)
			default:
				a.idleTransport(target)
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

func (a *App) playerGrid() {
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
	// TODO(mygo 1.0): .Background(a.stageFill()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(gap), s.Padding(pad), s.Background(a.stageFill())).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for r := 0; r < n; r++ {
			r := r
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Gap(gap)).Children(func() {
				for col := 0; col < n; col++ {
					a.playerCellView(r*n + col)
				}
			})
		}
	})
}

func (a *App) playerCellView(i int) {
	c := ui.Current()
	p := colors()
	st := &a.playerPage
	cell := &st.cells[i]
	sk := a.inkSet(cell)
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

	radius := float32(6)
	if a.bareMode || a.gridFullScreen {
		radius = 0
	}
	// TODO(mygo 1.0): .Background(a.cellBed(cell)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Style(s.Grow(1), s.Height(s.Fill), s.Background(a.cellBed(cell)), s.Radius(radius), s.Overflow(s.Clip), s.Cursor(s.CursorPointer)).
		OnClick(func() { a.selectPlayerCell(i) })
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := box.Hovered()
	// A jump from the event panel flashes the window, so the operator can find
	// the one an entry named.
	if a.flashCell == i {
		if time.Now().Before(a.flashUntil) {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			box.Border(2, p.liveTag)
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(time.Until(a.flashUntil))
		} else {
			a.flashCell = -1
		}
	}
	// A new split slides its slots up into place once, 5px over a quarter second.
	if a.gridEnter {
		// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
		box.Jump("cellin", 5)
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	if dy := box.AnimateTo("cellin", 0, ui.Animation{Duration: 250 * time.Millisecond}); dy != 0 {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		box.Translate(0, dy)
	}
	dropOver := false
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if over, ok := ui.DragOver[sourceDrag](box); ok && over != "" {
		dropOver = true
	}
	box = box.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if hovered {
			// TODO(mygo 1.0): .Background(s.Palette.Text.Alpha(0.05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Background(s.Palette.
				Text.Alpha(0.05))).IgnoreInput(true)
		}
		a.playerCellStage(i)
		a.cellBrackets(i, radius)
		// Up/Down answer on the window that owns the sound: the speaker and the
		// level ride in the picture's top-left corner, and the picture itself is
		// the label, so no window number travels with them.
		showedLevel := a.volumePill(i)
		// A recording is announced in the window's top-right corner, always on:
		// the operator wants to see it without hunting for a button, and the
		// hover actions sit a row below so the two never fight over the corner.
		// 播放模式 keeps it too — the recording is happening whatever the chrome says.
		//
		// 录像在窗口右上角常显：操作员不用找按钮就能看到，hover 操作退到下一行，
		// 两者不抢角落。播放模式同样显示——录像正在发生，与界面chrome无关。
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if cell.recording {
			ui.Row().Style(s.Position(s.Absolute), s.Right(6), s.Top(6), s.Gap(5), s.Align(s.Center)).IgnoreInput(true).Children(func() {
				dot(s.Hex("#ff453a"), 7)
				ui.Text(T("wall.recording")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.RGBA(255, 255, 255, 0.95)), ui.TextShadow(0, 1, 3, s.RGBA(0, 0, 0, 0.7)), s.SingleLine(true))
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
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !showedLevel && playing && i == st.active {
			ui.Box().Style(s.Position(s.Absolute), s.Left(8), s.Top(8), s.Width(6), s.Height(6), s.Radius(999), s.Background(s.Palette.
				Accent)).IgnoreInput(true)
		}
		// The sound follows one window: a small speaker and a green dot in the
		// free top-right corner, gone while the pointer is on the window so the
		// hover actions own that corner alone.
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !showedLevel && st.audioOn && i == st.audioFocus && cell.audio && playing && !box.Hovered() {
			ui.Row().Style(s.Position(s.Absolute), s.Right(8), s.Top(7), s.Gap(4), s.Align(s.Center)).
				IgnoreInput(true).Children(func() {
				icon("volume", 13, s.RGBA(255, 255, 255, 0.8))
				dot(s.Hex("#30d158"), 4)
			})
		}
		// The name is plain text on the picture with one soft shadow behind it —
		// no chip, no seal. A slot with no picture wears the panel's muted ink
		// instead, where white would paint nothing on paper.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if cell.sourceName != "" {
			ink, shade := s.RGBA(255, 255, 255, 0.78), s.RGBA(0, 0, 0, 0.7)
			if !a.cellShowsPicture(cell) {
				ink, shade = sk.muted, s.Transparent
			}
			meta := ""
			if cell.local && cell.video != nil {
				if d := cell.video.Duration(); d > 0 {
					meta = mediaClock(d)
				}
			}
			ui.Row().Style(s.Position(s.Absolute), s.Left(9), s.Bottom(7), s.MaxWidth(s.Percent(82)), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(cell.sourceName).Style(s.FontSize(11), s.TextColor(ink), ui.TextShadow(0, 1, 3, shade), s.SingleLine(true), s.Ellipsis("…")).Tooltip(cell.sourceName)
				if meta != "" {
					ui.Text(meta).Style(s.FontSize(10), s.TextColor(s.RGBA(255, 255, 255, 0.5)), ui.TextShadow(0, 1, 3, shade), s.SingleLine(true))
				}
			})
		}
		// The per-window switches fade in with the pointer and out after it, so
		// an idle wall is nothing but pictures. Sound moved to the floating
		// transport, which controls whichever window is selected.
		want := float32(0)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if box.Hovered() {
			want = 1
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if strings.TrimSpace(cell.addr) != "" || cell.sourceID != "" {
			// A recording occupies the corner's first row, so the hover actions
			// drop down a row rather than paint under the always-on badge.
			// 录像占着角落第一行，hover 操作下移一行，而不是画在常显标记下面。
			topY := float32(6)
			if cell.recording {
				topY = 32
			}
			top := ui.Box().Style(s.Position(s.Absolute), s.Right(6), s.Top(topY))
			op := top.AnimateTo("acts", want, ui.Animation{Duration: 150 * time.Millisecond})
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			top.Style(ui.LiveOpacity(op)).IgnoreInput(op < 0.05)
			if op > 0.01 {
				top.Children(func() {
					ui.Row().Style(s.Gap(4)).Children(func() {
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
							a.playerCellButton(maxName, fmt.Sprintf(T("msg.windowFullScreen"), i+1), maxTip, focused, false,
								func() { a.toggleFocusCell(i) })
						}
						a.playerCellButton("close", fmt.Sprintf(T("msg.windowCleared"), i+1),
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
		bot := ui.Box().Style(s.Position(s.Absolute), s.Right(6), s.Bottom(botY))
		bop := bot.AnimateTo("acts", want, ui.Animation{Duration: 150 * time.Millisecond})
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		bot.Style(ui.LiveOpacity(bop)).IgnoreInput(bop < 0.05)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if bop > 0.01 {
			bot.Children(func() {
				ui.Row().Style(s.Gap(4)).Children(func() {
					shotTip := T("wall.snapshotHint")
					shotOff := cell.state != cellPlaying || cell.stream == nil
					if shotOff {
						shotTip = T("err.noPictureToSnap")
					}
					a.playerCellButton("camera", fmt.Sprintf(T("msg.windowSnapshot"), i+1), shotTip, false, shotOff,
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
					a.playerCellButton("disk", fmt.Sprintf(T("msg.windowRecord"), i+1), recTip,
						cell.recording, recOff, func() { a.toggleCellRecording(i) })
				})
			})
		}
		// A row held over the slot dashes its edge in the accent, the one moment
		// the cell borrows a whole frame.
		if dropOver {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0)).IgnoreInput(true).
				Draw(func(pt *ui.Painter, r ui.Rect) {
					pt.StrokeDashed(r, s.Palette.Accent, radius, 1.5)
				})
		}
	})
	// A window that has an address but no picture starts on a double click; the
	// menu's 开始播放 and the play link still work, but the wall reads like a
	// player when double clicking it plays. 播放模式 gives the gesture to the
	// full screen switch instead, as a player window does.
	// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
	if a.bareMode {
		// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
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
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if id, ok := ui.Drop[sourceDrag](box); ok {
		a.assignSourceToCell(string(id), i)
	}
	// A video file dropped on this window plays here; the rest joins the library.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !a.lib.importOpen {
		// TODO(mygo 1.0): ui.DropData is gone: use .OnDataDrop(options, func(d transfer.Drop) { … })
		if drop, ok := ui.DropData(box, fileDropOptions()); ok {
			if paths, err := drop.Data.Files(); err == nil && len(paths) > 0 {
				a.dropFiles(paths, i)
			}
		}
	}
	// The context menu works in 播放模式 too: the cell is clickable anyway, and
	// the menu is where 停止并释放 and 流信息 live for a mouse-only viewer.
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if box.RightClicked() {
		a.selectPlayerCell(i)
		st.cellMenuFor = i
		// The menu opens where the press was, not at the cell's corner.
		// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
		if x, y, over := box.PointerPosition(); over {
			st.cellMenuX, st.cellMenuY = x, y
		} else {
			st.cellMenuX, st.cellMenuY = 0, 0
		}
		st.cellMenuOpen = true
		a.invalidate()
	}
	if st.cellMenuOpen && st.cellMenuFor == i {
		a.cellMenuAt(box, i)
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

func (a *App) cellBrackets(i int, radius float32) {
	c := ui.Current()
	st := &a.playerPage
	// The row picked in the play list marks every window showing that source, so
	// a stream playing in several slots reads as one selection. The mark is
	// transient: a click raises it for a moment, then it clears like the bar.
	listed := a.listedHighlight(i)
	if listed {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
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
	ov := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0)).IgnoreInput(true)
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	op := ov.AnimateTo("brk", want, ui.Animation{Duration: 200 * time.Millisecond})
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	ov.Style(ui.LiveOpacity(op))
	if op <= 0.01 {
		return
	}
	shadow, sx, sy := s.RGBA(0, 0, 0, 0.55), float32(0), float32(1)
	if !t.Dark {
		shadow, sx, sy = s.RGBA(255, 255, 255, 0.55), 0, 0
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
		pt.StrokePath(&fg, thick, s.Palette.Accent)
	})
}

// cellMenuAt is the wall cell's right-click menu; 添加源 opens the import dialog
// with this window as its target.
func (a *App) cellMenuAt(anchor ui.Element, i int) {
	c := ui.Current()
	st := &a.playerPage
	cell := &st.cells[i]
	// The panel opens at the press point, kept inside the window so it never
	// lands past the bottom edge.
	x, y := st.cellMenuX, st.cellMenuY
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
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
	surface := popoverSurface(190, func() { a.menuDrop(items) })
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep st.cellMenuOpen in a *ui.Signal and pass it
	ui.PopoverBase(anchor, &st.cellMenuOpen, func(panel ui.Element) {
		surface(panel)
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		panel.AttachTo(anchor, s.AnchorTopLeft, s.AnchorTopLeft).Left(x).Top(y)
	})
	if !st.cellMenuOpen {
		st.cellMenuFor = -1
	}
}

// playerCellButton is the prototype's hover action: a 22px glass square with a
// white hairline over the picture, brightening to a white wash under the
// pointer. A disabled one keeps its icon at a third of the ink.
func (a *App) playerCellButton(name, label, tip string, active, disabled bool, fn func()) ui.Element {
	ink := s.RGBA(255, 255, 255, 0.85)
	bg := s.RGBA(0, 0, 0, 0.5)
	cursor := s.CursorPointer
	e := ui.ButtonBase().Style(s.Width(22), s.Height(22), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Background(bg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.10))).Label(label).Tooltip(tip)
	if disabled {
		cursor = s.CursorDefault
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		e = e.Style(ui.LiveOpacity(0.35)).Disabled(true)
	} else {
		e = e.OnClick(fn)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if e.Hovered() || active {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			e = e.Background(s.RGBA(255, 255, 255, 0.16))
			ink = s.Hex("#ffffff")
		}
	}
	// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
	return e.Cursor(cursor).Children(func() { icon(name, 13, ink) })
}

// playerCellStage draws the state layer an empty or waking slot shows.
func (a *App) playerCellStage(i int) {
	cell := &a.playerPage.cells[i]
	p := colors()
	// A picture keeps a black bed: a tinted letterbox would stain the film it
	// frames. Only an empty, waking or failed window is recessed into the skin.
	fill := a.cellBed(cell)
	// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if cell.state == cellPlaying && cell.video != nil {
			// A held local file shows the snapshot it started from, with the mark
			// and the play button on it, instead of a frozen last frame.
			if cell.paused && cell.snap != nil {
				a.cellSnapshotStage(cell)
				return
			}
			ui.Video(cell.video).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
			return
		}
		// A window that has played before keeps its picture when it stops: the
		// snapshot stands in for the empty slot.
		if cell.state == cellEmpty && cell.snap != nil && strings.TrimSpace(cell.addr) != "" {
			a.cellSnapshotStage(cell)
			return
		}
		// The prototype puts a faint brand mark behind every slot that is not
		// showing a picture, so an empty wall still reads as this player.
		a.cellWatermark()
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch cell.state {
		case cellLoading:
			ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Spinner()
				// TODO(mygo 1.0): .TextColor(p.emptyMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(T("state.pulling")).Style(s.FontSize(12), s.TextColor(p.emptyMuted))
			})
		case cellReconnecting:
			ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(16)).Children(func() {
				ui.Spinner()
				// TODO(mygo 1.0): .TextColor(p.emptyWarn) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf(T("state.reconnectingAttempt"), cell.attempt).Style(s.FontSize(12), s.TextColor(p.emptyWarn))
				if cell.err != nil {
					// TODO(mygo 1.0): .TextColor(p.emptyMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(message(cell.err)).Style(s.FontSize(11), s.TextColor(p.emptyMuted), s.SingleLine(true), s.Ellipsis("…"))
				}
			})
		case cellError:
			msg := T("state.playFailed")
			if cell.err != nil {
				msg = message(cell.err)
			}
			ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(16)).Children(func() {
				icon("bell", 18, p.emptyDanger)
				// TODO(mygo 1.0): .TextColor(p.emptyMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(msg).Style(s.FontSize(12), s.TextColor(p.emptyMuted))
				a.cellLink(T("common.retry"), func() { a.playPlayerCell(i) })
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
func (a *App) cellSnapshotStage(cell *playerCell) {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Image(cell.snap).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
	})
}

// cellWatermark is the faint mark behind a slot without a picture; it scales
// down as the grid gets denser so a 64-way wall stays legible. The label keeps
// the mark nameable for tests and assistive technology; it paints nothing.
func (a *App) cellWatermark() {
	size := watermarkSize(a.playerPage.split)
	w, h := mark.Size()
	// The mark is the window's own text ink at a whisper — seven percent on the
	// dark looks, a touch more on paper — so it belongs to the appearance
	// without ever competing with a picture.
	l := lookFor(a.effectiveMode())
	ui.Column().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		// TODO(mygo 1.0): .Size(size * w / h) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Opacity(l.wm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(mark).Style(s.Width(size*w/h), s.Height(size), s.TextColor(s.Palette.Text), s.Opacity(l.wm)).Label("Cundi")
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
func (a *App) cellLink(label string, fn func()) {
	ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.Accent), s.Cursor(s.CursorPointer)).OnClick(fn)
}

// playerToolbar is the docked control bar at the foot of the page, in the row
// the local transport used to take. Split, patrol, audio and errors get a fixed
// strip; the transport itself floats over the pictures only while the pointer
// is there, so it never shares this row.
func (a *App) playerToolbar() {
	c := ui.Current()
	st := &a.playerPage
	tools := func() {
		a.splitTool()
		// The tip names the action exactly as the 播放 menu does; the carousel
		// one says what it cycles through, and the audio one flips with its
		// state.
		toolbarTool("play", T("menu.playAll"), false, a.startAllCells)
		toolbarTool("stop", T("menu.stopAll"), false, a.stopAllCells)
		toolbarTool("refresh", T("toolbar.carouselGroup"), a.patrol, a.togglePatrol, func() {
			if a.patrol {
				a.patrolRing()
			}
		})
		toolbarSep()
		// The global audio switch: off means no audio chain anywhere, not muted
		// playback. One square control states it, the same size as the tools
		// beside it.
		audioName, audioTip := "volume", T("toolbar.mute")
		if !st.audioOn {
			audioName, audioTip = "mute", T("toolbar.unmute")
		}
		toolbarTool(audioName, audioTip, st.audioOn, func() {
			st.audioOn = !st.audioOn
			a.applyPlayerAudio()
		})
		ui.Spacer()
		// The wall's own clock: a green dot and the running second. The split
		// selector on the left already states how many pictures the grid holds,
		// so the clock does not repeat it. It asks for the next second boundary
		// so the hand moves even on a still wall.
		now := time.Now()
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(time.Second - now.Sub(now.Truncate(time.Second)))
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(0, 6)).Children(func() {
			dot(s.Hex("#30d158"), 4)
			ui.Text(now.Format("15:04:05")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		// The trailing switch shows or hides the play list, which is always on the
		// window's right.
		listTip := T("wall.hidePlaylist")
		if !a.treeVisible {
			listTip = T("wall.showPlaylist")
		}
		lb := ui.ButtonBase().Style(s.Height(26), s.Width(30), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Cursor(s.CursorPointer)).Tooltip(listTip)
		listInk := s.Palette.TextMuted
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if a.treeVisible {
			listInk = s.Palette.Accent
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			lb = lb.Background(s.Palette.Accent.Alpha(0.10))
		} else if lb.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			lb = lb.Background(colors().wash)
			listInk = s.Palette.Text
		}
		lb.OnClick(a.toggleTreeVisible).Children(func() {
			icon("list", 13, listInk)
		})
	}
	// The strip stays on the look's own surface, separated from the stage by tone
	// alone: quiet enough to sit under the pictures for hours, tinted only by the
	// controls that are on.
	barFill, _ := a.footChrome()
	// TODO(mygo 1.0): .Background(barFill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Background(barFill)).Children(func() {
		if a.transportInToolbar() {
			a.toolbarTransport()
		}
		ui.Row().Style(s.Height(36), s.Width(s.Fill), s.Padding(0, 10), s.Gap(2), s.Align(s.Center)).Children(tools)
	})
}

// toolbarTool is one strip tool, icon only in a fixed cell: the pointer only
// tints it and the tooltip names it, so the strip never reflows and the tools
// beside it never move. on paints the tool as engaged; extra draws a badge in
// the cell, like the patrol ring.
func toolbarTool(name, tip string, on bool, fn func(), extra ...func()) ui.Element {
	ink := s.Palette.TextMuted
	e := ui.ButtonBase().Style(s.Height(26), s.Width(30), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Cursor(s.CursorPointer)).Tooltip(tip).OnClick(fn)
	if len(extra) > 0 {
		// The countdown ring rides in the cell; it is part of the layout in
		// either state, so turning the carousel on never shifts the strip.
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		e = e.Width(34)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if on {
		ink = s.Palette.Accent
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		e = e.Background(s.Palette.Accent.Alpha(0.10))
	} else if e.Hovered() {
		ink = s.Palette.Text
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		e = e.Background(colors().wash)
	}
	return e.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			icon(name, 13, ink)
			for _, f := range extra {
				f()
			}
		})
	})
}

// patrolRing is the carousel's countdown: a conic ring of the accent turning
// over the track colour, the seconds left inside on the foot's own surface.
func (a *App) patrolRing() {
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
	fill, _ := a.footChrome()
	track := colors().track
	ui.Box().Style(s.Width(15), s.Height(15), s.Align(s.Center), s.Justify(s.Center)).Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.FillConicGradient(r, ui.ConicGradient{
			Stops: []ui.GradientStop{
				{Color: s.Palette.Accent, At: 0},
				{Color: s.Palette.Accent, At: frac},
				{Color: track, At: frac},
				{Color: track, At: 1},
			},
		}, r.W/2)
		pt.Fill(ui.Rect{X: r.X + 2, Y: r.Y + 2, W: r.W - 4, H: r.H - 4}, fill, (r.W-4)/2)
	}).Children(func() {
		ui.Textf("%d", left).Style(s.FontSize(8.5), s.TextColor(s.Palette.TextMuted))
	})
}

// splitTool is the prototype's split picker: an icon, the current grid size and
// a caret that opens a menu of the eight splits, instead of a framed select.
func (a *App) splitTool() {
	ink := s.Palette.TextMuted
	btn := ui.ButtonBase().Style(s.Height(26), s.Padding(0, 8), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Cursor(s.CursorPointer), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border)).Tooltip(T("menu.splitPresets"))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if btn.Hovered() || a.splitOpen {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn = btn.Background(colors().wash)
	}
	btn = btn.OnClick(func() {
		a.splitOpen = !a.splitOpen
		a.invalidate()
	}).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			icon("grid", 15, ink)
			ui.Textf(T("menu.splitN"), a.playerPage.split).Style(s.FontSize(12), s.TextColor(ink))
			icon("down", 10, s.Palette.TextMuted)
		})
	})
	open := a.splitOpen
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	ui.PopoverBase(btn, &open, popoverSurface(160, func() { a.splitDrop() }))
	a.splitOpen = open
}

// splitDrop lists the eight grids with the current one ticked.
func (a *App) splitDrop() {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, n := range playerSplits {
			n := n
			item := ui.ButtonBase().Style(s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Cursor(s.CursorPointer))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if a.playerPage.split == n || item.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				item = item.Background(colors().wash)
			}
			item.OnClick(func() {
				a.splitOpen = false
				a.setPlayerSplit(n)
				a.invalidate()
			}).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					if a.playerPage.split == n {
						ui.Text("✓").Style(s.FontSize(12), s.TextColor(s.Palette.Accent), s.Width(12))
					} else {
						ui.Box().Style(s.Width(12))
					}
					ui.Textf(T("menu.splitN"), n).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1))
				})
			})
		}
	})
}
