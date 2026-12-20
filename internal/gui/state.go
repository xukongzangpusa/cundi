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
	"log/slog"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/audio"
	"github.com/xukongzangpusa/cundi/internal/conf"
	"github.com/xukongzangpusa/cundi/internal/data"
	"github.com/xukongzangpusa/cundi/internal/player"
	"github.com/xukongzangpusa/cundi/internal/pull"
	"github.com/xukongzangpusa/cundi/internal/record"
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
	// remember keeps the stored view: while it is set, a start restores the
	// appearance, size and panel layout the operator left, and 外观 carries the
	// switch. defaultUI is the configured first-run view, which both that switch
	// and 回到默认 restore.
	remember  bool
	defaultUI conf.PlayerUI
	// themeManual records an explicit choice, so a following-system preference is
	// not overwritten by the OS appearance mid-session.
	themeManual bool
	// buttonsDark tracks the theme last given to the system window buttons of the
	// hidden title bar, so the view repaints them only when the mode changes;
	// buttonsSet records that the platform was told at least once.
	buttonsDark bool
	buttonsSet  bool
	// onTop is 总在最前端: the window stays above other windows. playerOrigin is
	// where the picture area starts.
	onTop        bool
	playerOrigin [2]float32
	// playerAreaW is the picture area's width, read after the frame laid it out.
	playerAreaW float32

	toastText  string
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
	// cells' entrance slide, and gridEnter marks the frame that restarts it.
	gridSplitSeen int
	gridEnter     bool
	// flashCell highlights the window an event jumped to; flashUntil ends it.
	flashCell  int
	flashUntil time.Time
	// listedUntil ends the play list's mark on the windows a row click just
	// selected. Zero means no row click is showing.
	listedUntil time.Time
	// chromeAlpha is the overlay's opacity for this frame, shared by the floating
	// transport and the picked window's outline: the outline is up exactly while
	// the bar is, so the wall always names its selection when the controls are
	// on screen and clears it at the same speed.
	chromeAlpha float32
	// transportWidth is the width of the floating transport this frame, so its
	// narrow layout knows what has to make room for the seek bar.
	transportWidth float32
	// The volume HUD replaces a sentence toast for Up/Down: which window, its
	// level bar and the percentage, shown briefly above the transport.
	volHUDAt    time.Time
	volHUDCell  int
	volHUDLevel int
	// chromeShownAt wakes the transport for a moment after a key seek, so the
	// arrow keys show where the film went.
	chromeShownAt time.Time
	// wallPointerOn and wallPointerAt track the pointer over the picture area:
	// the transport comes up on entry, restarts its idle clock on every move,
	// and fades once the pointer leaves or rests for a while.
	wallPointerOn bool
	wallPointerX  float32
	wallPointerY  float32
	wallPointerAt time.Time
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
	// treeAnim* drive the play list's show/hide: the window width and the
	// panel width travel together, so the pictures keep their size.
	treeAnimOn    bool
	treeAnimFrom  int
	treeAnimTo    int
	treeAnimWall  int
	treeAnimAt    time.Time
	treeAnimWidth float32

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

	// menuOpen is the open menu bar drop-down (-1 for none). The menus are drawn
	// by the view, so they follow the appearance and need no native menu handle.
	menuOpen int
	// subMenuFor and subMenuOpen are the drop-down's nested list: the row whose
	// children are showing, and the popover's open flag.
	subMenuFor  string
	subMenuOpen bool
	// seekStepOpen edits a custom 快进/快退步长; seekStepInput is the field's text
	// and seekStepErr what the last invalid value said.
	seekStepOpen  bool
	seekStepInput string
	seekStepErr   string
	// splitOpen is the toolbar's split picker drop-down, drawn like the menus.
	splitOpen bool
	// toolbarVisible and treeVisible are the 视图 menu's two checked panels.
	toolbarVisible bool
	treeVisible    bool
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
	// carouselIntervalOpen edits a custom rotation pause: carouselIntervalInput
	// is the field's text and carouselIntervalErr what the last invalid value said.
	carouselIntervalOpen  bool
	carouselIntervalInput string
	carouselIntervalErr   string

	// rev is the revision signal every window's root Dynamic follows; bump
	// advances it and rebuilds the tree.
	rev *ui.Signal[int]
	// tickScheduled is kept for older call sites; the view no longer ticks.
	tickScheduled bool
	// mainCtx is the main window's context, captured as its view is made.
	// invalidate uses it to poll for the pointer's release while a rebuild is
	// deferred, and tests get their timers from the same place.
	mainCtx *ui.Context
	// pendingInv marks a rebuild asked for while a pointer button was held
	// down; flushArmed marks the poll timer that runs it once the button is up.
	// Rebuilding mid-press replaces the element under the pointer, so the
	// release lands on a different node and the click never completes.
	pendingInv bool
	flushArmed bool
	// pointerHeldFn overrides the OS pointer-button check in tests.
	pointerHeldFn func() bool
	// rowClickKey and rowClickAt remember the last list row released, so a
	// second release on the same row counts as a double click even if the
	// first click rebuilt the view and replaced the row's node.
	rowClickKey string
	rowClickAt  time.Time
	// syncing guards syncBinds against re-entry from effects it wakes;
	// syncAgain marks one more pass once the current one ends.
	syncing   bool
	syncAgain bool
	// volSigs holds each window's volume signal, so the level slider redraws
	// while dragging without rebuilding the tree.
	volSigs map[*playerCell]*ui.Signal[int]
	// seekSig ticks whenever the seek bar's hover or drag state changes, so
	// the bar repaints in place while the pointer holds it.
	seekSig *ui.Signal[int]
	// invSoon marks a rebuild already queued for the end of the current event.
	invSoon bool
	// clockSig is the wall clock text, ticked by a timer so the clock does not
	// need a redraw of the whole tree every second.
	clockSig   *ui.Signal[string]
	clockArmed bool
	// posArmed marks the local-position save timer as running.
	posArmed bool
	// watchArmed marks the playback watchdog timer as running.
	watchArmed bool
	// watchTicks counts watchdog passes; every other pass refreshes the chrome.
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
	// wakeAt is the earliest pending wakeAfter deadline, so the view keeps at
	// most one wake timer.
	wakeAt time.Time
	// cellHover tracks which wall cells the pointer is over; the hover actions
	// and the hover wash follow it.
	cellHover    [64]bool
	cellDropOver int
	// lastClickCell and lastClickAt remember the last primary release on a
	// cell, so a second click on it within doubleClickSpan counts as a double
	// click even when a rebuilt tree gave the cell a new node id.
	lastClickCell int
	lastClickAt   time.Time
	// focusTopHover and focusBottomHover are the focus layer's edge bands.
	focusTopHover    bool
	focusBottomHover bool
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
	// cellMenu is the wall cell's right-click menu, anchored on that cell.
	cellMenuFor  int
	cellMenuOpen bool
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
	menuFor  string
	menuOpen bool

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
