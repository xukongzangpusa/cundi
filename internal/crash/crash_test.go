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
