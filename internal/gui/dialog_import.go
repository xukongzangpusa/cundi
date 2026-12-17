// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/crash"
	"github.com/xukongzangpusa/cundi/internal/data"
	"github.com/xukongzangpusa/cundi/internal/pull"
)

// The import dialog is the one place a batch of files and addresses becomes
// library rows. Local files reuse an existing row with the same path, URLs are
// deduplicated case-insensitively, and the summary always says what was added
// and what was skipped instead of silently dropping input.

// importVideoExts are the containers the picker offers.
var importVideoExts = []string{
	"mp4", "mkv", "mov", "avi", "webm", "m4v", "wmv", "flv", "ts", "mpg",
	"mpeg", "3gp", "rmvb", "rm", "asf", "vob", "m2ts", "mts", "ogv", "divx",
	"f4v", "3g2", "m2v", "mxf", "wtv", "pcap", "pcapng", "cap", "rtp",
}

// importVideoFilter is the file picker's filter, named in the language the
// dialog opens in rather than the one the process started in.
func importVideoFilter() mygo.FileFilter {
	return mygo.FileFilter{Name: T("dlg.videoFiles"), Extensions: importVideoExts}
}

// fileDropOptions accepts a file list from the OS.
func fileDropOptions() transfer.DropOptions {
	return transfer.DropOptions{
		Formats:    []transfer.Format{transfer.FileList, transfer.URIList},
		Operations: transfer.Copy,
	}
}

// openImport shows the network-stream dialog. target >= 0 is the window a
// right-click asked to fill; -1 is the menu/toolbar import.
func (a *App) openImport(target int) {
	a.openImportAt(target, false)
}

// openImportFiles shows the multi-file dialog: the file half of the import
// dialog on its own, with no URL box.
func (a *App) openImportFiles(target int) {
	a.openImportAt(target, true)
}

func (a *App) openImportAt(target int, filesOnly bool) {
	st := &a.lib
	st.importOpen = true
	st.importFilesOnly = filesOnly
	st.importFiles = nil
	st.importText = ""
	st.importGroup = ""
	st.importTarget = target
	st.importErr = ""
	a.invalidate()
}

func (a *App) closeImport() {
	st := &a.lib
	st.importOpen = false
	st.importErr = ""
	a.invalidate()
}

// pickImportFiles opens the system dialog off the main thread, because the file
// dialog blocks until the operator answers.
func (a *App) pickImportFiles(folder bool) {
	go func() {
		defer crash.Recover("gui.pickImportFiles")
		opts := mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  T("dlg.chooseVideoFiles"),
			Filters: []mygo.FileFilter{
				importVideoFilter(),
				{Name: T("dlg.allFiles"), Extensions: []string{"*"}},
			},
			Multiple: true,
		}
		if folder {
			opts.Title = T("dlg.chooseVideoFolder")
			opts.Directory = true
			opts.Multiple = false
		}
		paths, err := mygo.Dialog.Open(opts)
		if err != nil {
			a.post(func() { a.toast(T("err.fileDialog") + err.Error()) })
			return
		}
		if folder {
			var files []string
			for _, dir := range paths {
				files = append(files, collectVideoFiles(dir)...)
			}
			paths = files
		}
		a.post(func() {
			a.addImportPaths(paths)
			if len(paths) == 0 {
				a.toast(T("msg.noImportableVideos"))
			}
		})
	}()
}

// collectVideoFiles walks a folder for video files, stopping at 500 so a whole
// disk cannot be pulled into the dialog by accident.
func collectVideoFiles(dir string) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if isVideoFile(p) {
			out = append(out, p)
			if len(out) >= 500 {
				return fs.SkipAll
			}
		}
		return nil
	})
	return out
}

// openLocalFiles is 媒体 → 打开本地文件 (Ctrl+O): the shortest way from a file
// on disk to a picture. The first choice plays in the selected window and every
// choice joins the library, exactly like dropping them there.
func (a *App) openLocalFiles() {
	go func() {
		defer crash.Recover("gui.openLocalFiles")
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  T("import.openLocal"),
			Filters: []mygo.FileFilter{
				importVideoFilter(),
				{Name: T("dlg.allFiles"), Extensions: []string{"*"}},
			},
			Multiple: true,
		})
		if err != nil {
			a.post(func() { a.toast(T("err.fileDialog") + err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		a.post(func() { a.playLocalFiles(paths) })
	}()
}

// playLocalFiles puts the chosen files on the wall from the first window: one
// file per window, the rest join the library. With a library the drop path is
// reused, so the rows are deduplicated and saved like any other import.
func (a *App) playLocalFiles(paths []string) {
	if a.lib.lib != nil {
		a.dropFiles(paths, 0)
		return
	}
	for i := 0; i < a.playerPage.split && i < len(paths); i++ {
		a.playLocalPath(i, paths[i])
	}
	a.selectPlayerCell(0)
}

// playLocalPath plays one file in a window without a library to record it in.
func (a *App) playLocalPath(i int, raw string) {
	p := localFilePath(strings.TrimSpace(raw))
	if p == "" || !isVideoFile(p) {
		a.toast(T("err.notPlayable"))
		return
	}
	if i < 0 || i >= a.playerPage.split {
		i = 0
	}
	cell := &a.playerPage.cells[i]
	cell.addr = p
	// A new address invalidates the old picture: if this one fails to open, the
	// cell must not show the previous stream's snapshot.
	cell.snap = nil
	cell.sourceID, cell.sourceName, cell.sourceAddr = "", sourceNameFromPath(p), p
	cell.proto = ""
	a.selectPlayerCell(i)
	a.playPlayerCell(i)
}

// addImportPaths appends video files to the dialog's selection, ignoring a path
// it already holds.
func (a *App) addImportPaths(paths []string) {
	st := &a.lib
	seen := make(map[string]bool, len(st.importFiles))
	for _, p := range st.importFiles {
		seen[data.LocalPathKey(p)] = true
	}
	for _, raw := range paths {
		p := localFilePath(strings.TrimSpace(raw))
		key := data.LocalPathKey(p)
		if p == "" || !isVideoFile(p) || seen[key] {
			continue
		}
		seen[key] = true
		st.importFiles = append(st.importFiles, p)
	}
	a.invalidate()
}

func (a *App) removeImportPath(p string) {
	st := &a.lib
	out := st.importFiles[:0]
	for _, f := range st.importFiles {
		if f != p {
			out = append(out, f)
		}
	}
	st.importFiles = out
	a.invalidate()
}

// importView draws one of the two halves. The sheet hugs its content, so an
// empty file dialog is a short card instead of a fixed 500px window with a
// hollow middle.
func (a *App) importView(c *ui.Context) {
	st := &a.lib
	title, subtitle := T("import.title"), T("import.subtitle")
	if st.importFilesOnly {
		title, subtitle = T("import.filesTitle"), T("import.filesSubtitle")
	}
	dialogCard(c, a.closeImport, 520, func() {
		ui.Column(c).FillWidth().Children(func() {
			dialogHeader(c, title, subtitle, 520, a.closeImport)
			ui.Column(c).FillWidth().Padding(14, 16).Gap(12).Children(func() {
				if st.importFilesOnly {
					a.importDropZone(c)
					a.importFileList(c)
				} else {
					a.importStreamBox(c)
					a.importOptions(c)
				}
				if st.importErr != "" {
					ui.Text(c, st.importErr).FontSize(12).TextColor(colors(c).danger).Wrap()
				}
			})
			dialogFooter(c, func() {
				dialogButton(c, T("common.cancel"), a.closeImport)
				dialogPrimaryButton(c, T("import.importAndPlay"), a.applyImport)
			})
		})
	})
}

// importFileList shows the chosen files as rows — a paper glyph, the name and a
// remove button — under a running count. The list is capped in height so a batch
// of hundreds stays a dialog, not a page.
func (a *App) importFileList(c *ui.Context) {
	st := &a.lib
	t := c.Theme()
	if len(st.importFiles) == 0 {
		return
	}
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Textf(c, T("import.selectedFiles"), len(st.importFiles)).
			FontSize(11.5).TextColor(t.TextMuted)
		ui.Scroll(c).FillWidth().MaxHeight(176).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for _, p := range st.importFiles {
					p := p
					row := ui.Row(c).FillWidth().Height(30).Padding(0, 8).Radius(6).
						AlignItems(ui.Center).Gap(8)
					if row.Hovered() {
						row = row.Background(colors(c).surface2)
					}
					row.Children(func() {
						icon(c, "paper", 13, t.TextMuted)
						ui.Text(c, filepath.Base(p)).FontSize(12).TextColor(t.Text).Grow(1).
							SingleLine().Ellipsis("…").Tooltip(p)
						ui.ButtonBase(c).Size(18, 18).Center().Radius(4).
							Cursor(ui.CursorPointer).
							OnClick(func() { a.removeImportPath(p) }).Children(func() {
							icon(c, "close", 10, t.TextMuted)
						})
					})
				}
			})
		})
	})
}

// importStreamBox is the address half: a text area for one URL per line plus the
// live validation pills.
func (a *App) importStreamBox(c *ui.Context) {
	st := &a.lib
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("import.streamUrls")).FontSize(12).FontWeight(600).TextColor(t.Text)
			ui.Text(c, T("import.urlHint")).FontSize(11).TextColor(t.TextMuted).Grow(1).
				SingleLine().Ellipsis("…")
		})
		dialogTextArea(c, &st.importText,
			"http(s)://…/live.flv\nws(s)://…/live.flv\nhttp(s)://…/index.m3u8", 96)
		a.importAddressPills(c)
	})
}

// importOptions is the group the imported rows join. Placement is gone: the
// first row starts in the selected window, the rest only join the library, and
// the operator starts them from the list when they are wanted.
func (a *App) importOptions(c *ui.Context) {
	st := &a.lib
	dialogField(c, T("import.targetGroup"), func() {
		options, ids := a.groupOptions()
		selected := T("import.noGroup")
		for i, id := range ids {
			if id == st.importGroup {
				selected = options[i]
				break
			}
		}
		if compactSelect(c, &selected, options, 180).Changed() {
			for i, name := range options {
				if name == selected {
					st.importGroup = ids[i]
					break
				}
			}
		}
	})
}

// importDropZone is the file half's target: one wide, softly tinted panel that
// reads as the place to drop, with the two pickers in its lower row.
func (a *App) importDropZone(c *ui.Context) {
	t := c.Theme()
	p := colors(c)
	tint := ui.RGBA(t.Accent.R, t.Accent.G, t.Accent.B, 0.07)
	edge := ui.RGBA(t.Accent.R, t.Accent.G, t.Accent.B, 0.3)
	zone := ui.Column(c).FillWidth().Height(148).Padding(16, 14).Radius(10).Center().Gap(8).
		Background(tint).Border(1, edge).Children(func() {
		icon(c, "download", 24, t.Accent)
		ui.Text(c, T("import.dropHere")).FontSize(13).TextColor(t.Text)
		ui.Text(c, T("import.dropHint")).FontSize(11.5).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Children(func() {
			ui.Button(c, T("import.chooseFiles")).Height(26).Padding(0, 12).Radius(3).FontSize(12).
				Cursor(ui.CursorPointer).OnClick(func() { a.pickImportFiles(false) })
			ui.Button(c, T("import.chooseFolder")).Height(26).Padding(0, 12).Radius(3).FontSize(12).
				Cursor(ui.CursorPointer).OnClick(func() { a.pickImportFiles(true) })
		})
	})
	if drop, ok := ui.DropData(zone, fileDropOptions()); ok {
		if paths, err := drop.Data.Files(); err == nil {
			a.addImportPaths(paths)
		}
	}
	if _, over := ui.DataDragOver(zone, fileDropOptions()); over {
		zone.Border(2, p.ink).Background(tint)
	}
}

// importAddressPills validates every pasted line as it is typed: supported
// transports are green, unsupported or unreadable lines are red and counted as
// unused, which is exactly what applyImport will do.
func (a *App) importAddressPills(c *ui.Context) {
	st := &a.lib
	lines := importLines(st.importText)
	if len(lines) == 0 {
		return
	}
	valid := 0
	for _, line := range lines {
		if pull.Supported(pull.Detect(line)) {
			valid++
		}
	}
	ui.Textf(c, T("import.linesSummary"), len(lines), valid).
		FontSize(11).TextColor(c.Theme().TextMuted)
	ui.Row(c).Wrap().Gap(5).Children(func() {
		for i, line := range lines {
			if i >= 8 {
				ui.Textf(c, T("import.moreLines"), len(lines)-8).FontSize(11).TextColor(c.Theme().TextMuted)
				break
			}
			proto := pull.Detect(line)
			if pull.Supported(proto) {
				tag(c, protocolLabel(proto))
				continue
			}
			label := T("import.unsupported")
			if proto != "" {
				label = protocolLabel(proto) + T("frag.unsupportedSuffix")
			}
			ui.Text(c, label).FontSize(11).TextColor(colors(c).danger).Padding(1, 6).
				Border(1, colors(c).danger).Radius(4)
		}
	})
}

func importLines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if v := strings.TrimSpace(line); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// applyImport writes the selection to the library, places it on the wall and
// reports the exact counts the prototype's summary promises.
func (a *App) applyImport() {
	st := &a.lib
	st.importErr = ""
	if len(st.importFiles) == 0 && len(importLines(st.importText)) == 0 {
		// Each dialog offers one half, so the hint names only that half.
		if st.importFilesOnly {
			st.importErr = T("err.needFiles")
		} else {
			st.importErr = T("err.needStream")
		}
		return
	}
	if a.lib.lib == nil {
		return
	}
	ctx := context.Background()
	var added []data.MediaSource
	localN, streamN, dupN, badN := 0, 0, 0, 0

	for _, p := range st.importFiles {
		src, created, skipped := a.upsertLocalSource(ctx, p)
		switch {
		case skipped:
			badN++
		case src.ID == "":
			badN++
		case !created:
			dupN++
			added = append(added, src)
		default:
			localN++
			added = append(added, src)
		}
	}

	seen := map[string]bool{}
	for _, line := range importLines(st.importText) {
		key := strings.ToLower(line)
		if seen[key] {
			dupN++
			continue
		}
		seen[key] = true
		if !pull.Supported(pull.Detect(line)) {
			badN++
			continue
		}
		src, created, err := a.upsertStreamSource(ctx, line)
		if err != nil {
			badN++
			continue
		}
		if !created {
			dupN++
			added = append(added, src)
			continue
		}
		streamN++
		added = append(added, src)
	}

	if st.importGroup != "" {
		for _, src := range added {
			if err := a.lib.lib.AppendToGroup(ctx, st.importGroup, src.ID); err != nil {
				// The dialog closes right after, so a failure written into its
				// error row would never be seen; say it as a toast instead. A
				// full group stays full for every later row, so stop at the first.
				a.toast(message(err))
				break
			}
		}
	}
	a.placeImported(added)
	stats := fmt.Sprintf(T("import.resultSummary"), localN, streamN, dupN, badN)
	st.importOpen = false
	a.afterLibraryChange()
	a.toast(T("import.done") + stats)
}

// upsertLocalSource reuses a row with the same path or creates one. skipped is
// true for a path this build cannot play.
func (a *App) upsertLocalSource(ctx context.Context, raw string) (src data.MediaSource, created bool, skipped bool) {
	p := localFilePath(strings.TrimSpace(raw))
	if p == "" || !isVideoFile(p) {
		return data.MediaSource{}, false, true
	}
	if existing, err := a.lib.lib.FindByAddress(ctx, "", p); err == nil {
		return existing, false, false
	}
	src = data.MediaSource{Name: sourceNameFromPath(p), LocalPath: p, Kind: "local_file"}
	if err := a.lib.lib.CreateSource(ctx, &src); err != nil {
		return data.MediaSource{}, false, true
	}
	return src, true, false
}

// upsertStreamSource reuses the row that already owns a URL, case-insensitively,
// or creates one.
func (a *App) upsertStreamSource(ctx context.Context, raw string) (data.MediaSource, bool, error) {
	if existing, err := a.lib.lib.FindByAddress(ctx, raw, ""); err == nil {
		return existing, false, nil
	}
	src := data.MediaSource{Name: sourceNameFromURL(raw), URL: raw, Kind: sourceKind(raw)}
	if err := a.lib.lib.CreateSource(ctx, &src); err != nil {
		return data.MediaSource{}, false, err
	}
	return src, true, nil
}

// placeImported starts the imported rows from the first window: one row per
// window until the wall or the batch runs out. A right click on a cell asks for
// that one window instead and leaves the rest to the library. Every row joins
// the library, so the tail is one double click away.
func (a *App) placeImported(sources []data.MediaSource) {
	if len(sources) == 0 {
		return
	}
	st := &a.playerPage
	if target := a.lib.importTarget; target >= 0 && target < st.split {
		a.startCellSource(target, sources[0])
		a.selectPlayerCell(target)
		a.persistWallSlots()
		return
	}
	for i := 0; i < st.split && i < len(sources); i++ {
		a.startCellSource(i, sources[i])
	}
	a.selectPlayerCell(0)
	a.persistWallSlots()
}

// sourceNameFromPath is the file's base name without its extension.
func sourceNameFromPath(p string) string {
	base := filepath.Base(p)
	ext := filepath.Ext(base)
	return strings.TrimSuffix(base, ext)
}

// sourceNameFromURL picks something readable for a pasted address: the last path
// segment, or the host when the path is only index.m3u8.
func sourceNameFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	base := path.Base(u.Path)
	if base == "." || base == "/" || base == "" || strings.HasPrefix(base, "index.") {
		base = u.Host
	}
	if base == "" {
		return raw
	}
	return base
}

// dropFiles is the OS file drop: the files fill the wall from the targeted cell
// onward, one per window, and every file joins the library. Without a cell it
// only adds rows.
func (a *App) dropFiles(paths []string, cell int) {
	if a.lib.lib == nil {
		return
	}
	ctx := context.Background()
	var added []data.MediaSource
	for _, p := range paths {
		src, _, skipped := a.upsertLocalSource(ctx, p)
		if skipped || src.ID == "" {
			continue
		}
		added = append(added, src)
	}
	if len(added) == 0 {
		a.toast(T("err.dropNotPlayable"))
		return
	}
	if cell >= 0 && cell < a.playerPage.split {
		placed := 0
		for i := cell; i < a.playerPage.split && placed < len(added); i++ {
			a.startCellSource(i, added[placed])
			placed++
		}
		a.selectPlayerCell(cell)
		a.persistWallSlots()
		a.afterLibraryChange()
		a.toast(fmt.Sprintf(T("msg.droppedToWindow"), cell+1, len(added)-placed))
		return
	}
	a.afterLibraryChange()
	a.toast(fmt.Sprintf(T("msg.addedLocalVideos"), len(added)))
}

// handleWindowFiles attaches the window-wide drop target. A drop anywhere adds
// the files to the library; a drop on a cell is handled by the cell itself.
func (a *App) handleWindowFiles(c *ui.Context, root ui.Element) {
	if a.lib.lib == nil || a.lib.importOpen {
		return
	}
	if drop, ok := ui.DropData(root, fileDropOptions()); ok {
		if paths, err := drop.Data.Files(); err == nil && len(paths) > 0 {
			a.dropFiles(paths, -1)
		}
	}
	if _, over := ui.DataDragOver(root, fileDropOptions()); over {
		ui.Overlay(c, func() {
			p := colors(c)
			ui.Box(c).Fill().Background(ui.RGBA(0, 0, 0, 0.55)).Center().Children(func() {
				ui.Column(c).Center().Gap(10).Children(func() {
					// The scrim is black in every appearance, so the words on it
					// take the stage inks: 浅色's dark text would vanish here and
					// the cold blue-greys the player used to print read as a part
					// from another skin under 朱漆 and 黑金.
					icon(c, "down", 28, p.stageInk)
					ui.Text(c, T("import.dropRelease")).FontSize(16).Bold().TextColor(p.stageInk)
					ui.Text(c, T("import.dropExplain")).
						FontSize(12).TextColor(p.stageMuted)
				})
			})
		})
	}
}
