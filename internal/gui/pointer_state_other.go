// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

//go:build !windows

package gui

// platformPointerHeld reports whether a mouse button is down right now. Only
// the Windows build reads the button state from the OS; elsewhere a rebuild is
// never deferred and the app relies on coalescing its own invalidations.
func platformPointerHeld() bool { return false }
