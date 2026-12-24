// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

//go:build windows

package crash

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

// exceptionPointers is the EXCEPTION_POINTERS Windows hands an unhandled
// exception filter. The record stays opaque; the two fields read out of it
// below sit at offsets the platform ABI fixes.
type exceptionPointers struct {
	record  *byte // *EXCEPTION_RECORD
	context *byte // *CONTEXT
}

// minidumpExceptionInformation is MINIDUMP_EXCEPTION_INFORMATION.
type minidumpExceptionInformation struct {
	threadID   uint32
	pointers   *exceptionPointers
	clientPtrs uint32
}

var (
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	dbghelp        = syscall.NewLazyDLL("dbghelp.dll")
	procSetFilter  = kernel32.NewProc("SetUnhandledExceptionFilter")
	procCurrentTID = kernel32.NewProc("GetCurrentThreadId")
	procGetStd     = kernel32.NewProc("GetStdHandle")
	procFileType   = kernel32.NewProc("GetFileType")
	procMiniDump   = dbghelp.NewProc("MiniDumpWriteDump")

	logHandle   syscall.Handle
	crashHandle syscall.Handle
	dumpDir     string
)

// StderrLive reports whether the runtime's dying words have somewhere to go.
// GetStdHandle — not the handle's raw value — is the question: a relaunched
// child inherits the log file as its stderr under some other handle value,
// while a GUI process started from Explorer has no stderr at all, which is
// what tells the caller to relaunch with the log file in its place.
func StderrLive() bool {
	const stdErrorHandle = uintptr(0xfffffff4) // -12, STD_ERROR_HANDLE
	h, _, err := procGetStd.Call(stdErrorHandle)
	// GetStdHandle reports "no handle" as INVALID_HANDLE_VALUE (-1), not as
	// NULL. Both mean there is nowhere for a crash dump traceback to go.
	if h == 0 || h == ^uintptr(0) || err != nil {
		return false
	}
	ft, _, _ := procFileType.Call(h)
	return ft != 0 // FILE_TYPE_UNKNOWN: no such handle
}

// installDump points the process's unhandled-exception filter at onUnhandled.
// Go's own faults are handled by the runtime before this; what is left is a
// native crash — FFmpeg's C side, a driver — that would otherwise end as a
// process that simply disappeared.
func installDump(f *os.File, dir string) {
	logHandle = syscall.Handle(f.Fd())
	if cf := CrashLog(); cf != nil {
		crashHandle = syscall.Handle(cf.Fd())
	}
	dumpDir = dir
	procSetFilter.Call(syscall.NewCallback(onUnhandled))
}

// clearDumpHandles drops the log handles on Close so a stale handle is never
// written after the files were released.
func clearDumpHandles() {
	logHandle = 0
	crashHandle = 0
}

// onUnhandled writes the minidump and one log line, then lets the default
// handling finish the process. Only syscalls and a little formatting happen
// here: the crash already stopped whatever thread it hit, and the fewer
// locks this touches the better the odds it completes.
func onUnhandled(ep *exceptionPointers) uintptr {
	tid, _, _ := procCurrentTID.Call()
	dump := ""
	if dumpDir != "" {
		path := filepath.Join(dumpDir,
			"crash-"+time.Now().Format("20060102-150405")+".dmp")
		if fd, err := syscall.Open(path,
			syscall.O_WRONLY|syscall.O_CREAT|syscall.O_TRUNC, 0o644); err == nil {
			mdi := minidumpExceptionInformation{threadID: uint32(tid), pointers: ep}
			// MiniDumpWithIndirectlyReferencedMemory: the stacks plus what
			// they point at, without the whole video heap. GetCurrentProcess
			// is the pseudo-handle -1, which MiniDumpWriteDump accepts as the
			// process itself.
			procMiniDump.Call(^uintptr(0),
				uintptr(os.Getpid()), uintptr(fd),
				0x40, uintptr(unsafe.Pointer(&mdi)), 0, 0)
			_ = syscall.CloseHandle(fd)
			dump = path
		}
	}
	if logHandle != 0 || crashHandle != 0 {
		line := fmt.Sprintf("%s native exception code=%#x address=%#x thread=%d dump=%s\r\n",
			time.Now().Format("2006-01-02 15:04:05"), codeOf(ep), addrOf(ep), tid, dump)
		if logHandle != 0 {
			_, _ = syscall.Write(logHandle, []byte(line))
		}
		if crashHandle != 0 {
			_, _ = syscall.Write(crashHandle, []byte(line))
		}
	}
	return 1 // EXCEPTION_EXECUTE_HANDLER: run the default handling
}

// The EXCEPTION_RECORD's two fields worth a log line: the code at offset 0
// (0xc0000005 is an access violation and by far the most common) and the
// faulting address at offset 16, after the fields the ABI fixes.
func codeOf(ep *exceptionPointers) uint32 {
	if ep == nil || ep.record == nil {
		return 0
	}
	return *(*uint32)(unsafe.Pointer(ep.record))
}

func addrOf(ep *exceptionPointers) uintptr {
	if ep == nil || ep.record == nil {
		return 0
	}
	return *(*uintptr)(unsafe.Add(unsafe.Pointer(ep.record), 16))
}
