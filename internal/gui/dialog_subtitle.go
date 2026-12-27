// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/pkg/crash"
	"github.com/xukongzangpusa/cundi/pkg/subtitle"
)

// The subtitle picker: every candidate found beside the window's video in one
// single-choice list, with 关闭字幕 as the first row, the delay and text size
// controls and a file picker for captions kept elsewhere.

const subDialogWidth = float32(560)

// openSubtitleDialog shows the picker for window i (the active one when i is
// out of range). Only a local video has external subtitles.
func (a *App) openSubtitleDialog(i int) {
	if i < 0 || i >= a.playerPage.split {
		i = a.playerPage.active
	}
	if i < 0 || i >= a.playerPage.split {
		return
	}
	cell := &a.playerPage.cells[i]
	if !cell.local || strings.TrimSpace(cell.addr) == "" {
		a.toast(T("msg.subtitleNeedsLocal"))
		return
	}
	if !a.subtitlePrepare(cell) {
		a.toast(T("msg.subtitleNeedsLocal"))
		return
	}
	a.updateCellSubtitle(cell)
	a.subtitleOpen = true
	a.subtitleCell = i
	a.touchDialogs()
}

// closeSubtitleDialog hides the picker; every change was already applied and
// remembered as it was made.
func (a *App) closeSubtitleDialog() {
	if !a.subtitleOpen {
		return
	}
	a.subtitleOpen = false
	a.touchDialogs()
}

func (a *App) subtitleDialogView() {
	i := a.subtitleCell
	if i < 0 || i >= a.playerPage.split {
		a.subtitleOpen = false
		return
	}
	cell := &a.playerPage.cells[i]
	a.dialogCard(a.closeSubtitleDialog, subDialogWidth, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(dialogHeight(560))).Children(func() {
			dialogHeader(S("sub.subtitle", i+1, a.cellName(i)), T("sub.hint"), subDialogWidth, a.closeSubtitleDialog)
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(2, 14, 10, 14), s.Gap(6)).Children(func() {
					external, embedded := 0, 0
					for _, c := range cell.subCands {
						if c.Source == subtitle.SourceEmbedded {
							embedded++
						} else {
							external++
						}
					}
					ui.Text(S("sub.groupExternal", external)).
						Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.Padding(2, 4))
					a.subtitleChoiceRow(i, -1)
					for idx, c := range cell.subCands {
						if c.Source == subtitle.SourceExternal {
							a.subtitleChoiceRow(i, idx)
						}
					}
					if external == 0 {
						ui.Text(T("sub.none")).
							Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(6, 4))
					}
					if embedded > 0 || cell.subEmbeddedLoading {
						ui.Text(S("sub.groupEmbedded", embedded)).
							Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.Padding(8, 4, 2, 4))
						for idx, c := range cell.subCands {
							if c.Source == subtitle.SourceEmbedded {
								a.subtitleChoiceRow(i, idx)
							}
						}
						if embedded == 0 {
							ui.Text(T("sub.embeddedLoading")).
								Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(6, 4))
						}
					}
				})
			})
			a.subtitleControls(i)
			dialogFooter(func() {
				dialogPrimaryButton(T("common.close"), a.closeSubtitleDialog)
			})
		})
	})
}

// subtitleChoiceRow draws one row of the single-choice list: idx < 0 is 关闭字幕,
// otherwise the candidate at idx. A selected row wears the accent edge and a
// filled radio; an unreadable candidate stays listed, dimmed with its reason.
func (a *App) subtitleChoiceRow(i, idx int) {
	cell := &a.playerPage.cells[i]
	off := idx < 0
	var c subtitle.Candidate
	if !off && idx < len(cell.subCands) {
		c = cell.subCands[idx]
	}
	selected := cell.sub == nil
	if !off {
		selected = cell.sub != nil && sameSubtitleID(cell.subPath, c.CandidateID())
	}
	disabled := !off && c.Track == nil

	bg, edge := s.Palette.Background, s.Palette.Border
	if selected {
		bg, edge = colors().wash, s.Palette.Accent
	}
	attrs := []s.Attr{
		s.Width(s.Fill), s.Height(44), s.Padding(0, 10), s.Gap(10), s.Align(s.Center),
		s.Radius(8), s.Background(bg), s.BorderWidth(1), s.BorderColor(edge),
		s.Hover(s.Background(colors().wash)),
	}
	if disabled {
		attrs = append(attrs, s.Opacity(0.55), s.Cursor(s.CursorDefault))
	} else {
		attrs = append(attrs, s.Cursor(s.CursorPointer))
	}
	row := ui.ButtonBase().Style(attrs...).Disabled(disabled).OnClick(func() {
		if off {
			a.setSubtitleOff(i)
		} else {
			a.pickSubtitle(i, idx)
		}
	})
	row.Children(func() {
		ui.Box().Style(
			s.Width(14), s.Height(14), s.Radius(999), s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if selected {
					return s.Palette.Accent
				}
				return s.Palette.TextMuted
			}),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			if selected {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(999), s.Background(s.Palette.Accent))
			}
		})
		if off {
			ui.Text(T("sub.off")).Style(s.FontSize(12.5), s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
			return
		}
		tag(subtitleLangLabel(c.Language))
		name := subtitleCandidateName(c)
		tooltip := c.Path
		if c.Source == subtitle.SourceEmbedded {
			tooltip = S("sub.embeddedTooltip", c.StreamIndex+1, c.CodecLabel)
		}
		ui.Text(name).Style(s.FontSize(12.5), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…")).Tooltip(tooltip)
		format := c.Format.String()
		if c.Source == subtitle.SourceEmbedded && c.CodecLabel != "" {
			format = strings.ToUpper(c.CodecLabel)
		}
		meta := format
		if c.Err != nil {
			meta = T("sub.unsupported")
		} else if c.Bitmap {
			meta = T("sub.bitmapTrack")
		} else if c.Track != nil {
			meta = fmt.Sprintf("%s · %s", format, S("sub.cues", c.CueCount()))
		}
		if c.Forced {
			meta = T("sub.forced") + " · " + meta
		}
		if c.Source == subtitle.SourceEmbedded && c.Default {
			meta = T("sub.defaultTrack") + " · " + meta
		}
		ui.Text(meta).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	})
}

// subtitleControls is the fixed strip under the candidate list: the delay
// buttons, the three text sizes and the file picker.
func (a *App) subtitleControls(i int) {
	cell := &a.playerPage.cells[i]
	ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(10), s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T("sub.delay")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(48))
			dialogButton("−0.5 s", func() { a.adjustSubtitleDelay(i, -subDelayStep) })
			ui.Text(subtitleDelayLabel(cell.subDelay)).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Width(64), s.TextAlign(s.Center))
			dialogButton("+0.5 s", func() { a.adjustSubtitleDelay(i, subDelayStep) })
			if cell.subDelay != 0 {
				dialogButton(T("sub.resetDelay"), func() { a.setSubtitleDelay(i, 0) })
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T("sub.size")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(48))
			labels := [3]string{"sub.sizeSmall", "sub.sizeMedium", "sub.sizeLarge"}
			for lvl := 0; lvl < len(labels); lvl++ {
				lvl := lvl
				active := cell.subSize == lvl
				bg, ink, border := s.Palette.Background, s.Palette.Text, s.Palette.Border
				if active {
					bg, ink, border = colors().wash, s.Palette.Accent, s.Palette.Accent
				}
				btn := ui.ButtonBase().Style(
					s.Height(26), s.Padding(0, 14), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
					s.Cursor(s.CursorPointer), s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
					s.Hover(s.Background(colors().wash)),
				).OnClick(func() { a.setSubtitleSize(i, lvl) })
				btn.Children(func() {
					ui.Text(T(labels[lvl])).Style(s.FontSize(12), s.TextColor(ink), s.SingleLine(true))
				})
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			on := a.subtitleSnapshot
			bg, edge := s.Palette.Background, s.Palette.Border
			if on {
				bg, edge = colors().wash, s.Palette.Accent
			}
			toggle := ui.ButtonBase().Style(
				s.Height(26), s.Padding(0, 10), s.Radius(6), s.Align(s.Center), s.Gap(6),
				s.Cursor(s.CursorPointer), s.Background(bg), s.BorderWidth(1), s.BorderColor(edge),
				s.Hover(s.Background(colors().wash)),
			).OnClick(func() { a.toggleSubtitleSnapshot() })
			toggle.Children(func() {
				ui.Box().Style(
					s.Width(12), s.Height(12), s.Radius(3), s.BorderWidth(1),
					s.BorderColor(func() s.Color {
						if on {
							return s.Palette.Accent
						}
						return s.Palette.TextMuted
					}), s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					if on {
						ui.Box().Style(s.Width(6), s.Height(6), s.Radius(2), s.Background(s.Palette.Accent))
					}
				})
				ui.Text(T("sub.snapshotToggle")).Style(s.FontSize(12), s.TextColor(s.Palette.Text))
			})
			dialogButton(T("sub.chooseFile"), func() { a.pickSubtitleFile(i) })
			label, tip := "", ""
			if cell.subPath != "" {
				if strings.HasPrefix(cell.subPath, "embedded:") {
					for _, c := range cell.subCands {
						if sameSubtitleID(c.CandidateID(), cell.subPath) {
							label = S("sub.activeEmbedded", subtitleCandidateName(c))
							tip = S("sub.embeddedTooltip", c.StreamIndex+1, c.CodecLabel)
							break
						}
					}
				} else {
					label, tip = filepath.Base(cell.subPath), cell.subPath
				}
			}
			if label != "" {
				ui.Text(label).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…")).Tooltip(tip)
			}
		})
	})
}

// pickSubtitleFile opens the system picker for a caption file anywhere on disk.
// The dialog blocks, and a large ASS file should not stall the wall, so both
// the picker and the parse run off the main thread; the result comes back
// through post.
func (a *App) pickSubtitleFile(i int) {
	if i < 0 || i >= a.playerPage.split {
		return
	}
	video := a.playerPage.cells[i].subVideo
	opts := mygo.OpenDialogOptions{
		Parent: a.win,
		Title:  T("sub.chooseTitle"),
		Filters: []mygo.FileFilter{
			{Name: T("sub.fileFilter"), Extensions: []string{"srt", "vtt", "ass", "ssa"}},
			{Name: T("dlg.allFiles"), Extensions: []string{"*"}},
		},
	}
	go func() {
		defer crash.Recover("gui.pickSubtitleFile")
		paths, err := mygo.Dialog.Open(opts)
		if err != nil {
			a.post(func() { a.toast(T("err.fileDialog") + err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		path := paths[0]
		track, perr := subtitle.ParseFile(path)
		a.post(func() {
			if i >= a.playerPage.split || a.playerPage.cells[i].subVideo != video {
				return
			}
			if perr != nil {
				a.toast(T("err.subtitleParse") + perr.Error())
				return
			}
			a.useSubtitleFile(i, path, track)
		})
	}()
}
