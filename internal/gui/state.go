// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

// Package gui is the native front end of the Cundi player: a N×N monitoring wall
// where every cell pulls its own HTTP-FLV, WS-FLV or HLS stream, decodes it with
// FFmpeg and, when audio output is on, plays it through the local device. The
// package holds state and renders it natively; it never loads a web page.
package gui

import (
	"context"
	"image"
	"log/slog"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/data"
	"github.com/xukongzangpusa/cundi/pkg/audio"
	"github.com/xukongzangpusa/cundi/pkg/conf"
	"github.com/xukongzangpusa/cundi/pkg/player"
	"github.com/xukongzangpusa/cundi/pkg/pull"
	"github.com/xukongzangpusa/cundi/pkg/record"
	"github.com/xukongzangpusa/cundi/pkg/subtitle"
)

// chromeFadeFor is the reference player's fade: the control bar and the picked
// window's outline come and go in a quarter second. The clock drives it, so a
// fast display does not rush the fade the way a per-frame step would.
const chromeFadeFor = 250 * time.Millisecond

// fade eases an opacity toward a target over chromeFadeFor. A new target
// restarts the ease from wherever the opacity stands, so reversing mid-fade
// never jumps.
type fade struct {
	alpha float32
	from  float32
	to    float32
	at    time.Time
}

// step moves f toward want and reports whether another frame is needed.
func (f *fade) step(now time.Time, want float32) bool {
	if want != f.to {
		f.from, f.to, f.at = f.alpha, want, now
	}
	if f.alpha == f.to {
		return false
	}
	p := float32(now.Sub(f.at)) / float32(chromeFadeFor)
	if p >= 1 {
		f.alpha = f.to
		return false
	}
	if p < 0 {
		p = 0
	}
	f.alpha = f.from + (f.to-f.from)*p
	return true
}

// stop puts the opacity at v with no fade under way.
func (f *fade) stop(v float32) { *f = fade{alpha: v, from: v, to: v} }

type cellState int

const (
	cellEmpty cellState = iota
	cellLoading
	cellPlaying
	cellError
	// cellReconnecting is a live cell that fell out of playback and is waiting
	// for its next attempt. It differs from cellLoading in that it already failed
	// at least once, which is what the stage says (重连中（第 N 次）).
	cellReconnecting
)

// App is the whole player state. The view runs on the main thread and reads it;
// background work publishes through post (Window.Update), so a field is only
// written on the main thread.
type App struct {
	cfg  conf.PlayerFile
	log  *slog.Logger
	win  *mygo.Window
	dark bool
	// headlessMu guards headlessQ when there is no window: post queues its
	// callback from whichever goroutine finished the work, and the test
	// goroutine drains the queue through observe. State is then only ever
	// touched on that one goroutine — the message loop's guarantee, kept
	// without a window.
	headlessMu sync.Mutex
	headlessQ  []func()
	// themePref is the stored appearance choice (cinema/cinema-light/system).
	// dark is the resolved mode the view paints; it follows the OS while themePref
	// is system and stops once the operator picks a mode.
	themePref string
	// langPref is the stored language choice ("", "zh" or "en"). Empty follows
	// the OS, which is also what a first run does before anything is stored.
	langPref string
	// recordDir is the stored recording folder; empty uses the default beside
	// the executable. Like the language it is kept while 记住布局与外观 is off.
	recordDir string
	// recordDirOpen/recordDirText/recordDirErr drive the 录像目录 dialog.
	recordDirOpen bool
	recordDirText string
	recordDirErr  string
	// scale is the interface size from scaleModes; View hands its factor to
	// Context.SetZoom, so the whole native view scales without relayout work.
	// scaleCustom is the percentage the custom level uses (80..200).
	scale       string
	scaleCustom float32
	scaleOpen   bool
	// Theme picker dialog: themeDraft is previewed live through effectiveMode
	// and only written to themePref when the operator confirms.
	themeOpen   bool
	themeDraft  string
	themeFilter string
	// remember keeps the stored view: while it is set, a start restores the
	// appearance, size and panel layout the operator left, and 外观 carries the
	// switch. defaultUI is the configured first-run view, which both that switch
	// and 回到默认 restore.
	remember  bool
	defaultUI conf.PlayerUI
	// themeManual records an explicit choice, so a following-system preference is
	// not overwritten by the OS appearance mid-session.
	themeManual bool
	// themeExplicit marks that 跟随系统 was picked by the operator rather than
	// written as an older build's default; only an explicit system survives load.
	themeExplicit bool
	// buttonsDark tracks the theme last given to the system window buttons of the
	// hidden title bar, so the view repaints them only when the mode changes;
	// buttonsSet records that the platform was told at least once.
	buttonsDark bool
	buttonsSet  bool
	// playerOrigin is where the picture area starts.
	playerOrigin [2]float32
	// playerAreaW is the picture area's width, read after the frame laid it out.
	playerAreaW float32

	toastUntil time.Time
	// toastFn is the 撤销 action behind a destructive toast; it runs before the
	// pill disappears and clears it.
	toastFn func()

	playerPage playerState
	lib        libraryState
	// gb is the 打开 GB28181 流 form: the device to invite and the local receive
	// address the operator chose.
	gb gbState

	// events is the event panel's ring: newest first, capped at eventLimit.
	events []wallEvent
	// gridSplitSeen is the split the wall last painted; a change restarts the
	// cells' entrance slide through enterProg.
	gridSplitSeen int
	// flashCell highlights the window an event jumped to; flashUntil ends it.
	flashCell  int
	flashUntil time.Time
	// listedUntil ends the play list's mark on the windows a row click just
	// selected. Zero means no row click is showing.
	listedUntil time.Time
	// transportWidth is the width of the floating transport this frame, so its
	// narrow layout knows what has to make room for the seek bar.
	transportWidth float32
	// chromeShownAt wakes the transport for a moment after a key seek, so the
	// arrow keys show where the film went.
	chromeShownAt time.Time
	// streamInfo and props are the two read-only inspectors opened from a window.
	// 流信息 lives in its own peer window; props stays a dialog over the wall.
	streamInfo streamInfoState
	propsOpen  bool
	propsCell  int
	// manageWin and infoWin are the inspector peers: 分组管理 and 流信息 open
	// beside the player rather than over it, so the wall keeps playing and
	// answering while they are read. Nil until first opened.
	manageWin *mygo.Window
	infoWin   *mygo.Window
	// manageShown and infoShown track the peers' visibility against the open
	// flags, so the sync shows or hides a window only on the transition.
	manageShown bool
	infoShown   bool
	// The inspectors' seats are remembered for the session: reopening lands
	// where the operator left them, beside the pictures rather than over them.
	manageX, manageY, manageW, manageH int
	infoX, infoY, infoW, infoH         int

	// positions remembers where each local file last stopped, keyed by its
	// lowercased path with the seconds it reached; positionsAt is when the
	// playing files' positions were last written.
	positions   map[string]float64
	positionsAt time.Time
	// subtitles remembers each local video's caption choice, keyed the same
	// way: the file picked (empty for the automatic pick), whether captions were
	// turned off, the delay and the text size. Like a film's place it is kept
	// while 记住布局与外观 is off.
	subtitles map[string]subPref
	// subtitleAuto is 自动加载字幕: a local video opens with the best caption
	// file beside it, unless captions were turned off for that file.
	subtitleAuto bool
	// subtitleSnapshot is 抓图包含字幕: snapshots and paused stills composite
	// the visible caption over the decoded frame.
	subtitleSnapshot bool
	// subtitleOpen and subtitleCell drive the caption picker dialog.
	subtitleOpen bool
	subtitleCell int
	// subEmbeddedCache holds recently extracted embedded tracks keyed by the
	// lowercased video path, so replaying a file does not demux it again.
	subEmbeddedCache     map[string][]player.EmbeddedSubtitle
	subEmbeddedCacheKeys []string
	// seekSeconds is how far the transport's buttons and the arrow keys move a
	// local file; zero means the 5 s default.
	seekSeconds int
	// autoPlay starts a source as soon as it reaches a window through a group
	// switch or a restart; both import dialogs and 打开文件 always start what they
	// bring.
	autoPlay bool
	// lowLatency is 低延迟直播: a live stream shows its picture as it arrives
	// instead of holding it until the sound reaches it, and the audio queue
	// drops a burst rather than stalling the demuxer. Local files ignore it.
	lowLatency bool
	// minimizePause is the viewing preference; minimizePaused is its live window state.
	minimizePause  bool
	minimizePaused bool
	// prefsDirty marks the AppSetting document as changed; flushPrefs writes it
	// once the operator stops dragging.
	prefsDirty bool
	prefsAt    time.Time
	// prefsLoaded records that a stored document was applied, so the first-run
	// seeds (both system groups open) do not override it.
	prefsLoaded bool
	// winWidth and winHeight are the page size the view last laid out in, in its
	// own units (before the interface scale), so the next start reopens the same
	// view at any zoom.
	winWidth, winHeight int
	// panelAnim* drive the play list's slide: the shown shell width travels
	// from panelAnimFrom to panelAnimTo between panelAnimAt, and with
	// panelAnimResize the window grows or shrinks by the same pixels around
	// panelAnimWall, the width the wall keeps while it does. panelLoop is the
	// window's frame loop that steps the slide.
	panelAnimOn     bool
	panelAnimResize bool
	panelAnimFrom   float32
	panelAnimTo     float32
	panelAnimWall   float32
	// panelAnimNext is the shown width the window's current outer width was
	// last derived from (panelShownWidthNow pairs it on a mid-slide reversal).
	// panelAnimBaseOuter is the outer window width in window DIPs captured when
	// the slide starts; each frame's outer width is derived from it by delta.
	panelAnimBaseOuter int
	panelAnimNext      float32
	panelAnimAt        time.Time
	panelLoop          *ui.FrameLoop
	// panelStepping is set while a step applies the window's bounds: the frame
	// SetBounds' WM_SIZE draws runs the frame loops again, and that nested run
	// must not step or resize a second time.
	panelStepping bool

	// layouts are the saved snapshots the 媒体 menu lists.
	layouts          []data.Layout
	layoutSaveOpen   bool
	layoutManageOpen bool
	layoutName       string
	layoutErr        string

	// help, contact and about are the three static dialogs under 帮助.
	helpOpen    bool
	contactOpen bool
	aboutOpen   bool

	// seekStepOpen edits a custom 快进/快退步长; seekStepInput is the field's text
	// and seekStepErr what the last invalid value said.
	seekStepOpen  bool
	seekStepInput string
	seekStepErr   string
	// toolbarVisible and treeVisible are the 视图 menu's two checked panels.
	toolbarVisible bool
	// importDragOver and windowDragOver track a dragged file over the import
	// drop zone and over the window.
	importDragOver bool
	windowDragOver bool
	// gridFullScreen hides every panel and fills the window with the wall.
	gridFullScreen bool
	// focusFull is whether the focus layer itself took the OS window full
	// screen. 多画面全屏 owning the screen already needs no switch, and leaving
	// focus hands the screen back only when focus took it.
	focusFull bool
	// bareMode is 播放模式: the wall edge to edge with no title bar, menu,
	// toolbar or panels, so a film fills the window.
	bareMode bool
	// bareFull is whether 播放模式 also fills the screen, which the F key
	// toggles.
	bareFull bool
	// bareChromeAt is when 播放模式 was entered: the brand row rides in for
	// wallIdle from there, then fades like the transport.
	bareChromeAt time.Time
	// transportFade, transportShown and transportHideAt drive the overlay
	// chrome that floats over a picture: the focus layer's title band and OSC,
	// and 播放模式's brand row and transport strip. It comes up when the pointer
	// nears an edge and fades out once it leaves; only one of those layers is on
	// screen at a time, so they share one pair of timers.
	transportFade   fade
	transportShown  bool
	transportHideAt time.Time
	// focusCell is the single-window focus layer; -1 means the normal wall.
	focusCell int
	// patrol rotates groups while the wall is in the normal view.
	patrol     bool
	patrolLeft int
	patrolAt   time.Time
	// carouselOpen is the 轮播管理 peer, a window opened from 媒体 like 分组管理.
	// carouselOrder and carouselOff are the arrangement it edits: the group IDs in
	// rotation order, and the groups kept out of the rotation. Both persist with
	// the other view preferences.
	carouselOpen                               bool
	carouselOrder                              []string
	carouselOff                                map[string]bool
	carouselWin                                *mygo.Window
	carouselShown                              bool
	carouselX, carouselY, carouselW, carouselH int
	// menuFlyout is the open menu bar drop-down, a window of its own so it
	// can extend beyond the main window's edges as a menu does; nil while
	// closed. subMenuFlyout is the open sub-menu, owned by menuFlyout so it
	// closes with it.
	menuFlyout    *mygo.Window
	subMenuFlyout *mygo.Window
	// carouselIntervalOpen edits a custom rotation pause: carouselIntervalInput
	// is the field's text and carouselIntervalErr what the last invalid value said.
	carouselIntervalOpen  bool
	carouselIntervalInput string
	carouselIntervalErr   string

	// ---- reactive view state ----
	//
	// The window's view is built once: the elements stay for the life of the
	// window, and what changes is bound to signals. Interactive state below is a
	// signal the widgets read and write directly; plain model fields are
	// published to views through the revision signals in rev, whose bindings
	// read them again when the revision changes.
	//
	// page is the top-level page the window shows: 0 the wall, 1 the focus layer,
	// 2 多画面全屏, 3 播放模式. It changes only when one of those switches, and
	// the page subtree is remade then.
	page *ui.Signal[int]
	// theme is the resolved appearance mode the concrete colours (stage, bars)
	// follow; themeFor is what the window is set to.
	theme *ui.Signal[string]
	// zoom is the interface scale factor, handed to the window as it changes.
	zoom *ui.Signal[float32]
	// onTop, menuOpen, subMenuOpen, subMenuFor, splitOpen and treeVisible are
	// the controls' own state.
	onTop       *ui.Signal[bool]
	menuOpen    *ui.Signal[int]
	subMenuOpen *ui.Signal[bool]
	subMenuFor  *ui.Signal[string]
	splitOpen   *ui.Signal[bool]
	treeVisible *ui.Signal[bool]
	// libWidth is the play list's width: the grip drags it and the panel slides
	// between zero and it. panelW is the width the shell shows now, grip
	// included, and wallLock holds the wall at a fixed width while the window
	// resizes for the slide (zero lets the wall take the room it has).
	libWidth *ui.Signal[float32]
	panelW   *ui.Signal[float32]
	wallLock *ui.Signal[float32]
	// libSel is the selected source row, bound by the rows' styles so selecting
	// one never rebuilds the list.
	libSel *ui.Signal[string]
	// toastText is the pill's text; empty hides it. toastFn is its 撤销 action.
	toastText *ui.Signal[string]
	// chrome is the overlay layer's opacity, shared by the floating transport,
	// the picked window's outline and the focus layer's bands.
	chrome *ui.Signal[float32]
	// clock is the toolbar clock text, ticked once a second.
	clock *ui.Signal[string]
	// seek is the seek bar's preview state; it ticks when the pointer's hover or
	// drag moves so the bar and its time pill follow without a rebuild.
	seek *ui.Signal[int]
	// cellMenuPos is where the cell context menu opens, in window coordinates.
	cellMenuPos *ui.Signal[ui.Point]
	// flashCellSig and listedSig wake the cells when an event flash or the play
	// list's mark starts or ends; their values are the deadline.
	flashUntilSig *ui.Signal[int64]
	listedSig     *ui.Signal[int64]
	// dropOver is the cell a dragged play list row is over, -1 for none.
	dropOver *ui.Signal[int]
	// patrolLeft is the carousel's countdown in seconds.
	patrolLeftSig *ui.Signal[int]
	// volHUD is the level chip shown after Up/Down: its deadline and cell.
	volHUD *ui.Signal[volHUDState]
	// wallHover is the pointer's presence and idle clock over the picture area.
	wallHover *ui.Signal[wallHoverState]
	// cellHover is the wall cell the pointer is on, -1 for none.
	cellHover *ui.Signal[int]
	// focusHover is the focus layer's edge bands under the pointer: bit 1 top,
	// bit 2 bottom.
	focusHover *ui.Signal[int]
	// enterProg is the cells' entrance slide, 1 at rest.
	enterProg *ui.Signal[float32]
	// areaW is the picture area's width, published for the transport sizing.
	areaW *ui.Signal[float32]

	// rev holds the revision signals of plain model state; a view region or a
	// binding reads one and is remade or re-run when the model changes.
	rev struct {
		menu      *ui.Signal[int]
		lib       *ui.Signal[int]
		player    *ui.Signal[int]
		wall      *ui.Signal[int]
		transport *ui.Signal[int]
		dialog    *ui.Signal[int]
		events    *ui.Signal[int]
	}
	// timers holds each named timer's deadline and its MyGo cancel function, so
	// scheduling one twice replaces the previous timer instead of piling stale
	// ones up in the engine.
	timers map[string]pendingTimer
	// mainCtx is the main window's context, captured as its view is made.
	mainCtx *ui.Context
	// rowClickKey and rowClickAt remember the last list row released, so a
	// second release on the same row counts as a double click even if the
	// first click rebuilt the view and replaced the row's node.
	rowClickKey string
	rowClickAt  time.Time
	// volSigs holds each window's volume signal, so the level slider redraws
	// while dragging without rebuilding the tree.
	volSigs map[*playerCell]*ui.Signal[int]
	// clockArmed marks the clock timer as running.
	clockArmed bool
	// posArmed marks the local-position save timer as running.
	posArmed bool
	// watchArmed marks the playback watchdog timer as running.
	watchArmed bool
	// watchTicks counts watchdog passes.
	watchTicks int
	// gridSeen marks the wall's first layout, so launch does not animate.
	gridSeen bool
	// binds holds the signals behind pointer-bound inputs (map[*string]*ui.Signal[string]
	// and map[*bool]*ui.Signal[bool]); syncBinds copies the App fields into them.
	binds map[any]any
	// scrolls keeps each scroll view's offset across rebuilds.
	scrolls map[string]*ui.ScrollState
	// dialogSigs keeps each dialog's open signal across rebuilds.
	dialogSigs map[string]*ui.Signal[bool]
	// keyBools keeps row check boxes' signals across rebuilds.
	keyBools map[string]*ui.Signal[bool]
	// treeOpen is the media tree's expanded set, shared across rebuilds.
	treeOpen *ui.Set[string]
	// menuSigs keeps each top menu's popover open signal.
	menuSigs map[int]*ui.Signal[bool]
	// cellMenuSigs keeps each wall cell's context menu open signal.
	cellMenuSigs map[int]*ui.Signal[bool]
	// lastClickCell and lastClickAt remember the last primary release on a
	// cell, so a second click on it within doubleClickSpan counts as a double
	// click even when a rebuilt tree gave the cell a new node id.
	lastClickCell int
	lastClickAt   time.Time
	// gridEnterAt starts the cells' entrance slide when the split changes.
	gridEnterAt time.Time
	// volDrag tracks a press on the transport's volume bar.
	volDrag     bool
	volDragCell int
	// seekHover, seekX, seekDown, seekCell and seekW track the local seek bar's
	// pointer, so a press and drag previews and then seeks on release.
	seekHover bool
	seekX     float32
	seekDown  bool
	seekCell  int
	seekW     float32
}

// volHUDState is the volume chip's state: which window, its level and when the
// chip goes.
type volHUDState struct {
	cell  int
	level int
	alpha float32
	at    int64 // unix nanoseconds
}

// wallHoverState is the pointer's presence over the picture area and when it
// last moved, in unix nanoseconds.
type wallHoverState struct {
	on bool
	at int64
	x  float32
	y  float32
}

// playerCell is one slot of the wall. Each cell owns its address, stream, picture
// and audio device, so stopping or clearing one never touches a neighbour, and
// its seq makes a late-opening pull drop itself.
type playerCell struct {
	addr   string
	proto  pull.Protocol
	stream *player.Stream
	video  *ui.VideoPlayer
	sink   *audio.Device
	state  cellState
	err    error
	// sourceID binds this cell to a media library row; sourceAddr is the
	// address the row had when it was placed, so typing a different address by
	// hand unbinds the cell instead of lying about which source is playing.
	sourceID   string
	sourceName string
	sourceAddr string
	// local is a file on this machine; it plays through player.Open and ends
	// instead of reconnecting.
	local bool
	// recorder is the cell's recording writer, held across reconnects so a
	// recording survives the stream dying; recording says it is running.
	recorder  *record.Recorder
	recording bool
	// recSub is the sidecar .srt writer for the current recording segment.
	recSub *recSubWriter
	// startAt is where the file this cell plays began, so the transport shows
	// startAt plus the player's own position; resume is where the next open is
	// asked to begin (a resume point, a seek target, or zero). playAddr is the
	// file the open stream actually came from, which a row bound over it must
	// not confuse with the address the cell now carries.
	startAt  time.Duration
	resume   time.Duration
	playAddr string
	// seekTo, seekSet and seekDrag drive the transport bar: a press previews
	// seekTo, the file is reopened when the pointer is released, and seekSet
	// keeps the bar showing the target until the new position plays.
	seekTo   time.Duration
	seekSet  bool
	seekDrag bool
	// loop replays a local file from its start when it ends.
	loop bool
	// snap is the first picture the last successful pull produced, kept after
	// the decoder is released; paused marks a local file held on its frame.
	// Both make a window that is not playing still show what it had.
	snap   *ui.Bitmap
	paused bool
	// resumeOnRestore keeps a manual pause closed while reopening automatic ones.
	resumeOnRestore bool
	// audio is whether this cell currently sounds. Only the focus cell can, so
	// the wall has a single sound outlet no matter how many streams play.
	// audioOpening marks a device being opened off the UI thread for this cell.
	// volume is the level this window remembers, used when it starts sounding;
	// volumeSet separates an operator's 0% from a cell that never had a level.
	audio        bool
	audioOpening bool
	volume       int
	volumeSet    bool
	seq          int
	// cancel stops the open in flight and retry is the pending backoff timer;
	// attempt counts consecutive reconnects. Stopping the cell drops all three,
	// so no goroutine can bring the stream back after the operator stopped it.
	// playedAt is when the current stream started playing; only a failure after
	// stable play clears the backoff, not one right after a successful open.
	attempt  int
	playedAt time.Time
	cancel   context.CancelFunc
	retry    *time.Timer
	// logs is this window's ring buffer of what its stream did, shown by the
	// stream information dialog; it holds real state changes, not mock lines.
	logs []cellLog
	// Subtitle state: the local video it belongs to (subVideo), the parsed
	// track being shown (sub, from subPath), whether captions were turned off,
	// the candidates found beside the video, and the operator's delay and text
	// size. It survives stop/replay and a seek; taking another file or clearing
	// the cell drops it. subView is the overlay's last published value and
	// subSig the signal that repaints it.
	subVideo string
	sub      *subtitle.Track
	// subBitmap is set when an embedded image-based subtitle track is active;
	// subBitmapImg is the MyGo bitmap shown by the overlay, for the image in
	// subBitmapSrc, and subImgSig publishes it to the bitmap overlay element.
	subBitmap    *bitmapTrackState
	subBitmapSrc *image.RGBA
	subBitmapImg *ui.Bitmap
	subImgSig    *ui.Signal[ui.ImageSource]
	subPath      string
	subOff       bool
	subCands     []subtitle.Candidate
	// subEmbeddedFor is the video whose embedded subtitle tracks have been
	// extracted (or are being extracted); subEmbeddedLoading guards against
	// launching the extraction twice.
	subEmbeddedFor     string
	subEmbeddedLoading bool
	subDelay           time.Duration
	subSize            int
	subView            subView
	subSig             *ui.Signal[subView]
	// viewW and viewH are the cell's laid-out size in DIPs, read after a frame
	// so the subtitle overlay can sit at the foot of the picture inside its
	// letterbox.
	viewW, viewH float32
}

// playerState is the wall: a 1..64 split grid, one independent pull per cell, and
// a global audio switch that owns every audio chain. audioOn false means no audio
// decoder, resampler or output handle exists anywhere.
type playerState struct {
	split   int
	cells   [64]playerCell
	active  int
	audioOn bool
	// audioFocus is the one cell that may sound; -1 means the wall is silent.
	// Selecting a cell moves the focus to it, and the per-cell speaker mutes it.
	audioFocus int
	// volume is the saved default level in percent for windows that have not
	// been given their own level yet; each cell keeps its own after that.
	volume int
	// cellMenuFor is the wall cell whose right-click menu is open.
	cellMenuFor int
	// cellMenuX and cellMenuY are where the press happened inside that cell, so
	// the menu opens at the pointer rather than at the cell's corner.
	cellMenuX, cellMenuY float32
}

// sourceDrag is the value a play list row drags onto a wall cell.
type sourceDrag string

// libraryState is the media panel: the selected group, the rows it shows, the
// search box, the two view modes and the dialogs the operator can open from it.
// The data itself lives in sqlite; these fields are only what the view needs.
type libraryState struct {
	lib   Library
	mode  string // panes | tree
	width float32

	groups  []data.MediaGroup
	sources []data.MediaSource
	// picked holds the selected row when the visible list does not contain it —
	// another group in tree mode, or a row the search box filtered out. It keeps
	// 编辑/删除 live without querying the library on every frame.
	picked *data.MediaSource
	// members holds every group's sources while the tree view shows, so one
	// pass never queries the database.
	members map[string][]data.MediaSource
	counts  map[string]int64
	open    map[string]bool
	groupID string
	// selected is the chosen source, shown in the bottom action bar.
	selected string
	// rowSrc, rowCell and rowAt keep the last row click that may be half of a
	// double click: that pair plays into the window selected when the click came
	// down, not into the window the click switched the wall to.
	rowSrc  string
	rowCell int
	rowAt   time.Time
	keyword string
	// err is the last failure the panel could not undo, shown in place.
	err string
	// searchAt is when the debounced search runs; the view schedules a frame and
	// reloads at the start of a later pass, never while the rows are built.
	searchAt time.Time

	// menuFor anchors the row's context menu, which is opened by a right click.
	menuFor string

	// ---- import dialog ----
	importOpen bool
	// importFilesOnly shows the file half of the dialog alone, for 打开多个文件;
	// the network-stream entry hides it.
	importFilesOnly bool
	importFiles     []string
	importText      string
	importGroup     string
	importTarget    int // cell the dialog was opened for, -1 = none
	importErr       string

	// ---- management dialog ----
	manageOpen     bool
	manageGroup    string // "" = 全部视频源
	manageKeyword  string
	managePage     int
	manageSize     int
	manageSplit    float32
	manageRows     []data.MediaSource
	manageTotal    int64
	manageMember   map[string]bool
	manageRenaming string
	manageRename   string
	manageSearchAt time.Time
	// manageTransferID is the row whose 复制/移动 dialog is open; empty closes it,
	// manageTransferCopy tells the two verbs apart, and manageTransferGroup is
	// the target picked in the dialog's select.
	manageTransferID    string
	manageTransferCopy  bool
	manageTransferGroup string

	// ---- group editor ----
	groupOpen bool
	// groupOnPeer paints the group editor inside 分组管理's own window, for the
	// same reason as editorOnPeer: the manager is a separate top-level window.
	groupOnPeer   bool
	groupEditing  string // "" = 新建
	groupName     string
	groupSaveWall bool
	groupErr      string

	// ---- source editor ----
	editorOpen bool
	// editorOnPeer paints the editor inside 分组管理's own window: opened from
	// there it must sit over the manager, not under it on the main window.
	editorOnPeer bool
	editorID     string
	editorName   string
	editorURL    string
	editorLocal  string // original local path, so a stream edit can be called out
	editorGroup  string // group ID, "" = 不分组
	editorErr    string

	// ---- delete confirmation ----
	confirmOpen bool
	// confirmOnPeer paints the confirmation inside 分组管理's own window when the
	// delete came from there.
	confirmOnPeer bool
	confirmKind   string // source | group | layout
	confirmID     string
	confirmName   string
}
