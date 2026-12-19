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
	s "github.com/egoist/mygo/style"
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
func (a *App) importView() {
	st := &a.lib
	title, subtitle := T("import.title"), T("import.subtitle")
	if st.importFilesOnly {
		title, subtitle = T("import.filesTitle"), T("import.filesSubtitle")
	}
	dialogCard(a.closeImport, 520, func() {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			dialogHeader(title, subtitle, 520, a.closeImport)
			ui.Column().Style(s.Width(s.Fill), s.Padding(14, 16), s.Gap(12)).Children(func() {
				if st.importFilesOnly {
					a.importDropZone()
					a.importFileList()
				} else {
					a.importStreamBox()
					a.importOptions()
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if st.importErr != "" {
					// TODO(mygo 1.0): .TextColor(colors().danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(st.importErr).Style(s.FontSize(12), s.TextColor(colors().danger))
				}
			})
			dialogFooter(func() {
				dialogButton(T("common.cancel"), a.closeImport)
				dialogPrimaryButton(T("import.importAndPlay"), a.applyImport)
			})
		})
	})
}

// importFileList shows the chosen files as rows — a paper glyph, the name and a
// remove button — under a running count. The list is capped in height so a batch
// of hundreds stays a dialog, not a page.
func (a *App) importFileList() {
	st := &a.lib

	if len(st.importFiles) == 0 {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Textf(T("import.selectedFiles"), len(st.importFiles)).
			Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(176)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, p := range st.importFiles {
					p := p
					row := ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Padding(0, 8), s.Radius(6), s.Align(s.Center), s.Gap(8))
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if row.Hovered() {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						row = row.Background(colors().surface2)
					}
					row.Children(func() {
						icon("paper", 13, s.Palette.TextMuted)
						ui.Text(filepath.Base(p)).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(p)
						ui.ButtonBase().Style(s.Width(18), s.Height(18), s.Align(s.Center), s.Justify(s.Center), s.Radius(4), s.Cursor(s.CursorPointer)).
							OnClick(func() { a.removeImportPath(p) }).Children(func() {
							icon("close", 10, s.Palette.TextMuted)
						})
					})
				}
			})
		})
	})
}

// importStreamBox is the address half: a text area for one URL per line plus the
// live validation pills.
func (a *App) importStreamBox() {
	st := &a.lib

	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T("import.streamUrls")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.Text))
			ui.Text(T("import.urlHint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
		})
		dialogTextArea(&st.importText,
			"http(s)://…/live.flv\nws(s)://…/live.flv\nhttp(s)://…/index.m3u8", 96)
		a.importAddressPills()
	})
}

// importOptions is the group the imported rows join. Placement is gone: the
// first row starts in the selected window, the rest only join the library, and
// the operator starts them from the list when they are wanted.
func (a *App) importOptions() {
	st := &a.lib
	dialogField(T("import.targetGroup"), func() {
		options, ids := a.groupOptions()
		selected := T("import.noGroup")
		for i, id := range ids {
			if id == st.importGroup {
				selected = options[i]
				break
			}
		}
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if compactSelect(&selected, options, 180).Changed() {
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
func (a *App) importDropZone() {
	p := colors()
	tint := s.RGBA(s.Palette.Accent.R, s.Palette.Accent.G, s.Palette.Accent.B, 0.07)
	edge := s.RGBA(s.Palette.Accent.R, s.Palette.Accent.G, s.Palette.Accent.B, 0.3)
	// TODO(mygo 1.0): .Background(tint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(edge) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	zone := ui.Column().Style(s.Width(s.Fill), s.Height(148), s.Padding(16, 14), s.Radius(10), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Background(tint), s.BorderWidth(1), s.BorderColor(edge)).Children(func() {
		icon("download", 24, s.Palette.Accent)
		ui.Text(T("import.dropHere")).Style(s.FontSize(13), s.TextColor(s.Palette.Text))
		ui.Text(T("import.dropHint")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button(T("import.chooseFiles")).Style(s.Height(26), s.Padding(0, 12), s.Radius(3), s.FontSize(12), s.Cursor(s.CursorPointer)).OnClick(func() { a.pickImportFiles(false) })
			ui.Button(T("import.chooseFolder")).Style(s.Height(26), s.Padding(0, 12), s.Radius(3), s.FontSize(12), s.Cursor(s.CursorPointer)).OnClick(func() { a.pickImportFiles(true) })
		})
	})
	// TODO(mygo 1.0): ui.DropData is gone: use .OnDataDrop(options, func(d transfer.Drop) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if drop, ok := ui.DropData(zone, fileDropOptions()); ok {
		if paths, err := drop.Data.Files(); err == nil {
			a.addImportPaths(paths)
		}
	}
	// TODO(mygo 1.0): ui.DataDragOver is gone: use .OnDataDragOver(func(offer transfer.Offer, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if _, over := ui.DataDragOver(zone, fileDropOptions()); over {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		zone.Border(2, p.ink).Background(tint)
	}
}

// importAddressPills validates every pasted line as it is typed: supported
// transports are green, unsupported or unreadable lines are red and counted as
// unused, which is exactly what applyImport will do.
func (a *App) importAddressPills() {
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
	ui.Textf(T("import.linesSummary"), len(lines), valid).
		Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	ui.Row().Style(s.Wrap(true), s.Gap(5)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, line := range lines {
			if i >= 8 {
				ui.Textf(T("import.moreLines"), len(lines)-8).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				break
			}
			proto := pull.Detect(line)
			if pull.Supported(proto) {
				tag(protocolLabel(proto))
				continue
			}
			label := T("import.unsupported")
			if proto != "" {
				label = protocolLabel(proto) + T("frag.unsupportedSuffix")
			}
			// TODO(mygo 1.0): .TextColor(colors().danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(colors().danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(s.FontSize(11), s.TextColor(colors().danger), s.Padding(1, 6), s.BorderWidth(1), s.BorderColor(colors().danger), s.Radius(4))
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
func (a *App) handleWindowFiles(root ui.Element) {
	if a.lib.lib == nil || a.lib.importOpen {
		return
	}
	// TODO(mygo 1.0): ui.DropData is gone: use .OnDataDrop(options, func(d transfer.Drop) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if drop, ok := ui.DropData(root, fileDropOptions()); ok {
		if paths, err := drop.Data.Files(); err == nil && len(paths) > 0 {
			a.dropFiles(paths, -1)
		}
	}
	// TODO(mygo 1.0): ui.DataDragOver is gone: use .OnDataDragOver(func(offer transfer.Offer, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if _, over := ui.DataDragOver(root, fileDropOptions()); over {
		ui.Overlay(func() {
			p := colors()
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGBA(0, 0, 0, 0.55)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					// The scrim is black in every appearance, so the words on it
					// take the stage inks: 浅色's dark text would vanish here and
					// the cold blue-greys the player used to print read as a part
					// from another skin under 朱漆 and 黑金.
					icon("down", 28, p.stageInk)
					// TODO(mygo 1.0): .TextColor(p.stageInk) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(T("import.dropRelease")).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(p.stageInk))
					// TODO(mygo 1.0): .TextColor(p.stageMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(T("import.dropExplain")).
						Style(s.FontSize(12), s.TextColor(p.stageMuted))
				})
			})
		})
	}
}
