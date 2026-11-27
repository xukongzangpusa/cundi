// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"sync/atomic"
)

// The interface speaks one language at a time. Call sites hold no wording at
// all — every label, toast and dialog row reads its text through T at the
// moment the view paints, so a switch relabels the whole window on the next
// frame without a restart. The wordings themselves live in messages.go, a
// generated table keyed by stable msgids.

// lang is a supported interface language.
type lang string

const (
	langZh lang = "zh"
	langEn lang = "en"
)

// curLang is the language T renders in, stored atomically: the file dialogs and
// snapshot goroutines read T off the main thread while a language switch writes
// it. It starts on Chinese — the wording the tests assert and what a start falls
// back to when detection says nothing — and is resolved from the stored
// preference or the OS before the first frame.
var curLang atomic.Value

func init() { curLang.Store(langZh) }

func currentLang() lang { return curLang.Load().(lang) }

// T returns the message id's text in the current language. An unknown id
// renders as itself: a missing row in the table shows up on screen instead of
// quietly printing empty.
func T(id string) string {
	p, ok := messages[id]
	if !ok {
		return id
	}
	if currentLang() == langEn {
		return p.en
	}
	return p.zh
}

// S translates a message id and formats it in the current language, for the
// rows that carry a count, a name or a path. The call sites hold no format
// string of their own; the wording lives in the table.
func S(id string, args ...any) string {
	return fmt.Sprintf(T(id), args...)
}

// langModes are the 语言 menu's choices. 跟随系统 reuses the appearance row's
// wording on purpose: both mean "the OS decides for you".
var langModes = []struct{ value, labelID string }{
	{"system", "theme.followSystem"},
	{"zh", "menu.langZh"},
	{"en", "menu.langEn"},
}

// langMode is what the language menu ticks: the stored preference, so
// 跟随系统 stays ticked even while the OS resolves it to one side.
func (a *App) langMode() string {
	switch a.langPref {
	case string(langZh), string(langEn):
		return a.langPref
	}
	return "system"
}

// setLangMode applies a language menu row. An explicit choice wins from this
// frame on and is stored; 跟随系统 clears the stored choice, so the next start
// reads the OS again.
func (a *App) setLangMode(value string) {
	switch value {
	case "system":
		a.langPref = ""
	case string(langZh), string(langEn):
		a.langPref = value
	default:
		return
	}
	applyLang(a.langPref)
	// The peer windows' titles are read by the taskbar, so they follow the
	// language along with the bands inside them.
	if a.manageWin != nil && !a.manageWin.IsDestroyed() {
		a.manageWin.SetTitle("Cundi · " + T("manage.title"))
	}
	if a.infoWin != nil && !a.infoWin.IsDestroyed() {
		a.infoWin.SetTitle("Cundi · " + T("info.title"))
	}
	a.savePrefs()
	a.refreshMenu()
	a.invalidate()
	switch {
	case a.langPref == string(langZh):
		a.toast(T("msg.langSwitchedZh"))
	case a.langPref == string(langEn):
		a.toast(T("msg.langSwitchedEn"))
	default:
		a.toast(T("msg.langFollowSystem"))
	}
}

// applyLang resolves the interface language from a stored preference: an
// explicit choice wins, an empty one follows the OS — which is also what a
// first run does before anything is stored.
func applyLang(pref string) {
	switch pref {
	case string(langZh):
		curLang.Store(langZh)
	case string(langEn):
		curLang.Store(langEn)
	default:
		curLang.Store(detectOSLang())
	}
}
