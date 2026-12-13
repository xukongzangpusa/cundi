// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

// Package crash keeps the evidence of why the player died. A GUI process has
// no console, so panics, FFmpeg's stderr and a native crash all vanish with
// it. The daily log under <exe dir>/logs takes the slog output, goroutine
// panics become log entries instead of a silent exit, and on Windows a
// native exception writes a minidump beside the log before the process goes
// down.
package crash

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"
)

var (
	mu     sync.Mutex
	logger *slog.Logger
)

// log returns the app's logger when one was injected, else slog.Default(), so
// a Recover before main's logger exists still lands somewhere.
func log() *slog.Logger {
	mu.Lock()
	defer mu.Unlock()
	if logger == nil {
		return slog.Default()
	}
	return logger
}

// SetLogger points panic entries at the app's logger; without it they fall
// back to slog.Default().
func SetLogger(l *slog.Logger) {
	mu.Lock()
	defer mu.Unlock()
	logger = l
}

// Setup opens <dir>/logs/cundi-YYYYMMDD.log, notes the run, and installs the
// native-crash dump handler. The returned file is the caller's log sink. A
// failure to make the directory is no reason to stop the player: (nil, err)
// means the run continues on the console alone.
func Setup(dir string) (*os.File, error) {
	dir = filepath.Join(dir, "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create logs dir: %w", err)
	}
	path := filepath.Join(dir, "cundi-"+time.Now().Format("20060102")+".log")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	fmt.Fprintf(f, "==== run start %s pid=%d ====\n",
		time.Now().Format("2006-01-02 15:04:05"), os.Getpid())
	installDump(f, dir)
	return f, nil
}

// Recover turns a goroutine panic into a log entry with its stack. It lives
// at the top of every goroutine the app runs for its whole life: a GUI
// process has no console, so an unrecovered panic would disappear silently
// and take the window with it. Install with `defer crash.Recover("scope")`.
// The goroutine still ends — the decode loop does not come back — but the
// why of it stays in the log, which is the whole point.
func Recover(scope string) {
	r := recover()
	if r == nil {
		return
	}
	log().Error("panic", "scope", scope, "panic", fmt.Sprint(r),
		"stack", string(debug.Stack()))
}

// Note records a recovered panic without ending the caller: for the decode
// entry the renderer calls, where a panic has to become an error the wall can
// show rather than the process going down with it.
func Note(scope string, r any) {
	log().Error("panic", "scope", scope, "panic", fmt.Sprint(r),
		"stack", string(debug.Stack()))
}

// RecoverExit records the panic like Recover and then stops the process with
// a failure code: for the main goroutine, where surviving is not an option.
func RecoverExit(scope string) {
	r := recover()
	if r == nil {
		return
	}
	log().Error("panic", "scope", scope, "panic", fmt.Sprint(r),
		"stack", string(debug.Stack()))
	os.Exit(2)
}
