// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The event ring collects what the wall did: a stream fell offline, a reconnect
// started, a protocol was refused. It keeps the newest 80 entries in memory and
// a click jumps to the window an entry came from. The list lives in 流信息's
// 事件 tab, beside the per-window detail it belongs with. The toast pill reports
// the operator's own actions; the redundant status line it used to feed is gone.

const (
	eventLimit   = 80
	cellLogLimit = 40
)

// eventLevel paints an event's dot and its log line.
type eventLevel int

const (
	eventInfo eventLevel = iota
	eventWarn
	eventError
)

// wallEvent is one thing that happened to a window. GroupID is where the wall
// was at the time, so a click can switch back to that group first. Clock is the
// wall clock rendered once when the event is recorded: the panel repaints 25
// times a second and formatting 80 timestamps per frame was pure waste.
type wallEvent struct {
	Clock   string
	Level   eventLevel
	Text    string
	Cell    int
	GroupID string
}

// cellLog is one line of a window's stream log. Its clock is when this desktop
// saw the change; nothing is imported from the remote node. It is formatted on
// the way in for the same reason as wallEvent.Clock.
type cellLog struct {
	Clock string
	Level eventLevel
	Text  string
}

// streamInfoState is the 流信息 window: which tab shows (窗口's chosen cell, or
// 事件), whether the window detail refreshes every second, and when it last did.
type streamInfoState struct {
	open    bool
	cell    int
	tab     int
	auto    bool
	updated time.Time
}

// The two tabs of 流信息. 窗口 is the per-cell inspector; 事件 is the wall-wide
// feed that used to be a window of its own.
const (
	infoTabWindow = iota
	infoTabEvents
)

// addEvent records an event, oldest first, and appends it to the window's log.
// The panel renders the slice backwards, so recording one never copies the list;
// once full the oldest is shifted off with a copy instead of a forward reslice,
// which would shrink cap and force a reallocation on the next append.
func (a *App) addEvent(level eventLevel, cell int, text string) {
	now := time.Now()
	e := wallEvent{Clock: now.Format("15:04:05"), Level: level, Text: text, Cell: cell}
	if a.lib.lib != nil {
		e.GroupID = a.lib.groupID
	}
	if len(a.events) == eventLimit {
		copy(a.events, a.events[1:])
		a.events = a.events[:eventLimit-1]
	}
	a.events = append(a.events, e)
	if cell >= 0 {
		a.cellLog(cell, level, text)
	}
}

// cellLog appends to one window's ring, dropping the oldest line past the cap.
func (a *App) cellLog(cell int, level eventLevel, text string) {
	if cell < 0 || cell >= len(a.playerPage.cells) {
		return
	}
	logs := append(a.playerPage.cells[cell].logs,
		cellLog{Clock: time.Now().Format("15:04:05"), Level: level, Text: text})
	if len(logs) > cellLogLimit {
		logs = logs[len(logs)-cellLogLimit:]
	}
	a.playerPage.cells[cell].logs = logs
}

// clearEvents empties the panel and reports it in the toast pill.
func (a *App) clearEvents() {
	a.events = nil
	a.toast(T("msg.eventsCleared"))
	a.invalidate()
}

// stateLabel is the prototype's state vocabulary, aligned with the real machine:
// a reconnecting window never reads as idle.
func stateLabel(s cellState) string {
	switch s {
	case cellLoading:
		return T("state.pulling")
	case cellPlaying:
		return T("state.playing")
	case cellReconnecting:
		return T("state.reconnecting")
	case cellError:
		return T("state.error")
	default:
		return T("state.stopped")
	}
}

// cellName is what the panels call a window: its source name, or its number.
func (a *App) cellName(i int) string {
	if i >= 0 && i < len(a.playerPage.cells) && a.playerPage.cells[i].sourceName != "" {
		return a.playerPage.cells[i].sourceName
	}
	return T("frag.windowPrefix") + strconv.Itoa(i+1)
}

func (a *App) eventRow(e wallEvent) {
	p := colors()
	var ink style.Color
	switch e.Level {
	case eventError:
		ink = p.danger
	case eventWarn:
		ink = p.warning
	default:
		ink = p.success
	}
	ui.Row().Style(style.Width(style.Fill), style.Padding(3, 5), style.Gap(6), style.Radius(6), style.Align(style.Start), style.Cursor(style.CursorPointer)).Tooltip(e.Text).
		OnClick(func() { a.jumpToEvent(e) }).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.placeholder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(e.Clock).Style(style.FontSize(11), style.TextColor(p.placeholder))
		// TODO(mygo 1.0): .Background(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(6), style.Height(6), style.Radius(999), style.Background(ink), style.Padding(0))
		// Grow plus MinWidth(0) is what lets the text shrink below its natural
		// width and take a second line instead of being clipped by the panel.
		ui.Text(e.Text).Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.Grow(1), style.MinWidth(0))
	})
}

// jumpToEvent selects the window an event names, switching group first when the
// wall has moved on, and flashes it so the operator sees where it landed.
func (a *App) jumpToEvent(e wallEvent) {
	// The event may name a group that was deleted since; jumping into it would
	// load an empty wall, so only a group that still exists is switched to.
	if e.GroupID != "" && a.lib.lib != nil && e.GroupID != a.lib.groupID && a.groupByID(e.GroupID) != nil {
		a.selectLibraryGroup(e.GroupID)
	}
	if e.Cell < 0 || e.Cell >= a.playerPage.split {
		a.toast(T("err.windowNotInView"))
		return
	}
	a.selectPlayerCell(e.Cell)
	a.flashCell = e.Cell
	a.flashUntil = time.Now().Add(1500 * time.Millisecond)
	// The events live in 流信息, a peer window of the player. Clicking an entry
	// must not raise the player over the inspector the operator is reading.
	a.invalidate()
}

// eventText prefixes a window's name to an event line, e.g. 窗口 3 · 大堂：连接中断.
// The text arrives already rendered; formats go through S at the call site, so
// the wording stays in the table.
func (a *App) eventText(cell int, text string) string {
	return fmt.Sprintf(T("events.windowEvent"), cell+1, a.cellName(cell), text)
}
