// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

// Package crash keeps the evidence of why the player died. A GUI process has
// no console, so panics, FFmpeg's stderr and a native crash all vanish with
// it. The daily log under <exe dir>/logs takes the slog output, goroutine
// panics become log entries instead of a silent exit, and on Windows a
// native exception writes a minidump beside the log before the process goes
// down. Crash-level evidence — Go runtime fatal errors, recovered panics and
// native exceptions — also goes to a dedicated crash.log in the same folder,
// so an operator looking for why the window disappeared has one file to read.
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
	mu       sync.Mutex
	logger   *slog.Logger
	crashLog *os.File
)

// CrashLog returns the dedicated crash.log file opened by Setup, or nil if
// Setup failed. main redirects the child's stderr here so Go's runtime fatal
// errors (which bypass slog) land in the same file as recovered panics.
func CrashLog() *os.File {
	mu.Lock()
	defer mu.Unlock()
	return crashLog
}

// Close releases crash.log and clears the native dump handles. Production
// never calls it — the file lives for the whole process — but tests do so
// Windows lets TempDir remove the file.
func Close() {
	mu.Lock()
	f := crashLog
	crashLog = nil
	mu.Unlock()
	if f != nil {
		_ = f.Close()
	}
	clearDumpHandles()
}

// writeCrash appends one crash-level record to crash.log. It is used for
// recovered panics and native exceptions; Go runtime fatal errors reach the
// same file through the child's stderr redirection. A write failure cannot be
// reported — the process is already on its way down — so it is ignored.
func writeCrash(record string) {
	mu.Lock()
	f := crashLog
	mu.Unlock()
	if f != nil {
		_, _ = f.WriteString(record)
	}
}

// panicRecord formats a recovered panic for crash.log, with the goroutine
// stack that tells which cell or decoder was involved.
func panicRecord(scope string, r any, stack []byte) string {
	return fmt.Sprintf("%s panic scope=%s: %v\n%s\n",
		time.Now().Format("2006-01-02 15:04:05"), scope, r, stack)
}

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

// Setup opens <dir>/logs/cundi-YYYYMMDD.log and <dir>/logs/crash.log, notes
// the run in both, and installs the native-crash dump handler. The returned
// file is the caller's daily log sink. A failure to make the directory is no
// reason to stop the player: (nil, err) means the run continues on the console
// alone. crash.log is append-only across runs so the last fatal event survives
// even when a new run starts clean.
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
	header := fmt.Sprintf("==== run start %s pid=%d ====\n",
		time.Now().Format("2006-01-02 15:04:05"), os.Getpid())
	fmt.Fprint(f, header)
	cf, err := os.OpenFile(filepath.Join(dir, "crash.log"),
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		mu.Lock()
		crashLog = cf
		mu.Unlock()
		fmt.Fprint(cf, header)
	}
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
	stack := debug.Stack()
	writeCrash(panicRecord(scope, r, stack))
	log().Error("panic", "scope", scope, "panic", fmt.Sprint(r),
		"stack", string(stack))
}

// Note records a recovered panic without ending the caller: for the decode
// entry the renderer calls, where a panic has to become an error the wall can
// show rather than the process going down with it.
func Note(scope string, r any) {
	stack := debug.Stack()
	writeCrash(panicRecord(scope, r, stack))
	log().Error("panic", "scope", scope, "panic", fmt.Sprint(r),
		"stack", string(stack))
}

// RecoverExit records the panic like Recover and then stops the process with
// a failure code: for the main goroutine, where surviving is not an option.
func RecoverExit(scope string) {
	r := recover()
	if r == nil {
		return
	}
	stack := debug.Stack()
	writeCrash(panicRecord(scope, r, stack))
	log().Error("panic", "scope", scope, "panic", fmt.Sprint(r),
		"stack", string(stack))
	os.Exit(2)
}
