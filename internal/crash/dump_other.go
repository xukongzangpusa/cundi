// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

//go:build !windows

package crash

import "os"

// installDump is the Windows minidump hook; other platforms get the daily
// log and the panic entries only.
func installDump(f *os.File, dir string) {
	_ = f
	_ = dir
}

// StderrLive reports whether fd 2 can take the runtime's dying words. On the
// other platforms a stderr that exists is one that works.
func StderrLive() bool {
	_, err := os.Stderr.Stat()
	return err == nil
}
