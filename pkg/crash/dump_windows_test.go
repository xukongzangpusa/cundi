// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

//go:build windows

package crash

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// TestNativeDump proves the crash path end to end. The child faults like an
// FFmpeg access violation does — a write to address 0 inside C code — and
// Go's runtime writes its dying words, the exception code and every
// goroutine's stack, to stderr. os/exec hands the child the file's own handle
// for fd 2, which is what makes that traceback land on disk for a process
// started without a console; the runtime's vectored handler takes every
// fault before any unhandled filter could, so stderr is the record that
// survives.
func TestNativeDump(t *testing.T) {
	if os.Getenv("CRASH_TEST_NATIVE") == "1" {
		if _, err := Setup(os.Getenv("CRASH_TEST_DIR")); err != nil {
			return
		}
		// A real C-side access violation, like an FFmpeg one: memcpy into
		// address 0 faults inside the C code. RaiseException, in contrast,
		// faults at a Go code address and runtime turns it into a Go panic —
		// the wrong path for this test.
		src := []byte("crashme-crashme")
		msvcrt := syscall.NewLazyDLL("msvcrt.dll")
		msvcrt.NewProc("memcpy").Call(0, uintptr(unsafe.Pointer(&src[0])), uintptr(len(src)))
		return // not reached: the exception is fatal
	}
	dir := t.TempDir()
	stderrPath := filepath.Join(dir, "stderr.txt")
	sf, err := os.Create(stderrPath)
	if err != nil {
		t.Fatalf("create stderr file: %v", err)
	}
	defer sf.Close()
	cmd := exec.Command(os.Args[0], "-test.run=TestNativeDump")
	cmd.Stdout = sf
	cmd.Stderr = sf
	cmd.Env = append(os.Environ(),
		"CRASH_TEST_NATIVE=1", "CRASH_TEST_DIR="+dir,
		"GOTRACEBACK=crash")
	if err := cmd.Run(); err == nil {
		t.Fatal("child raised no exception")
	}
	body, err := os.ReadFile(stderrPath)
	if err != nil {
		t.Fatalf("read stderr file: %v", err)
	}
	if !strings.Contains(string(body), "0xc0000005") {
		t.Fatalf("no fault report on stderr: %q", string(body)[:min(len(body), 300)])
	}
}
