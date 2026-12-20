// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

//go:build windows

package gui

import "syscall"

var (
	user32DLL            = syscall.NewLazyDLL("user32.dll")
	getAsyncKeyStateProc = user32DLL.NewProc("GetAsyncKeyState")
)

// platformPointerHeld reports whether a mouse button is down right now.
//
// mygo does not expose its press state, and a press that spans a tree rebuild
// lands its release on a different element, so the click never completes. The
// rebuild deferral reads the button straight from the OS while the pointer is
// held. VK_LBUTTON, VK_RBUTTON, VK_MBUTTON and the two X buttons are checked;
// GetAsyncKeyState's high bit is the key being down at this moment.
func platformPointerHeld() bool {
	for _, vk := range [...]uintptr{0x01, 0x02, 0x04, 0x05, 0x06} {
		if r, _, _ := getAsyncKeyStateProc.Call(vk); r&0x8000 != 0 {
			return true
		}
	}
	return false
}
