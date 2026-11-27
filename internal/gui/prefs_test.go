// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The focus layer and the grid full screen both return from View before the
// normal frame's tail, so a preference saved there used to stay in memory until
// the operator went back to the wall. Watching a film in the focus layer and
// then quitting lost the resume point.
func TestPrefsFlushInEarlyReturnViews(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*App)
	}{
		{"focus", func(a *App) { a.focusCell = 0 }},
		{"full-screen", func(a *App) { a.gridFullScreen = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLibraryApp(t)
			tc.setup(l.App)
			l.rememberPosition("d:/films/a.mp4", 42)
			tt := ui.NewTester(l.View, 1280, 800)
			tt.Frame()
			restarted := l.restart(t)
			t.Cleanup(restarted.Stop)
			if got := restarted.positionOf("d:/films/a.mp4"); got != 42 {
				t.Fatalf("resume point = %v, want 42 written by the %s frame", got, tc.name)
			}
		})
	}
}

// Closing the window is the last chance: stopping records the final position of
// every local file, and no frame follows to run the debounce.
func TestStopWritesPendingPrefs(t *testing.T) {
	l := newLibraryApp(t)
	l.rememberPosition("d:/films/b.mp4", 17)
	l.Stop()
	restarted := l.restart(t)
	t.Cleanup(restarted.Stop)
	if got := restarted.positionOf("d:/films/b.mp4"); got != 17 {
		t.Fatalf("resume point = %v, want 17 written by Stop", got)
	}
}

func TestPositionsFollowFileCase(t *testing.T) {
	l := newLibraryApp(t)
	l.rememberPosition("/home/user/A.mp4", 10)
	l.rememberPosition("/home/user/a.mp4", 20)
	upper, lower := l.positionOf("/home/user/A.mp4"), l.positionOf("/home/user/a.mp4")
	if runtime.GOOS == "windows" {
		if upper != 20 || lower != 20 {
			t.Fatalf("positions = %v/%v, want one case-insensitive file at 20", upper, lower)
		}
		return
	}
	if upper != 10 || lower != 20 {
		t.Fatalf("positions = %v/%v, want distinct Linux files at 10/20", upper, lower)
	}
}
