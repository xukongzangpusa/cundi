// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

//go:build windows

package gui

import "syscall"

// userDefaultUILanguage reads GetUserDefaultUILanguage from kernel32: the
// LANGID of the display language the OS runs in.
var userDefaultUILanguage = syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")

// detectOSLang reports the interface language the OS runs in: any Chinese
// user-interface language reads as Chinese, anything else as English. It runs
// once per start, before the first frame, while nothing is stored.
func detectOSLang() lang {
	// The low ten bits of a LANGID are the primary language; 0x04 is Chinese.
	if id, _, _ := userDefaultUILanguage.Call(); id&0x3FF == 0x04 {
		return langZh
	}
	return langEn
}
