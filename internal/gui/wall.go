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
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/pkg/capture"
	"github.com/xukongzangpusa/cundi/pkg/pull"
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
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Background(func() s.Color { return a.stageFillLive() }), s.Overflow(s.Clip)).Children(func() {
			a.playerGridArea()
			a.playerToolbar()
		})
	})
}

// wallIdle is how long the transport stays after the pointer stops moving.
const wallIdle = 2 * time.Second

// capsuleWidth is the floating transport's width inside a picture area of w.
func capsuleWidth(w float32) float32 {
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
	return width
}

// playerGridArea is the picture area with the transport floating over its foot.
// Any pointer movement over the pictures brings it up; it fades when the pointer
// leaves or rests still for wallIdle. A file shows a seekable bar with its total
// duration; a live window shows a full bar and the time it has played.
func (a *App) playerGridArea() {
	area := ui.Box().Style(s.Grow(1), s.Width(s.Fill)).
		OnPointerMove(func(x, y float32) {
			a.wallPointerMoved(x, y)
			a.after("wall-idle", wallIdle, a.updateChrome)
			a.updateChrome()
		}).
		OnHover(func(in bool) {
			a.wallPointerHover(in)
			a.updateChrome()
		})
	area.Children(func() {
		// The layout is not settled while the view is built: read where the
		// picture area landed after the frame paints, for the next one.
		ui.AfterFrame(func() {
			if r := area.Bounds(); r.W > 0 {
				a.playerOrigin = [2]float32{r.X, r.Y}
				if a.playerAreaW != r.W {
					a.playerAreaW = r.W
					if a.areaW != nil {
						a.areaW.Set(r.W)
					}
					a.touchTransport()
				}
			}
		})
		ui.DynamicOn(a.rev.wall.Get, func(int) {
			a.playerGrid()
		})
		// The floating capsule: its content follows the picked window's state,
		// its size and opacity follow signals, so the fade never remakes it.
		ui.Show(func() bool { return a.chrome.Get() > 0.01 }, func() {
			ui.DynamicOn(a.rev.transport.Get, func(int) {
				a.floatingWallTransport()
			})
		})
	})
}

// floatingWallTransport is the wall's floating capsule over the picture area.
func (a *App) floatingWallTransport() {
	target := a.transportTarget()
	if target < 0 || a.transportInToolbar() {
		return
	}
	w := a.areaW.Peek()
	if w <= 0 {
		w = a.playerAreaW
	}
	width := capsuleWidth(w)
	a.transportWidth = width
	cell := &a.playerPage.cells[target]
	ui.Box().Style(
		s.Position(s.Absolute),
		s.Left(func() float32 { return (a.areaW.Get() - capsuleWidth(a.areaW.Get())) / 2 }),
		s.Width(func() float32 { return capsuleWidth(a.areaW.Get()) }),
		s.Bottom(44),
		s.Opacity(func() float32 { return a.chrome.Get() }),
	).Children(func() {
		switch {
		case cell.local && cell.video != nil && cell.stream != nil:
			a.localTransport(target)
		case !cell.local && cell.video != nil && cell.state == cellPlaying:
			a.liveTransport(target)
		default:
			a.idleTransport(target)
		}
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
	// The grid takes the page above the docked control bar; the transport
	// floats over the foot while the pointer is moving over the pictures.
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(gap), s.Padding(pad), s.Background(func() s.Color { return a.stageFillLive() })).Children(func() {
		for r := 0; r < n; r++ {
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Gap(gap)).Children(func() {
				for col := 0; col < n; col++ {
					a.playerCellView(r*n + col)
				}
			})
		}
	})
}

// cellStageKey is what decides the cell's stage: a live picture, a snapshot or
// the placeholder. DynamicOn keys on it so the video element is made only when
// the picture itself changes.
type cellStageKey struct {
	mode int // 0 placeholder, 1 video, 2 snapshot
	vp   *ui.VideoPlayer
	snap *ui.Bitmap
}

func (a *App) playerCellView(i int) {
	st := &a.playerPage
	cell := &st.cells[i]
	// A live stream that stops — a dropped connection reads EOF, a decode gives
	// up with an error — frees the cell here, on the main thread, before this
	// frame paints it, and starts the reconnect that keeps the window alive.
	if cell.state == cellPlaying && cell.video != nil {
		if err := ui.Untrack(cell.video.Err); err != nil {
			a.playerCellFailed(i, err)
		} else if ui.Untrack(cell.video.Ended) {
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
	box := ui.Box().Style(
		s.Grow(1), s.Height(s.Fill),
		s.Background(func() s.Color { a.rev.player.Get(); return a.cellBed(cell) }),
		s.Radius(radius), s.Overflow(s.Clip), s.Cursor(s.CursorPointer),
		// A new split slides its slots up into place once, 5px over a quarter
		// second; enterProg stays 1 at rest.
		s.Dynamic(func() s.Attr {
			if p := a.enterProg.Get(); p < 1 {
				return s.Translate(0, 5*(1-p))
			}
			return s.Attr{}
		}),
		// A jump from the event panel flashes the window.
		s.Dynamic(func() s.Attr {
			if a.flashCell == i && time.Now().Before(a.flashUntil) {
				a.flashUntilSig.Get()
				return s.Of(s.BorderWidth(2), s.BorderColor(colors().liveTag))
			}
			return s.Attr{}
		}),
	).
		OnHover(func(in bool) { a.setCellHover(i, in) }).
		OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 1 {
					// The context menu opens where the press was, on the cell
					// that was clicked.
					a.selectPlayerCell(i)
					a.openCellMenu(i, ui.Point{X: ev.X, Y: ev.Y})
				}
			case ui.PointerRelease:
				if ev.Button != 0 {
					return
				}
				now := ui.Current().Now()
				dbl := ev.Clicks >= 2 ||
					(a.lastClickCell == i && !a.lastClickAt.IsZero() && now.Sub(a.lastClickAt) <= 400*time.Millisecond)
				a.lastClickCell, a.lastClickAt = i, now
				if dbl {
					// A window that has an address but no picture starts on a
					// double click; 播放模式 gives the gesture to full screen.
					if a.bareMode {
						a.toggleBareFullScreen()
					} else if (cell.state == cellEmpty || cell.state == cellError) &&
						strings.TrimSpace(cell.addr) != "" {
						a.playPlayerCell(i)
					}
					return
				}
				a.selectPlayerCell(i)
			}
		}).
		OnDragOver(func(v sourceDrag, over bool) {
			if over && v != "" {
				if a.dropOver.Peek() != i {
					a.dropOver.Set(i)
				}
			} else if a.dropOver.Peek() == i {
				a.dropOver.Set(-1)
			}
		}).
		OnDrop(func(v sourceDrag, at ui.Point) {
			if a.dropOver.Peek() == i {
				a.dropOver.Set(-1)
			}
			if v != "" {
				a.assignSourceToCell(string(v), i)
			}
		}).
		OnDataDrop(fileDropOptions(), func(drop transfer.Drop) {
			if a.lib.importOpen {
				return
			}
			if paths, err := drop.Data.Files(); err == nil && len(paths) > 0 {
				a.dropFiles(paths, i)
			}
		})
	box = box.Children(func() {
		// The subtitle overlay sits at the foot of the picture, so the cell's
		// laid-out size is read after each frame; it only changes on a resize or
		// a split change.
		ui.AfterFrame(func() {
			r := box.Bounds()
			if r.W > 0 && r.H > 0 && (cell.viewW != r.W || cell.viewH != r.H) {
				cell.viewW, cell.viewH = r.W, r.H
			}
		})
		ui.Show(func() bool { return a.cellHover.Get() == i }, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
				s.Background(func() s.Color { return s.Palette.Text.Alpha(0.05) })).IgnoreInput(true)
		})
		a.playerCellStage(i)
		a.subtitleOverlay(i)
		a.cellBrackets(i, radius)
		// Up/Down answer on the window that owns the sound: the speaker and the
		// level ride in the picture's top-left corner, and the picture itself is
		// the label, so no window number travels with them.
		a.volumePill(i)
		// 录像在窗口右上角常显：操作员不用找按钮就能看到，hover 操作退到下一行，
		// 两者不抢角落。播放模式同样显示——录像正在发生，与界面chrome无关。
		ui.Show(func() bool {
			a.rev.player.Get()
			return cell.recording
		}, func() {
			ui.Row().Style(s.Position(s.Absolute), s.Right(6), s.Top(6), s.Gap(5), s.Align(s.Center)).IgnoreInput(true).Children(func() {
				dot(s.Hex("#ff453a"), 7)
				ui.Text(T("wall.recording")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.RGBA(255, 255, 255, 0.95)), ui.TextShadow(0, 1, 3, s.RGBA(0, 0, 0, 0.7)), s.SingleLine(true))
			})
		})
		// The context menu works in 播放模式 too: the cell is clickable anyway, and
		// the menu is where 停止并释放 and 流信息 live for a mouse-only viewer.
		ui.Show(func() bool { return a.cellMenuSig(i).Get() }, func() {
			a.cellMenuAt(i)
		})
		// 播放模式 shows the picture alone: no source name and no per-cell
		// buttons over the image.
		if a.bareMode {
			return
		}
		// The picked window states itself with one 6px dot of the accent while
		// it plays; the brackets around it say which window is picked.
		ui.Show(func() bool {
			a.rev.player.Get()
			return !a.volumePillActive(i) && cell.state == cellPlaying && !cell.paused && i == st.active
		}, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(8), s.Top(8), s.Width(6), s.Height(6), s.Radius(999), s.Background(s.Palette.
				Accent)).IgnoreInput(true)
		})
		// The sound follows one window: a small speaker and a green dot in the
		// free top-right corner, gone while the pointer is on the window so the
		// hover actions own that corner alone.
		ui.Show(func() bool {
			a.rev.player.Get()
			if a.cellHover.Get() == i || a.volHUD.Get().cell == i {
				return false
			}
			return st.audioOn && i == st.audioFocus && cell.audio && cell.state == cellPlaying && !cell.paused
		}, func() {
			ui.Row().Style(s.Position(s.Absolute), s.Right(8), s.Top(7), s.Gap(4), s.Align(s.Center)).
				IgnoreInput(true).Children(func() {
				icon("volume", 13, s.RGBA(255, 255, 255, 0.8))
				dot(s.Hex("#30d158"), 4)
			})
		})
		// The name is plain text on the picture with one soft shadow behind it —
		// no chip, no seal. A slot with no picture wears the panel's muted ink
		// instead, where white would paint nothing on paper.
		ui.Show(func() bool {
			a.rev.player.Get()
			return cell.sourceName != ""
		}, func() {
			ui.Row().Style(s.Position(s.Absolute), s.Left(9), s.Bottom(7), s.MaxWidth(s.Percent(82)), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(func() string {
					a.rev.player.Get()
					return cell.sourceName
				}).Style(s.FontSize(11),
					s.TextColor(func() s.Color {
						a.rev.player.Get()
						if a.cellShowsPicture(cell) {
							return s.RGBA(255, 255, 255, 0.78)
						}
						return a.inkSet(cell).muted
					}),
					ui.TextShadow(0, 1, 3, func() s.Color {
						if a.cellShowsPicture(cell) {
							return s.RGBA(0, 0, 0, 0.7)
						}
						return s.Transparent
					}()),
					s.SingleLine(true), s.Ellipsis("…")).Tooltip(cell.sourceName)
				ui.Show(func() bool {
					a.rev.player.Get()
					if !cell.local || cell.video == nil {
						return false
					}
					d := cell.video.Duration()
					return d > 0
				}, func() {
					ui.Text(func() string {
						a.rev.player.Get()
						if cell.local && cell.video != nil {
							if d := cell.video.Duration(); d > 0 {
								return mediaClock(d)
							}
						}
						return ""
					}).Style(s.FontSize(10), s.TextColor(s.RGBA(255, 255, 255, 0.5)), ui.TextShadow(0, 1, 3, s.RGBA(0, 0, 0, 0.7)), s.SingleLine(true))
				})
			})
		})
		// The per-window switches fade in with the pointer and out after it, so
		// an idle wall is nothing but pictures. Sound moved to the floating
		// transport, which controls whichever window is selected.
		ui.Show(func() bool {
			return a.cellHover.Get() == i && (strings.TrimSpace(cell.addr) != "" || cell.sourceID != "")
		}, func() {
			ui.DynamicOn(a.rev.player.Get, func(int) {
				// A recording occupies the corner's first row, so the hover actions
				// drop down a row rather than paint under the always-on badge.
				topY := float32(6)
				if cell.recording {
					topY = 32
				}
				ui.Box().Style(s.Position(s.Absolute), s.Right(6), s.Top(topY)).Children(func() {
					ui.Row().Style(s.Gap(4)).Children(func() {
						// 多画面全屏 already owns the screen, so a per-window 全屏
						// there has nothing to switch: the grid keeps only 清空.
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
							})
					})
				})
			})
		})
		// The bottom-right hover actions move up while 多画面全屏 owns the corner:
		// the exit disc there never fades out, so the two would sit on top of
		// each other and the disc would swallow the clicks.
		ui.Show(func() bool {
			return a.cellHover.Get() == i && (strings.TrimSpace(cell.addr) != "" || cell.sourceID != "")
		}, func() {
			ui.DynamicOn(a.rev.player.Get, func(int) {
				botY := float32(6)
				if a.gridFullScreen {
					botY = 38
				}
				ui.Box().Style(s.Position(s.Absolute), s.Right(6), s.Bottom(botY)).Children(func() {
					ui.Row().Style(s.Gap(4)).Children(func() {
						shotTip := T("wall.snapshotHint")
						shotOff := cell.state != cellPlaying || cell.stream == nil
						if shotOff {
							shotTip = T("err.noPictureToSnap")
						}
						a.playerCellButton("camera", fmt.Sprintf(T("msg.windowSnapshot"), i+1), shotTip, false, shotOff,
							func() { a.captureCell(i) })
						// A recording is stopped with the same button that started it,
						// so the button stays clickable while one runs.
						recTip := T("wall.startRecord")
						recOff := cell.state != cellPlaying || cell.stream == nil
						if cell.recording {
							recTip, recOff = T("wall.stopRecord"), false
						}
						a.playerCellButton("disk", fmt.Sprintf(T("msg.windowRecord"), i+1), recTip,
							cell.recording, recOff, func() { a.toggleCellRecording(i) })
					})
				})
			})
		})
		// A row held over the slot dashes its edge in the accent, the one moment
		// the cell borrows a whole frame.
		ui.Show(func() bool { return a.dropOver.Get() == i }, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0)).IgnoreInput(true).
				Draw(func(pt *ui.Painter, r ui.Rect) {
					pt.StrokeDashed(r, s.Palette.Accent, radius, 1.5)
				})
		})
	})
}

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
	// The row picked in the play list marks every window showing that source, so
	// a stream playing in several slots reads as one selection. The mark is
	// transient: a click raises it for a moment, then it clears like the bar.
	// A listed window ignores the pointer (the operator is over the panel); any
	// other window rides the transport's opacity, so the mark clears with the bar
	// when the pointer leaves or rests still.
	ui.DynamicOn(a.theme.Get, func(string) {
		c := ui.Current()
		st := &a.playerPage
		t := ui.Untrack(c.Theme)
		shadow, sx, sy := s.RGBA(0, 0, 0, 0.55), float32(0), float32(1)
		if !t.Dark {
			shadow, sx, sy = s.RGBA(255, 255, 255, 0.55), 0, 0
		}
		ov := ui.Box().Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
			s.Opacity(func() float32 {
				a.rev.player.Get()
				a.listedSig.Get()
				a.libSel.Get()
				if a.listedHighlight(i) {
					return 1
				}
				if i == st.active {
					return a.chrome.Get()
				}
				return 0
			}),
		).IgnoreInput(true)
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
	})
}

// cellMenuAt is the wall cell's right-click menu; 添加源 opens the import dialog
// with this window as its target. The menu anchors on a zero-size marker at the
// press point inside the cell: anchored to the whole cell a full-window cell
// (播放模式, 多画面全屏) leaves no room beside it and the list collapses.
func (a *App) cellMenuAt(i int) {
	st := &a.playerPage
	cell := &st.cells[i]
	open := a.cellMenuSig(i)
	closeMenu := func() { a.closeCellMenu() }
	// Rows are built the same way the menu bar's drop-downs are, so a right
	// click reads like 视频 → 流信息 and not like a second menu style.
	items := []menuEntry{
		{icon: "plus", label: T("wall.addSource"), onClick: func() {
			closeMenu()
			a.openImport(i)
		}},
		{icon: "play", label: T("wall.start"), onClick: func() {
			closeMenu()
			a.playPlayerCell(i)
		}},
	}
	if cell.local {
		items = append(items, menuEntry{icon: "refresh", label: T("wall.playFromStart"), onClick: func() {
			closeMenu()
			a.restartLocalCell(i)
		}})
	}
	// 字幕 is a sub-menu: the same rows as the menu bar's drop-downs, so the
	// candidates open beside the parent row instead of lengthening the cell menu.
	subEntries := a.subtitleEntries(i)
	subItem := menuEntry{icon: "list", label: T("sub.menu"), children: subEntries}
	if len(subEntries) == 1 && subEntries[0].disabled {
		subItem.disabled = true
	}
	items = append(items, subItem)
	items = append(items,
		menuEntry{icon: "stop", label: T("wall.stopRelease"), onClick: func() {
			closeMenu()
			a.stopPlayerCell(i)
		}},
		menuSep(),
		menuEntry{icon: "info", label: T("menu.streamInfo"), onClick: func() {
			closeMenu()
			a.openStreamInfo(i)
		}},
		menuEntry{icon: "edit", label: T("wall.windowProps"), onClick: func() {
			closeMenu()
			a.openProps(i)
		}},
		menuSep(),
		menuEntry{icon: "trash", label: T("wall.clear"), onClick: func() {
			closeMenu()
			a.clearPlayerCell(i)
		}},
	)
	pos := a.cellMenuPos.Peek()
	at := ui.Box().Style(s.Position(s.Absolute), s.Left(pos.X), s.Top(pos.Y), s.Width(0), s.Height(0))
	ui.PopoverBase(at, open, popoverSurface(190, func() { a.menuDrop(items) }),
		ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 2})
	ui.Watch(open.Get, func(on, prev bool) {
		if !on && prev && a.playerPage.cellMenuFor == i {
			a.playerPage.cellMenuFor = -1
			a.closeSubMenuFlyout()
		}
	})
}

// playerCellButton is the prototype's hover action: a 22px glass square with a
// white hairline over the picture, brightening to a white wash under the
// pointer. A disabled one keeps its icon at a third of the ink.
func (a *App) playerCellButton(name, label, tip string, active, disabled bool, fn func()) ui.Element {
	ink := s.RGBA(255, 255, 255, 0.85)
	bg := s.RGBA(0, 0, 0, 0.5)
	attrs := []s.Attr{s.Width(22), s.Height(22), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Background(bg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.10))}
	if disabled {
		attrs = append(attrs, s.Opacity(0.35), s.Cursor(s.CursorDefault))
	} else {
		attrs = append(attrs, s.Cursor(s.CursorPointer), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.16))))
		if active {
			attrs = append(attrs, s.Background(s.RGBA(255, 255, 255, 0.16)))
			ink = s.Hex("#ffffff")
		}
	}
	e := ui.ButtonBase().Style(attrs...).Label(label).Tooltip(tip)
	if disabled {
		e = e.Disabled(true)
	} else {
		e = e.OnClick(fn)
	}
	return e.Children(func() { icon(name, 13, ink) })
}

// playerCellStage draws the state layer an empty or waking slot shows.
func (a *App) playerCellStage(i int) {
	cell := &a.playerPage.cells[i]
	// A picture keeps a black bed: a tinted letterbox would stain the film it
	// frames. Only an empty, waking or failed window is recessed into the skin.
	ui.Box().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Background(func() s.Color { a.rev.player.Get(); return a.cellBed(cell) }),
		s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.DynamicOn(func() cellStageKey {
			a.rev.player.Get()
			switch {
			case cell.state == cellPlaying && cell.video != nil && !(cell.paused && cell.snap != nil):
				return cellStageKey{mode: 1, vp: cell.video}
			case cell.snap != nil && ((cell.state == cellPlaying && cell.video != nil && cell.paused) ||
				(cell.state == cellEmpty && strings.TrimSpace(cell.addr) != "")):
				return cellStageKey{mode: 2, snap: cell.snap}
			default:
				return cellStageKey{mode: 0}
			}
		}, func(k cellStageKey) {
			switch k.mode {
			case 1:
				ui.Video(k.vp).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
			case 2:
				a.cellSnapshotStage(k.snap)
			default:
				// The prototype puts a faint brand mark behind every slot that is
				// not showing a picture, so an empty wall still reads as this
				// player.
				a.cellWatermark()
				a.cellPlaceholder(i)
			}
		})
	})
}

// cellPlaceholder is the state text an empty or waking slot shows over the
// watermark.
func (a *App) cellPlaceholder(i int) {
	cell := &a.playerPage.cells[i]
	p := colors()
	ui.Show(live(a.rev.player, func() bool { return cell.state == cellLoading }), func() {
		ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			ui.Spinner()
			ui.Text(T("state.pulling")).Style(s.FontSize(12), s.TextColor(func() s.Color { return colors().emptyMuted }))
		})
	})
	ui.Show(live(a.rev.player, func() bool { return cell.state == cellReconnecting }), func() {
		ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(16)).Children(func() {
			ui.Spinner()
			ui.Text(func() string {
				a.rev.player.Get()
				return fmt.Sprintf(T("state.reconnectingAttempt"), cell.attempt)
			}).Style(s.FontSize(12), s.TextColor(func() s.Color { return colors().emptyWarn }))
			ui.Show(live(a.rev.player, func() bool { return cell.err != nil }), func() {
				ui.Text(func() string {
					a.rev.player.Get()
					if cell.err == nil {
						return ""
					}
					return message(cell.err)
				}).Style(s.FontSize(11), s.TextColor(func() s.Color { return colors().emptyMuted }), s.SingleLine(true), s.Ellipsis("…"))
			})
		})
	})
	ui.Show(live(a.rev.player, func() bool { return cell.state == cellError }), func() {
		ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(16)).Children(func() {
			icon("bell", 18, p.emptyDanger)
			ui.Text(func() string {
				a.rev.player.Get()
				msg := T("state.playFailed")
				if cell.err != nil {
					msg = message(cell.err)
				}
				return msg
			}).Style(s.FontSize(12), s.TextColor(func() s.Color { return colors().emptyMuted }))
			a.cellLink(T("common.retry"), func() { a.playPlayerCell(i) })
		})
	})
}

// cellSnapshotStage paints what a window last played when it has no live frame
// to show: the snapshot fills the cell, and nothing else. The picture carries no
// button; starting again is a double click in the play list or 播放 on the
// toolbar.
func (a *App) cellSnapshotStage(snap *ui.Bitmap) {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Image(snap).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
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
	ui.Column().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Icon(mark).Style(s.Width(size*w/h), s.Height(size), s.TextColor(s.Palette.Text),
			s.Opacity(func() float32 {
				if a.theme != nil {
					a.theme.Get()
				}
				return lookFor(a.effectiveMode()).wm
			})).Label("Cundi")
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
	// The strip stays on the look's own surface, separated from the stage by tone
	// alone: quiet enough to sit under the pictures for hours, tinted only by the
	// controls that are on.
	ui.Column().Style(s.Width(s.Fill), s.Background(s.Palette.Surface)).Children(func() {
		// Dense walls dock the transport in the toolbar, so the picture area
		// draws no floating capsule at all.
		ui.Show(func() bool {
			a.rev.wall.Get()
			return a.transportInToolbar()
		}, func() {
			ui.DynamicOn(a.rev.transport.Get, func(int) {
				a.toolbarTransport()
			})
		})
		ui.DynamicOn(a.rev.wall.Get, func(int) {
			a.toolbarRow()
		})
	})
}

// toolbarRow is the strip's tool row: rebuilt when the toolbar's own state
// (split, patrol, audio switch, play list) changes, never per frame.
func (a *App) toolbarRow() {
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
		// The wall's own clock: a green dot and the running second. The text
		// follows a signal ticked once a second, so the second hand moves
		// without rebuilding the wall.
		if !a.clockArmed {
			a.clockArmed = true
			a.armClock(ui.Current())
		}
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(0, 6)).Children(func() {
			dot(s.Hex("#30d158"), 4)
			ui.Text(a.clock).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		// The trailing switch shows or hides the play list, which is always on the
		// window's right. It follows treeVisible on its own, so toggling the list
		// rebuilds this one button and not the wall's pictures.
		ui.DynamicOn(a.treeVisible.Get, func(bool) {
			shown := a.treeVisible.Peek()
			listTip := T("wall.hidePlaylist")
			if !shown {
				listTip = T("wall.showPlaylist")
			}
			lbAttrs := []s.Attr{s.Height(26), s.Width(30), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(colors().wash))}
			listInk := s.Palette.TextMuted
			if shown {
				listInk = s.Palette.Accent
				lbAttrs = append(lbAttrs, s.Background(s.Palette.Accent.Alpha(0.10)))
			}
			lb := ui.ButtonBase().Style(lbAttrs...).Tooltip(listTip).Label(listTip)
			lb.OnClick(a.toggleTreeVisible).Children(func() {
				icon("list", 13, listInk)
			})
		})
	}
	ui.Row().Style(s.Height(36), s.Width(s.Fill), s.Padding(0, 10), s.Gap(2), s.Align(s.Center)).Children(tools)
}

// toolbarTool is one strip tool, icon only in a fixed cell: the pointer only
// tints it and the tooltip names it, so the strip never reflows and the tools
// beside it never move. on paints the tool as engaged; extra draws a badge in
// the cell, like the patrol ring.
func toolbarTool(name, tip string, on bool, fn func(), extra ...func()) ui.Element {
	ink := s.Palette.TextMuted
	w := float32(30)
	if len(extra) > 0 {
		// The countdown ring rides in the cell; it is part of the layout in
		// either state, so turning the carousel on never shifts the strip.
		w = 34
	}
	attrs := []s.Attr{s.Height(26), s.Width(w), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(colors().wash))}
	if on {
		ink = s.Palette.Accent
		attrs = append(attrs, s.Background(s.Palette.Accent.Alpha(0.10)))
	}
	e := ui.ButtonBase().Style(attrs...).Tooltip(tip).OnClick(fn)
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
	fracAt := func(left int) float32 {
		total := a.patrolSeconds()
		if left < 0 {
			left = 0
		}
		if left > total {
			left = total
		}
		if total <= 0 {
			return 0
		}
		return float32(total-left) / float32(total)
	}
	track := colors().track
	ring := ui.Box().Style(s.Width(15), s.Height(15), s.Align(s.Center), s.Justify(s.Center)).Draw(func(pt *ui.Painter, r ui.Rect) {
		left := a.patrolLeftSig.Peek()
		frac := fracAt(left)
		pt.FillConicGradient(r, ui.ConicGradient{
			Stops: []ui.GradientStop{
				{Color: s.Palette.Accent, At: 0},
				{Color: s.Palette.Accent, At: frac},
				{Color: track, At: frac},
				{Color: track, At: 1},
			},
		}, r.W/2)
		pt.Fill(ui.Rect{X: r.X + 2, Y: r.Y + 2, W: r.W - 4, H: r.H - 4}, s.Palette.Surface, (r.W-4)/2)
	})
	ui.Effect(func() {
		a.patrolLeftSig.Get()
		ring.Repaint()
	})
	ring.Children(func() {
		ui.Text(func() string {
			left := a.patrolLeftSig.Get()
			if left < 0 {
				left = 0
			}
			return strconv.Itoa(left)
		}).Style(s.FontSize(8.5), s.TextColor(s.Palette.TextMuted))
	})
}

// splitTool is the prototype's split picker: an icon, the current grid size and
// a caret that opens a menu of the eight splits, instead of a framed select.
func (a *App) splitTool() {
	ink := s.Palette.TextMuted
	attrs := []s.Attr{s.Height(26), s.Padding(0, 8), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Cursor(s.CursorPointer), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Hover(s.Background(colors().wash))}
	if a.splitOpen.Peek() {
		attrs = append(attrs, s.Background(colors().wash))
	}
	btn := ui.ButtonBase().Style(attrs...).Tooltip(T("menu.splitPresets"))
	btn = btn.OnClick(func() {
		a.splitOpen.Set(!a.splitOpen.Peek())
	}).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			icon("grid", 15, ink)
			ui.Text(func() string {
				a.rev.wall.Get()
				return fmt.Sprintf(T("menu.splitN"), a.playerPage.split)
			}).Style(s.FontSize(12), s.TextColor(ink))
			icon("down", 10, s.Palette.TextMuted)
		})
	})
	ui.PopoverBase(btn, a.splitOpen, popoverSurface(160, func() {
		ui.DynamicOn(a.rev.wall.Get, func(int) { a.splitDrop() })
	}))
}

// splitDrop lists the eight grids with the current one ticked.
func (a *App) splitDrop() {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		for _, n := range playerSplits {
			n := n
			itemAttrs := []s.Attr{s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Cursor(s.CursorPointer), s.Hover(s.Background(colors().wash))}
			if a.playerPage.split == n {
				itemAttrs = append(itemAttrs, s.Background(colors().wash))
			}
			item := ui.ButtonBase().Style(itemAttrs...)
			item.OnClick(func() {
				a.splitOpen.Set(false)
				a.setPlayerSplit(n)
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
