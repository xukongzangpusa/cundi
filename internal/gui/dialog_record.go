// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/pkg/crash"
)

// openRecordDirDialog starts the folder picker with the current choice in the
// field, so the operator edits a path instead of typing one blind.
//
// openRecordDirDialog 以当前设置填入字段的方式打开文件夹选择，对操作员编辑
// 现有路径而不是盲打。
func (a *App) openRecordDirDialog() {
	a.recordDirText = a.recordDir
	a.recordDirErr = ""
	a.recordDirOpen = true
	a.touchDialogs()
}

func (a *App) closeRecordDirDialog() {
	a.recordDirOpen = false
	a.recordDirErr = ""
	a.touchDialogs()
}

// applyRecordDirDialog stores the folder after checking it can hold videos: an
// empty field is a valid choice (the default beside the executable), a filled
// one must be creatable, so a typo cannot send recordings to a folder that
// never appears.
//
// applyRecordDirDialog 校验后存储文件夹：空字段是有效选择（exe 旁默认目录），
// 填写的必须可创建——错字不能把录像送进一个永远不存在的目录。
func (a *App) applyRecordDirDialog() {
	// An empty field is the default folder, not the process working directory:
	// filepath.Clean("") would answer "." and send recordings to a relative path.
	choice := strings.TrimSpace(a.recordDirText)
	if choice != "" {
		choice = filepath.Clean(choice)
		if err := os.MkdirAll(choice, 0o755); err != nil {
			a.recordDirErr = choice
			a.toast(T("dialog.recordDirFailed") + err.Error())
			a.touchDialogs()
			return
		}
	}
	a.recordDir = choice
	a.recordDirOpen = false
	a.savePrefs()
	a.touchDialogs()
}

// pickRecordDir opens the system folder picker off the main thread, because
// the dialog blocks until the operator answers, and fills the field with the
// answer.
//
// pickRecordDir 在主线程外打开系统文件夹选择（对话框会阻塞），并用答案填字段。
func (a *App) pickRecordDir() {
	// Build the options on the main thread: a.win and the translated title
	// belong to the main thread and must not be read from the dialog goroutine.
	opts := mygo.OpenDialogOptions{
		Parent:    a.win,
		Title:     T("dialog.chooseFolder"),
		Directory: true,
	}
	go func() {
		defer crash.Recover("gui.pickRecordDir")
		paths, err := mygo.Dialog.Open(opts)
		if err != nil {
			a.post(func() { a.toast(T("err.fileDialog") + err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		a.post(func() {
			a.recordDirText = paths[0]
			a.touchDialogs()
		})
	}()
}

// recordDirView is the 录像目录 dialog: the current folder, a 系统选择 button
// beside the field, and the empty-is-default rule under it.
//
// recordDirView 是录像目录对话框：当前文件夹、字段旁的系统选择按钮，以及
// 空即默认的规则说明。
func (a *App) recordDirView() {
	a.dialogCard(a.closeRecordDirDialog, 480, func() {
		ui.Column().Children(func() {
			dialogHeader(T("dialog.recordDirTitle"), T("dialog.recordDirHint"), 480, a.closeRecordDirDialog)
			ui.Column().Style(s.Padding(14), s.Gap(10)).Children(func() {
				row := ui.Row().Style(s.Gap(8), s.Align(s.Center))
				row.Children(func() {
					a.dialogInput(&a.recordDirText, T("dialog.recordDirPlaceholder"), func() {
						a.applyRecordDirDialog()
					}).Style(s.Width(s.Fill))
					dialogButton(T("dialog.chooseFolder"), func() { a.pickRecordDir() })
				})
				ui.Show(func() bool { return a.recordDirErr != "" }, func() {
					ui.Text(func() string { return a.recordDirErr }).Style(s.FontSize(11), s.TextColor(s.Palette.Danger), s.Width(s.Fill))
				})
			})
			dialogFooter(func() {
				dialogButton(T("common.apply"), func() { a.applyRecordDirDialog() })
				dialogButton(T("common.resetDefault"), func() {
					a.recordDirText = ""
					a.applyRecordDirDialog()
				})
				dialogButton(T("common.cancel"), a.closeRecordDirDialog)
			})
		})
	})
}
