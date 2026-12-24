// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package crash

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSetupCreatesDailyLog(t *testing.T) {
	dir := t.TempDir()
	f, err := Setup(dir)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	defer f.Close()
	defer Close()
	path := filepath.Join(dir, "logs",
		"cundi-"+time.Now().Format("20060102")+".log")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read daily log: %v", err)
	}
	if !strings.Contains(string(b), "run start") {
		t.Fatalf("daily log misses run header: %q", b)
	}
}

func TestSetupCreatesCrashLog(t *testing.T) {
	dir := t.TempDir()
	f, err := Setup(dir)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	defer f.Close()
	defer Close()
	if CrashLog() == nil {
		t.Fatal("CrashLog() is nil after Setup")
	}
	b, err := os.ReadFile(filepath.Join(dir, "logs", "crash.log"))
	if err != nil {
		t.Fatalf("read crash.log: %v", err)
	}
	if !strings.Contains(string(b), "run start") {
		t.Fatalf("crash.log misses run header: %q", b)
	}
}

func TestRecoverWritesCrashLog(t *testing.T) {
	dir := t.TempDir()
	f, err := Setup(dir)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	defer f.Close()
	defer Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer Recover("capture.seek")
		panic("boom")
	}()
	<-done
	b, err := os.ReadFile(filepath.Join(dir, "logs", "crash.log"))
	if err != nil {
		t.Fatalf("read crash.log: %v", err)
	}
	if !strings.Contains(string(b), "panic scope=capture.seek: boom") {
		t.Fatalf("crash.log misses panic record: %q", b)
	}
}

func TestRecoverKeepsPanicOutOfRuntime(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer Recover("test")
		panic("boom")
	}()
	<-done
}

func TestRecoverExitStopsProcess(t *testing.T) {
	if os.Getenv("CRASH_TEST_CHILD") == "1" {
		defer RecoverExit("child")
		panic("boom")
	}
	cmd := exec.Command(os.Args[0], "-test.run=TestRecoverExitStopsProcess")
	cmd.Env = append(os.Environ(), "CRASH_TEST_CHILD=1")
	err := cmd.Run()
	if err == nil {
		t.Fatal("child exited clean, want a failure code")
	}
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 2 {
		t.Fatalf("child exit = %v, want exit code 2", err)
	}
}

// A Go runtime fatal error (concurrent map writes) is written to fd 2 directly,
// bypassing slog and recover(). The app points the child's stderr at CrashLog()
// on Windows and dup2's fd 2 to it on Linux; this test proves the fatal report
// lands in crash.log when stderr is aimed there.
func TestFatalErrorReachesCrashLog(t *testing.T) {
	if os.Getenv("CRASH_TEST_FATAL") == "1" {
		f, err := Setup(os.Getenv("CRASH_TEST_DIR"))
		if err != nil {
			return
		}
		defer f.Close()
		defer Close()
		m := map[int]int{}
		done := make(chan struct{})
		for i := 0; i < 8; i++ {
			go func(k int) {
				defer func() { _ = recover() }()
				for j := 0; j < 1000; j++ {
					m[k] = j
				}
				done <- struct{}{}
			}(i)
		}
		for i := 0; i < 8; i++ {
			<-done
		}
		return
	}
	dir := t.TempDir()
	// Open the same crash.log the child will append to, as the child's fd 2.
	cf, err := os.OpenFile(filepath.Join(dir, "logs", "crash.log"),
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		if err := os.MkdirAll(filepath.Join(dir, "logs"), 0o755); err != nil {
			t.Fatal(err)
		}
		cf, err = os.OpenFile(filepath.Join(dir, "logs", "crash.log"),
			os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
	}
	defer cf.Close()
	cmd := exec.Command(os.Args[0], "-test.run=TestFatalErrorReachesCrashLog")
	cmd.Stdout = cf
	cmd.Stderr = cf
	cmd.Env = append(os.Environ(), "CRASH_TEST_FATAL=1", "CRASH_TEST_DIR="+dir,
		"GOTRACEBACK=crash")
	_ = cmd.Run() // the child dies with a runtime fatal error
	b, err := os.ReadFile(filepath.Join(dir, "logs", "crash.log"))
	if err != nil {
		t.Fatalf("read crash.log: %v", err)
	}
	if !strings.Contains(string(b), "concurrent map writes") {
		t.Fatalf("crash.log misses fatal error: %q", string(b)[:min(len(b), 300)])
	}
}
