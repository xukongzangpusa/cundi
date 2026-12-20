// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/data"
	"github.com/xukongzangpusa/cundi/internal/pull"
)

// ---- source editor ----

func (a *App) openSourceEditor(id string) {
	a.openSourceEditorAt(id, false)
}

// openSourceEditorInManage opens the editor inside 分组管理's window. The manager
// is a separate top-level window, so a dialog drawn by the main window sat under
// it instead of over it.
func (a *App) openSourceEditorInManage(id string) {
	a.openSourceEditorAt(id, true)
}

func (a *App) openSourceEditorAt(id string, onPeer bool) {
	st := &a.lib
	st.editorOnPeer = onPeer
	st.editorErr = ""
	st.editorID = id
	// The empty string is 不分组 (see libraryState.editorGroup); the label is
	// only what the select shows. Seeding the label here made every save of an
	// ungrouped source append it to a group called 不分组.
	st.editorGroup = ""
	st.editorLocal = ""
	if id == "" {
		st.editorName, st.editorURL = "", ""
	} else {
		src, err := a.lib.lib.GetSource(context.Background(), id)
		if err != nil {
			a.toast(message(err))
			return
		}
		st.editorName, st.editorURL = src.Name, sourceAddress(src)
		st.editorLocal = src.LocalPath
		if g := a.groupOfSource(id); g != nil {
			st.editorGroup = g.ID
		}
	}
	st.editorOpen = true
	a.touchDialogs()
	a.touchLib()
}

func (a *App) closeSourceEditor() {
	a.lib.editorOpen = false
	a.lib.editorOnPeer = false
	a.lib.editorErr = ""
	a.touchDialogs()
	a.touchLib()
}

// groupOfSource names the custom group a source belongs to, if any.
func (a *App) groupOfSource(id string) *data.MediaGroup {
	ctx := context.Background()
	for i := range a.lib.groups {
		g := &a.lib.groups[i]
		if g.System {
			continue
		}
		slots, err := a.lib.lib.GroupSlots(ctx, g.ID)
		if err != nil {
			continue
		}
		for _, s := range slots {
			if s == id {
				return g
			}
		}
	}
	return nil
}

func (a *App) sourceEditorView() {
	st := &a.lib

	title := T("library.newSource")
	if st.editorID != "" {
		title = T("library.editSource")
	}
	a.dialogCard(a.closeSourceEditor, 500, func() {
		ui.Column().Children(func() {
			dialogHeader(title, T("library.editHint"), 500, a.closeSourceEditor)
			ui.Column().Style(style.Padding(14), style.Gap(10)).Children(func() {
				fieldLabel(T("common.name"))
				a.dialogInput(&st.editorName, T("common.nameExample"), a.saveSourceEditor)
				fieldLabel(T("import.streamUrls"))
				_, urlSig := a.dialogInputSig(&st.editorURL,
					T("import.urlExample"), a.saveSourceEditor)
				ui.DynamicOn(urlSig.Get, func(text string) {
					addr := strings.TrimSpace(text)
					if addr != "" {
						if proto := pull.Detect(addr); proto != "" {
							if pull.Supported(proto) {
								ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
									tag(protocolLabel(proto))
									ui.Text(T("library.directPlay")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
								})
							} else {
								ui.Textf(T("library.saveOnly"), protocolLabel(proto)).
									Style(style.FontSize(11), style.TextColor(func() style.Color { return colors().warning }))
							}
						} else if isLocalAddress(addr) {
							ui.Text(T("library.saveAsLocal")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
						}
					}
					if st.editorLocal != "" {
						if addr != st.editorLocal {
							ui.Text(T("library.localToStream")).
								Style(style.FontSize(11), style.TextColor(func() style.Color { return colors().warning }))
						} else {
							ui.Text(T("library.keepLocalHint")).
								Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
						}
					}
				})
				fieldLabel(T("library.group"))
				options, ids := a.groupOptions()
				selected := T("import.noGroup")
				for i, id := range ids {
					if id == st.editorGroup {
						selected = options[i]
						break
					}
				}
				a.compactSelect(&selected, options, 220, func() {
					for i, name := range options {
						if name == selected {
							st.editorGroup = ids[i]
							break
						}
					}
				})
				ui.Show(func() bool { return st.editorErr != "" }, func() {
					ui.Text(func() string { return st.editorErr }).Style(style.FontSize(12), style.TextColor(func() style.Color { return colors().danger }))
				})
			})
			dialogFooter(func() {
				dialogButton(T("common.cancel"), a.closeSourceEditor)
				dialogPrimaryButton(T("common.save"), a.saveSourceEditor)
			})
		})
	})
}

// groupOptions builds the group select: 不分组 first, then the custom groups.
func (a *App) groupOptions() ([]string, []string) {
	options := []string{T("import.noGroup")}
	ids := []string{""}
	for _, g := range a.customGroups() {
		options = append(options, g.Name)
		ids = append(ids, g.ID)
	}
	return options, ids
}

func fieldLabel(text string) {
	ui.Text(text).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
}

func (a *App) saveSourceEditor() {
	st := &a.lib
	if a.lib.lib == nil {
		return
	}
	name := strings.TrimSpace(st.editorName)
	addr := strings.TrimSpace(st.editorURL)
	switch {
	case name == "":
		st.editorErr = T("err.needName")
		a.touchDialogs()
		a.touchLib()
		return
	case addr == "":
		st.editorErr = T("err.needUrl")
		a.touchDialogs()
		a.touchLib()
		return
	}
	src := data.MediaSource{
		ID:   st.editorID,
		Name: name,
	}
	if isLocalAddress(addr) {
		src.LocalPath = addr
		src.Kind = "local_file"
	} else {
		src.URL = addr
		src.Kind = sourceKind(addr)
	}
	ctx := context.Background()
	var err error
	created := st.editorID == ""
	if created {
		err = a.lib.lib.CreateSource(ctx, &src)
	} else {
		err = a.lib.lib.UpdateSource(ctx, &src)
	}
	if err != nil {
		st.editorErr = message(err)
		a.touchDialogs()
		a.touchLib()
		return
	}
	a.applyEditorGroup(src.ID)
	st.editorOpen = false
	st.editorOnPeer = false
	st.editorErr = ""
	st.selected = src.ID
	a.touchDialogs()
	a.touchLib()
	a.afterLibraryChange()
	if created {
		a.toast(T("library.addedPrefix") + name + T("frag.rq"))
	} else {
		a.toast(T("library.savedPrefix") + name + T("frag.rq"))
	}
}

// applyEditorGroup moves a saved source to the chosen group, or detaches it
// when 不分组 is selected. A custom group owns a source exclusively, so moving
// in also removes it from any other group in the same DAO transaction.
func (a *App) applyEditorGroup(sourceID string) {
	st := &a.lib
	if st.editorGroup != "" {
		if err := a.lib.lib.AppendToGroup(context.Background(), st.editorGroup, sourceID); err != nil {
			a.toast(message(err))
			return
		}
		// Ownership is exclusive, so the source left every other group — the
		// wall's included when it shows one that is not the destination.
		if st.groupID != st.editorGroup {
			a.releaseSourceFromWall(sourceID, st.groupID)
		}
		return
	}
	for _, g := range a.customGroups() {
		_ = a.lib.lib.RemoveFromGroup(context.Background(), g.ID, sourceID)
	}
	a.releaseSourceFromWall(sourceID, st.groupID)
}
