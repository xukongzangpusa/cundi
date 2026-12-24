// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

//go:build !windows

package crash

import (
	"os"
	"runtime/debug"
	"syscall"
)

// savedStderr holds the original fd 2 while installDump redirects it to
// crash.log, so Close can put it back (tests call Setup more than once in a
// single process). -1 means nothing was redirected.
var savedStderr = -1

// installDump sends fd 2 to crash.log on Linux and asks the runtime for full
// goroutine stacks. Go runtime fatal errors (concurrent map writes, SIGSEGV,
// etc.) are written straight to fd 2, bypassing slog and recover(); a desktop
// launch commonly leaves fd 2 pointing at /dev/null, so StderrLive() returns
// true and main never relaunches. Dup2 is what guarantees those dying words
// reach crash.log however the app was started. "all" prints every goroutine's
// stack without asking the kernel for a core dump.
func installDump(f *os.File, dir string) {
	_ = f
	_ = dir
	debug.SetTraceback("all")
	cf := CrashLog()
	if cf == nil {
		return
	}
	if savedStderr == -1 {
		if d, err := syscall.Dup(2); err == nil {
			savedStderr = d
		}
	}
	_ = syscall.Dup2(int(cf.Fd()), 2)
}

// clearDumpHandles restores stderr after Close so a later test or shutdown is
// not left writing to a closed crash.log.
func clearDumpHandles() {
	if savedStderr != -1 {
		_ = syscall.Dup2(savedStderr, 2)
		_ = syscall.Close(savedStderr)
		savedStderr = -1
	}
}

// StderrLive reports whether fd 2 can take the runtime's dying words. On the
// other platforms a stderr that exists is one that works.
func StderrLive() bool {
	_, err := os.Stderr.Stat()
	return err == nil
}
