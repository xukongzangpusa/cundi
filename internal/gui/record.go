// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"os"
	"path/filepath"

	"github.com/xukongzangpusa/cundi/pkg/crash"
	"github.com/xukongzangpusa/cundi/pkg/record"
)

// recordRootDefault is where recordings live unless the operator picked a
// folder: a records folder beside the executable, so the videos stay with the
// build instead of hiding in the user profile.
//
// recordRootDefault 是录像默认根目录：exe 同目录的 records 文件夹，录像随构建
// 存放而不藏进用户目录。
var recordRootDefault = func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(exe), "records")
}

// recordRootOf resolves the folder recordings go under: the operator's choice
// when one is stored, the default beside the executable otherwise.
//
// recordRootOf 解析录像根目录：操作员设过用设置，否则用 exe 旁的默认目录。
func (a *App) recordRootOf() string {
	if a.recordDir != "" {
		return a.recordDir
	}
	return recordRootDefault()
}

// startCellRecording turns on the cell's recorder. The recorder is attached to
// the stream right away when one is playing, and to every stream the cell
// later opens, so a recording survives reconnects: the writer keeps its queue
// while the cell is dark and picks the packets up again when the picture
// returns.
//
// startCellRecording 开启 cell 的录像器。正在播放时立即挂到流上；cell 之后
// 打开的每个流都挂——录像因此跨重连存活：cell 断画期间写入器保着队列，画面回来
// 后继续接包。
func (a *App) startCellRecording(i int) {
	if i < 0 || i >= len(a.playerPage.cells) {
		return
	}
	cell := &a.playerPage.cells[i]
	if cell.recording {
		return
	}
	// A window that is empty or failed has nothing to record; loading,
	// reconnecting and playing all do, because the recorder simply waits for
	// the stream the cell is about to open.
	// 空格或失败的窗口没东西可录；加载中、重连中、播放中都行——录像器等
	// cell 即将打开的流即可。
	if cell.state == cellEmpty || cell.state == cellError {
		a.toast(T("err.recordNoStream"))
		return
	}
	recorder := record.NewRecorder(a.recordRootOf(), snapshotFolder(snapshotName(cell), cell.addr))
	recorder.SetFileHook(func(path string) {
		a.post(func() { a.onRecordSubtitleOpen(i, path) })
	})
	cell.recorder = recorder
	cell.recording = true
	if cell.stream != nil {
		cell.stream.SetRecorder(recorder)
	}
	a.toast(T("wall.startRecord"))
	a.playerChanged()
}

// stopCellRecording turns the recorder off. The close runs off the main
// thread — the writer has a queue to drain and a file to flush — and the
// toast with the file's name arrives when it lands.
//
// stopCellRecording 关闭录像器。关闭在主线程外执行——写入器要排空队列、冲刷
// 文件——文件名提示等落盘后送达。
func (a *App) stopCellRecording(i int) {
	if i < 0 || i >= len(a.playerPage.cells) {
		return
	}
	cell := &a.playerPage.cells[i]
	if !cell.recording || cell.recorder == nil {
		return
	}
	recorder := cell.recorder
	cell.recorder, cell.recording = nil, false
	a.finishRecordSubtitle(i)
	if cell.stream != nil {
		cell.stream.ClearRecorder()
	}
	a.playerChanged()
	go func() {
		defer crash.Recover("gui.stopRecording")
		err := recorder.Close()
		path := recorder.LastFile()
		a.post(func() {
			if err != nil {
				a.toast(T("err.recordFailed") + message(err))
				return
			}
			if path != "" {
				a.toast(T("msg.recordSaved") + filepath.Base(path))
			}
		})
	}()
}

// toggleCellRecording is the button's action: one click starts, the next stops.
//
// toggleCellRecording 是按钮动作：点一下开始，再点一下停止。
func (a *App) toggleCellRecording(i int) {
	if i < 0 || i >= len(a.playerPage.cells) {
		return
	}
	if a.playerPage.cells[i].recording {
		a.stopCellRecording(i)
		return
	}
	a.startCellRecording(i)
}

// attachCellRecorder hooks the cell's recorder onto a freshly opened stream.
// Called after every successful open; a cell that is not recording ignores it.
//
// attachCellRecorder 把 cell 的录像器挂到新打开的流上。每次开流成功后调用；
// 没在录像的 cell 忽略。
func (a *App) attachCellRecorder(cell *playerCell) {
	if !cell.recording || cell.recorder == nil {
		return
	}
	if cell.stream != nil {
		cell.stream.SetRecorder(cell.recorder)
	}
}

// stopCellRecordingQuiet stops a recording without a toast: used where the cell
// itself is going away (stopped, cleared, dead), so the operator did not ask
// for the recording to end. The close runs off the main thread the same way.
//
// stopCellRecordingQuiet 无提示地停止录像：cell 本身要消失（停止、清空、出错）
// 时用——操作员没有要求录像结束。关闭同样在主线程外执行。
func (a *App) stopCellRecordingQuiet(i int) {
	if i < 0 || i >= len(a.playerPage.cells) {
		return
	}
	cell := &a.playerPage.cells[i]
	if !cell.recording || cell.recorder == nil {
		return
	}
	recorder := cell.recorder
	cell.recorder, cell.recording = nil, false
	a.finishRecordSubtitle(i)
	if cell.stream != nil {
		cell.stream.ClearRecorder()
	}
	go func() {
		defer crash.Recover("gui.stopRecordingQuiet")
		if err := recorder.Close(); err != nil {
			a.log.Warn("stop cell recording", "err", err)
		}
	}()
}
