// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"strings"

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
	a.invalidate()
}

func (a *App) closeSourceEditor() {
	a.lib.editorOpen = false
	a.lib.editorOnPeer = false
	a.lib.editorErr = ""
	a.invalidate()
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

func (a *App) sourceEditorView(c *ui.Context) {
	st := &a.lib
	t := c.Theme()
	title := T("library.newSource")
	if st.editorID != "" {
		title = T("library.editSource")
	}
	dialogCard(c, a.closeSourceEditor, 500, func() {
		ui.Column(c).Children(func() {
			dialogHeader(c, title, T("library.editHint"), 500, a.closeSourceEditor)
			ui.Column(c).Padding(14).Gap(10).Children(func() {
				fieldLabel(c, T("common.name"))
				dialogInput(c, &st.editorName, T("common.nameExample"), a.saveSourceEditor)
				fieldLabel(c, T("import.streamUrls"))
				dialogInput(c, &st.editorURL,
					T("import.urlExample"), a.saveSourceEditor)
				if addr := strings.TrimSpace(st.editorURL); addr != "" {
					if proto := pull.Detect(addr); proto != "" {
						if pull.Supported(proto) {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								tag(c, protocolLabel(proto))
								ui.Text(c, T("library.directPlay")).FontSize(11).TextColor(t.TextMuted)
							})
						} else {
							ui.Textf(c, T("library.saveOnly"), protocolLabel(proto)).
								FontSize(11).TextColor(colors(c).warning)
						}
					} else if isLocalAddress(addr) {
						ui.Text(c, T("library.saveAsLocal")).FontSize(11).TextColor(t.TextMuted)
					}
				}
				if st.editorLocal != "" {
					if strings.TrimSpace(st.editorURL) != st.editorLocal {
						ui.Text(c, T("library.localToStream")).
							FontSize(11).TextColor(colors(c).warning)
					} else {
						ui.Text(c, T("library.keepLocalHint")).
							FontSize(11).TextColor(t.TextMuted)
					}
				}
				fieldLabel(c, T("library.group"))
				options, ids := a.groupOptions()
				selected := T("import.noGroup")
				for i, id := range ids {
					if id == st.editorGroup {
						selected = options[i]
						break
					}
				}
				if compactSelect(c, &selected, options, 220).Changed() {
					for i, name := range options {
						if name == selected {
							st.editorGroup = ids[i]
							break
						}
					}
				}
				if st.editorErr != "" {
					ui.Text(c, st.editorErr).FontSize(12).TextColor(colors(c).danger).Wrap()
				}
			})
			dialogFooter(c, func() {
				dialogButton(c, T("common.cancel"), a.closeSourceEditor)
				dialogPrimaryButton(c, T("common.save"), a.saveSourceEditor)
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

func fieldLabel(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(12).TextColor(c.Theme().TextMuted)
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
		return
	case addr == "":
		st.editorErr = T("err.needUrl")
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
		return
	}
	a.applyEditorGroup(src.ID)
	st.editorOpen = false
	st.editorOnPeer = false
	st.editorErr = ""
	st.selected = src.ID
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
