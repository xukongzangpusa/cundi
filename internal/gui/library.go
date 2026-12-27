// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"strings"
	"time"


	"github.com/xukongzangpusa/cundi/internal/data"
	"github.com/xukongzangpusa/cundi/pkg/pull"
)

// The library is the player's whole catalogue: sources, groups and the slots a
// custom group keeps. The panel shows one group at a time, either as a group
// list over a source list (panes) or as one expandable tree; the queue tab shows
// what the wall is doing right now. Every mutation goes straight to sqlite, so a
// restart restores the catalogue instead of a mock.

var managePageSizes = []int{15, 20, 30, 50}

// pageSizeOption keeps an advertised page size; any other configured value
// falls back to the first, because the management dialog only offers these four.
func pageSizeOption(v int) int {
	for _, n := range managePageSizes {
		if n == v {
			return n
		}
	}
	return managePageSizes[0]
}

// sourceAddress is where a source plays from: the stream URL, or the local file
// when it has no URL.
func sourceAddress(s data.MediaSource) string {
	if s.URL != "" {
		return s.URL
	}
	return s.LocalPath
}

// sourceKind is the stored classification of an address, kept next to the URL so
// the list can show a protocol without re-parsing it.
func sourceKind(addr string) string {
	switch pull.Detect(addr) {
	case pull.ProtoFLV:
		return "http_flv"
	case pull.ProtoWSFLV:
		return "ws_flv"
	case pull.ProtoHLS:
		return "hls"
	case pull.ProtoRTMP:
		return "rtmp"
	case pull.ProtoRTSP:
		return "rtsp"
	case pull.ProtoWebRTC:
		return "webrtc"
	case pull.ProtoGB28181:
		return "gb28181"
	default:
		return "unknown"
	}
}

// isLocalAddress treats an address without a scheme as a file path, which is how
// a local source and a stream source stay apart when the editor saves.
func isLocalAddress(addr string) bool {
	if addr == "" || pull.Detect(addr) != "" {
		return false
	}
	// More than a drive letter before the colon means a scheme, even a malformed
	// one like rtmp:/host: that is a stream address, not a path on disk.
	return strings.IndexByte(addr, ':') <= 1
}

// sourceMatches is the panel's case-insensitive name-or-address search.
func sourceMatches(s data.MediaSource, keyword string) bool {
	k := strings.ToLower(strings.TrimSpace(keyword))
	if k == "" {
		return true
	}
	return strings.Contains(strings.ToLower(s.Name), k) ||
		strings.Contains(strings.ToLower(s.URL), k) ||
		strings.Contains(strings.ToLower(s.LocalPath), k)
}

// filterSources applies the panel's keyword to rows it already holds, so the
// tree can filter in memory instead of querying once per group.
func filterSources(list []data.MediaSource, keyword string) []data.MediaSource {
	if strings.TrimSpace(keyword) == "" {
		return list
	}
	out := make([]data.MediaSource, 0, len(list))
	for _, s := range list {
		if sourceMatches(s, keyword) {
			out = append(out, s)
		}
	}
	return out
}

// groupMembers fills the tree's per-group rows. Named groups come back in two
// queries no matter how many there are; the two system groups read through the
// source query, which already owns the recent limit and the keyword.
func (a *App) groupMembers(groups []data.MediaGroup, keyword string) map[string][]data.MediaSource {
	members := make(map[string][]data.MediaSource, len(groups))
	st := &a.lib
	if st.lib == nil {
		return members
	}
	ids := make([]string, 0, len(groups))
	for _, g := range groups {
		if !g.System {
			ids = append(ids, g.ID)
		}
	}
	raw, err := st.lib.GroupMembers(context.Background(), ids)
	if err != nil && len(ids) > 0 {
		st.err = message(err)
	}
	for _, g := range groups {
		if g.System {
			members[g.ID] = a.groupSources(g.ID, keyword)
			continue
		}
		members[g.ID] = filterSources(raw[g.ID], keyword)
	}
	return members
}

// ---- state loading ----

// reloadLibrary refreshes groups, badges and the visible rows. The queries are
// tiny local sqlite reads, so doing them on the main thread keeps the panel
// consistent within one pass; nothing here touches the network or a decoder.
func (a *App) reloadLibrary() {
	st := &a.lib
	if st.lib == nil {
		return
	}
	defer a.touchLib()
	// The visible list is about to be rebuilt; a pick kept from the old rows may
	// name a source that was just edited or deleted.
	st.picked = nil
	ctx := context.Background()
	groups, err := st.lib.ListGroups(ctx)
	if err != nil {
		st.err = message(err)
		return
	}
	st.groups = groups
	st.err = ""

	counts := make(map[string]int64, len(groups)+2)
	if n, err := st.lib.CountSources(ctx, data.SourceQuery{}); err == nil {
		counts[data.GroupAllID] = n
	}
	if n, err := st.lib.CountSources(ctx, data.SourceQuery{RecentLimit: 1}); err == nil {
		counts[data.GroupRecentID] = n
	}
	// Every named group's badge from one grouped count instead of one query each.
	if perGroup, err := st.lib.GroupCounts(ctx); err == nil {
		for id, n := range perGroup {
			counts[id] = n
		}
	}
	st.counts = counts

	if st.mode == "tree" {
		st.members = a.groupMembers(groups, st.keyword)
		// The tree read the selected group already, so one refresh stays at
		// three queries however many groups the library holds.
		if list, ok := st.members[st.groupID]; ok {
			st.sources = list
			return
		}
	}
	st.sources = a.groupSources(st.groupID, st.keyword)
}

// groupSources returns one group's sources in its own order. A custom group
// keeps the slot order the operator arranged, holes skipped; all and recent are
// computed by the DAO, with recent sorted by the moment each source last played.
func (a *App) groupSources(groupID, keyword string) []data.MediaSource {
	if a.lib.lib == nil {
		return nil
	}
	ctx := context.Background()
	switch groupID {
	case data.GroupAllID:
		list, err := a.lib.lib.ListSources(ctx, data.SourceQuery{Keyword: keyword})
		if err != nil {
			a.lib.err = message(err)
			return nil
		}
		return list
	case data.GroupRecentID:
		list, err := a.lib.lib.ListSources(ctx, data.SourceQuery{Keyword: keyword, RecentLimit: 200})
		if err != nil {
			a.lib.err = message(err)
			return nil
		}
		return list
	case "":
		return nil
	default:
		members, err := a.lib.lib.GroupMembers(ctx, []string{groupID})
		if err != nil {
			a.lib.err = message(err)
			return nil
		}
		return filterSources(members[groupID], keyword)
	}
}

// loadMembers refreshes the tree's per-group rows without touching the rest.
func (a *App) loadMembers() {
	st := &a.lib
	if st.lib == nil {
		return
	}
	st.members = a.groupMembers(st.groups, st.keyword)
}

// selectSourceCell brings the window that shows a row forward: the row click
// selects the picture and moves the sound to it, so the play list and the wall
// always agree on which window is active. A window already selected keeps the
// selection even when another one shows the same source.
func (a *App) selectSourceCell(id string) {
	if id == "" {
		return
	}
	// The row click raises the wall's mark on every window playing it; the mark
	// fades after listedMarkHold instead of staying pinned to the pictures.
	a.listedUntil = time.Now().Add(listedMarkHold)
	st := &a.playerPage
	if st.active >= 0 && st.active < st.split && st.cells[st.active].sourceID == id {
		a.selectPlayerCell(st.active)
		return
	}
	for i := 0; i < st.split; i++ {
		if st.cells[i].sourceID == id {
			a.selectPlayerCell(i)
			return
		}
	}
}

// rowTarget is the window a double-clicked row plays into: the one that was
// selected when the row's first click went down. That click already switched
// the wall to the window showing the row, so the current selection is the wrong
// target — the operator chose a window first and expects that one to start.
func (a *App) rowTarget(id string) int {
	st := &a.lib
	cell := st.rowCell
	if st.rowSrc == id && cell >= 0 && cell < a.playerPage.split &&
		time.Since(st.rowAt) < 2*time.Second {
		st.rowSrc, st.rowCell, st.rowAt = "", 0, time.Time{}
		return cell
	}
	return a.playerPage.active
}

// markLibrarySource makes a window's source the visible selection: the tree
// opens one group that holds it, or the panes switch to 全部 when the shown
// group does not. The list is never scrolled from here: a picture click must not
// drag the rows the operator is reading.
func (a *App) markLibrarySource(id string) {
	st := &a.lib
	if id == "" {
		a.setLibSelected("")
		return
	}
	a.setLibSelected(id)
	if st.mode == "tree" {
		if st.members == nil {
			a.loadMembers()
		}
		if st.open == nil {
			st.open = map[string]bool{}
		}
		a.revealTreeRow(id)
	} else if !containsSource(st.sources, id) && st.groupID != data.GroupAllID {
		// The window may play a row of another group; 全部 always holds it, so
		// the panel shows a highlighted row instead of an invisible selection.
		st.groupID = data.GroupAllID
		st.sources = a.groupSources(data.GroupAllID, st.keyword)
		a.refreshMenu()
	}
	a.touchLib()
}

// revealTreeRow makes one tree group show the picked row: a group already open
// and holding it settles it, otherwise 全部 or the first named group with it is
// opened. 最近打开 is never opened just to show a pick — expanding it on every
// window click pushed the rows the operator was reading down the list.
func (a *App) revealTreeRow(id string) {
	st := &a.lib
	if st.members == nil {
		return
	}
	for _, g := range st.groups {
		if st.open[g.ID] && containsSource(st.members[g.ID], id) {
			return
		}
	}
	for _, g := range st.groups {
		if g.ID == data.GroupRecentID {
			continue
		}
		if containsSource(st.members[g.ID], id) {
			st.open[g.ID] = true
			if a.treeOpen != nil {
				a.treeOpen.Add("g:" + g.ID)
			}
			return
		}
	}
}

// containsSource reports whether a loaded row list already holds one source.
func containsSource(list []data.MediaSource, id string) bool {
	for _, s := range list {
		if s.ID == id {
			return true
		}
	}
	return false
}

func (a *App) groupByID(id string) *data.MediaGroup {
	for i := range a.lib.groups {
		if a.lib.groups[i].ID == id {
			return &a.lib.groups[i]
		}
	}
	return nil
}

// customGroups are the groups the operator can rename, delete or move into.
func (a *App) customGroups() []data.MediaGroup {
	out := make([]data.MediaGroup, 0, len(a.lib.groups))
	for _, g := range a.lib.groups {
		if !g.System {
			out = append(out, g)
		}
	}
	return out
}

// showLibraryGroup switches the panel's shown group without touching the wall:
// one click browses a group, only a double click loads it (see selectLibraryGroup).
func (a *App) showLibraryGroup(id string) {
	st := &a.lib
	if st.groupID == id {
		return
	}
	st.groupID = id
	a.setLibSelected("")
	st.sources = a.groupSources(id, st.keyword)
	a.refreshMenu()
	a.touchLib()
}

// selectLibraryGroup shows a group and loads its windows onto the wall. The
// carousel, event jumps and a group's double click use this; a plain click only
// browses.
func (a *App) selectLibraryGroup(id string) {
	if a.lib.groupID == id {
		return
	}
	a.showLibraryGroup(id)
	a.loadGroupToWall(id)
}

// noteLibrarySearch debounces the box by a quarter second; the timer runs the
// query on the main thread, never while a row loop is building the list.
func (a *App) noteLibrarySearch() {
	a.after("search:lib", 250*time.Millisecond, func() {
		a.reloadLibrary()
	})
}

func (a *App) selectedSource() *data.MediaSource {
	st := &a.lib
	if st.selected == "" {
		return nil
	}
	for i := range st.sources {
		if st.sources[i].ID == st.selected {
			return &st.sources[i]
		}
	}
	// The pick can sit outside the list on screen: another group while the tree
	// shows, or a row the search box filtered out. Look it up in the library and
	// remember it so 编辑/删除 stay live whenever a row is selected.
	if st.picked != nil && st.picked.ID == st.selected {
		return st.picked
	}
	if st.lib == nil {
		return nil
	}
	src, err := st.lib.GetSource(context.Background(), st.selected)
	if err != nil {
		st.picked = nil
		return nil
	}
	st.picked = &src
	return st.picked
}

// ---- wall binding ----

// loadGroupToWall fills the visible windows from a group. Custom groups follow
// their stored slots; 全部 and 最近打开 fill in list order, because they have no
// arrangement of their own. Every unseen window is stopped, so changing groups
// never leaves old decoders running.
func (a *App) loadGroupToWall(groupID string) {
	if a.lib.lib == nil {
		return
	}
	st := &a.playerPage
	ids := make([]string, st.split)
	switch groupID {
	case data.GroupAllID, data.GroupRecentID:
		list := a.groupSources(groupID, "")
		for i := 0; i < st.split && i < len(list); i++ {
			ids[i] = list[i].ID
		}
	default:
		slots, err := a.lib.lib.GroupSlots(context.Background(), groupID)
		if err != nil {
			a.toast(message(err))
			return
		}
		copy(ids, slots)
	}
	// Open with no focus sounding, then give it to the selected window after the
	// grid is built, so a replaced cell cannot inherit the old focus.
	st.audioFocus = -1
	ctx := context.Background()
	for i := 0; i < st.split; i++ {
		if ids[i] != "" {
			if src, err := a.lib.lib.GetSource(ctx, ids[i]); err == nil {
				a.bindCellSource(i, src)
				continue
			}
		}
		a.stopPlayerCell(i)
		cell := &st.cells[i]
		cell.addr, cell.proto = "", ""
		cell.sourceID, cell.sourceName, cell.sourceAddr = "", "", ""
	}
	focus := -1
	if st.cells[st.active].sourceID != "" {
		focus = st.active
	} else {
		for i := 0; i < st.split; i++ {
			if st.cells[i].sourceID != "" {
				focus = i
				break
			}
		}
	}
	st.audioFocus = focus
	a.playerFocusAudio()
	a.touchWall()
	a.touchPlayer()
	a.touchTransport()
	a.touchLib()
}

// assignSourceToCell puts a source on a wall slot. A source already playing
// elsewhere swaps with the slot's occupant instead of being copied, so the wall
// never shows the same address twice, which is what the prototype's drag says.
func (a *App) assignSourceToCell(id string, cellIdx int) {
	st := &a.playerPage
	if a.lib.lib == nil || id == "" || cellIdx < 0 || cellIdx >= st.split {
		return
	}
	src, err := a.lib.lib.GetSource(context.Background(), id)
	if err != nil {
		a.toast(T("err.sourceUnavailable") + message(err))
		return
	}
	if st.cells[cellIdx].sourceID == id {
		a.playPlayerCell(cellIdx)
		return
	}
	old := -1
	for i := range st.cells {
		if st.cells[i].sourceID == id {
			old = i
			break
		}
	}
	occupantID := st.cells[cellIdx].sourceID
	occupantAddr := st.cells[cellIdx].addr
	occupantName := st.cells[cellIdx].sourceName
	occupantSourceAddr := st.cells[cellIdx].sourceAddr

	a.bindCellSource(cellIdx, src)

	if old >= 0 && old != cellIdx {
		if occupantID != "" {
			st.cells[old].sourceID = occupantID
			st.cells[old].sourceName = occupantName
			st.cells[old].addr = occupantAddr
			st.cells[old].sourceAddr = occupantSourceAddr
			st.cells[old].proto = pull.Detect(occupantAddr)
			a.playPlayerCell(old)
		} else {
			a.unbindCellSource(old)
		}
	}
	a.persistWallSlots()
	a.afterLibraryChange()
}

// playSourceInCell plays a row in the selected window — or the one the caller
// names — then selects that window and gives it the sound. A window holding a
// different source stops it first; another window showing the same source keeps
// playing, so the operator can watch two places of one film at once.
func (a *App) playSourceInCell(id string, target int) {
	st := &a.playerPage
	if a.lib.lib == nil || id == "" {
		return
	}
	if target < 0 || target >= st.split {
		target = a.rowTarget(id)
	}
	if target < 0 || target >= st.split {
		return
	}
	// A double click also makes the wall answer with the transient mark, so the
	// operator sees which window took the source before it fades.
	a.listedUntil = time.Now().Add(listedMarkHold)
	cell := &st.cells[target]
	// Already playing or opening here: do not restart the stream, just bring
	// the selection and the sound forward.
	if cell.sourceID == id && (cell.state == cellLoading ||
		(cell.state == cellPlaying && cell.video != nil && cell.video.Playing())) {
		a.selectPlayerCell(target)
		return
	}
	src, err := a.lib.lib.GetSource(context.Background(), id)
	if err != nil {
		a.toast(T("err.sourceUnavailable") + message(err))
		return
	}
	a.bindCellSource(target, src)
	cell = &st.cells[target]
	if cell.sourceID != id {
		return
	}
	if cell.state != cellPlaying && cell.state != cellLoading {
		a.playPlayerCell(target)
	}
	a.persistWallSlots()
	a.afterLibraryChange()
	a.selectPlayerCell(target)
}

// startCellSource binds a row and starts it even with 自动播放视频 off: those two
// actions always play what they bring. A bind that already opened the stream
// (the preference is on) is left alone.
func (a *App) startCellSource(i int, src data.MediaSource) {
	a.bindCellSource(i, src)
	if cell := &a.playerPage.cells[i]; cell.state != cellLoading && cell.state != cellPlaying {
		a.playPlayerCell(i)
	}
}

// bindCellSource points a cell at a library row and starts it when 自动播放视频
// is on.
func (a *App) bindCellSource(i int, src data.MediaSource) {
	if !a.autoPlay {
		// Stop first so the old stream cannot write its place under the new file,
		// then bind and wait for a click.
		a.stopPlayerCell(i)
	}
	cell := &a.playerPage.cells[i]
	addr := sourceAddress(src)
	cell.sourceID, cell.sourceName, cell.sourceAddr = src.ID, src.Name, addr
	cell.addr = addr
	cell.proto = pull.Detect(addr)
	// A file is a file before it plays: the transport and the play button read
	// this to decide between a seekable film and a live stream.
	cell.local = cell.proto == "" && isVideoFile(addr)
	// The snapshot belongs to the stream that just stopped; a new source must
	// not inherit its picture.
	cell.snap = nil
	// A new row starts with its own captions, not the previous source's.
	a.resetCellSubtitle(cell)
	if a.subtitleOpen && a.subtitleCell == i {
		a.closeSubtitleDialog()
	}
	if a.autoPlay {
		a.playPlayerCell(i)
	}
}

// unbindCellSource releases a cell and forgets the row it showed.
func (a *App) unbindCellSource(i int) {
	a.stopPlayerCell(i)
	cell := &a.playerPage.cells[i]
	cell.sourceID, cell.sourceName, cell.sourceAddr = "", "", ""
	cell.addr = ""
	cell.local = false
	cell.snap = nil
	a.resetCellSubtitle(cell)
	if a.subtitleOpen && a.subtitleCell == i {
		a.closeSubtitleDialog()
	}
}

// releaseSourceFromWall unbinds the cells showing a source that just left the
// wall's custom group (deleted, moved away or unchecked), so the next
// persistWallSlots cannot write the gone membership back into the group.
func (a *App) releaseSourceFromWall(sourceID, groupID string) {
	if sourceID == "" || a.lib.groupID != groupID {
		return
	}
	if g := a.groupByID(groupID); g == nil || g.System {
		return
	}
	for i := 0; i < a.playerPage.split; i++ {
		if a.playerPage.cells[i].sourceID == sourceID {
			a.unbindCellSource(i)
		}
	}
}

// persistWallSlots writes the wall's bindings into the selected custom group.
// all and recent are dynamic views, so they have no slots to write.
func (a *App) persistWallSlots() {
	if a.lib.lib == nil {
		return
	}
	g := a.groupByID(a.lib.groupID)
	if g == nil || g.System {
		return
	}
	// Only the visible grid is the group's layout: a slot outside the current
	// split keeps its address so growing the grid reopens it, but its old
	// source binding is dormant and must not be written back as a member.
	slots := make([]string, a.playerPage.split)
	for i := range slots {
		slots[i] = a.playerPage.cells[i].sourceID
	}
	for len(slots) > 0 && slots[len(slots)-1] == "" {
		slots = slots[:len(slots)-1]
	}
	if err := a.lib.lib.ReplaceSlots(context.Background(), g.ID, slots); err != nil {
		a.toast(T("err.saveGroupLayout") + message(err))
	}
}

// touchPlayed records a real play for the recent group.
func (a *App) touchPlayed(id string) {
	if a.lib.lib == nil || id == "" {
		return
	}
	if err := a.lib.lib.TouchPlayed(context.Background(), id, time.Now()); err != nil {
		return
	}
	a.reloadLibrary()
	if a.lib.manageOpen {
		a.reloadManage()
	}
}

// afterLibraryChange refreshes whatever the panel shows after a write.
func (a *App) afterLibraryChange() {
	a.reloadLibrary()
	if a.lib.manageOpen {
		a.reloadManage()
	}
	a.refreshMenu()
	a.touchWall()
	a.touchPlayer()
	a.touchTransport()
}

// setLibSelected records the selected source row on the model and on the signal
// the rows bind to, so the highlight moves without rebuilding the list.
func (a *App) setLibSelected(id string) {
	a.lib.selected = id
	if a.libSel != nil {
		a.libSel.Set(id)
	}
}
