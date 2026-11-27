// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import "testing"

// The other tests read T under the default Chinese; every case here puts the
// language back before it returns.
func setTestLang(t *testing.T, l lang) {
	t.Helper()
	old := currentLang()
	t.Cleanup(func() { curLang.Store(old) })
	curLang.Store(l)
}

func TestTUnknownID(t *testing.T) {
	setTestLang(t, langZh)
	if got := T("no.such.id"); got != "no.such.id" {
		t.Fatalf("unknown id should render as itself, got %q", got)
	}
}

func TestTBothLanguages(t *testing.T) {
	setTestLang(t, langZh)
	if got := T("common.cancel"); got != "取消" {
		t.Fatalf("zh text wrong: %q", got)
	}
	setTestLang(t, langEn)
	if got := T("common.cancel"); got != "Cancel" {
		t.Fatalf("en text wrong: %q", got)
	}
}

func TestSFormats(t *testing.T) {
	setTestLang(t, langEn)
	if got := S("menu.splitN", 9); got != "9 Split" {
		t.Fatalf("en format wrong: %q", got)
	}
	setTestLang(t, langZh)
	if got := S("menu.splitN", 9); got != "9 分屏" {
		t.Fatalf("zh format wrong: %q", got)
	}
}

func TestLangMode(t *testing.T) {
	a := &App{}
	if a.langMode() != "system" {
		t.Fatalf("empty preference should tick 跟随系统, got %q", a.langMode())
	}
	a.langPref = "en"
	if a.langMode() != "en" {
		t.Fatalf("explicit preference should tick itself, got %q", a.langMode())
	}
}

func TestApplyLang(t *testing.T) {
	old := currentLang()
	t.Cleanup(func() { curLang.Store(old) })
	applyLang("en")
	if currentLang() != langEn {
		t.Fatalf("explicit en should win, got %q", currentLang())
	}
	applyLang("zh")
	if currentLang() != langZh {
		t.Fatalf("explicit zh should win, got %q", currentLang())
	}
	// An empty preference follows the OS; either reading is valid, so only the
	// resolution itself is asserted.
	applyLang("")
	if currentLang() != langZh && currentLang() != langEn {
		t.Fatalf("detection resolved to nothing: %q", currentLang())
	}
}
