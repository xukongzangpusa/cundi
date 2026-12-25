// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import "github.com/egoist/mygo/ui"

// MyGo ships no icon set, so the player embeds its own 24×24 line icons (the
// prototype's stroke style). currentColor lets Icon tint them with the element
// color; play/stop are filled. Parse once at init, as ui.MustParseSVG intends for
// program assets.

const svgOpen = `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">`

func lineIcon(inner string) *ui.SVG {
	return ui.MustParseSVG([]byte(svgOpen + inner + `</svg>`))
}

func fillIcon(inner string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="currentColor" stroke="none">` + inner + `</svg>`))
}

// The three colour looks are named for what they became — 朱漆, 黑金, 松石 —
// so their rows carry the object rather than a swatch. A dot could only ever say
// "a colour", and at the 14px the menu prints it, any two-tone chip collapsed
// into a black square. These follow the same 24×24 line language as 深色's moon
// and 浅色's sun, so the whole list reads as one icon set, and the name beside
// each row carries the pigment the icon no longer has to.

var icons = map[string]*ui.SVG{
	"overview": lineIcon(`<rect x="3" y="3" width="7" height="9" rx="1"/><rect x="14" y="3" width="7" height="5" rx="1"/><rect x="14" y="12" width="7" height="9" rx="1"/><rect x="3" y="16" width="7" height="5" rx="1"/>`),
	"sidebar":  lineIcon(`<rect x="3" y="3" width="18" height="18" rx="3"/><line x1="9" y1="3" x2="9" y2="21"/>`),
	"devlist":  lineIcon(`<line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/>`),
	"live":     lineIcon(`<polygon points="23 7 16 12 23 17 23 7"/><rect x="1" y="5" width="15" height="14" rx="2"/>`),
	"player":   lineIcon(`<rect x="2" y="3" width="20" height="18" rx="2"/><polygon points="10 8 16 12 10 16 10 8"/>`),
	"volume":   lineIcon(`<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><path d="M15.54 8.46a5 5 0 0 1 0 7.07"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14"/>`),
	"mute":     lineIcon(`<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><line x1="23" y1="9" x2="17" y2="15"/><line x1="17" y1="9" x2="23" y2="15"/>`),
	"playback": lineIcon(`<rect x="2" y="2" width="20" height="20" rx="2.18"/><line x1="7" y1="2" x2="7" y2="22"/><line x1="17" y1="2" x2="17" y2="22"/><line x1="2" y1="12" x2="22" y2="12"/><line x1="2" y1="7" x2="7" y2="7"/><line x1="2" y1="17" x2="7" y2="17"/><line x1="17" y1="17" x2="22" y2="17"/><line x1="17" y1="7" x2="22" y2="7"/>`),
	"cluster":  lineIcon(`<rect x="2" y="2" width="20" height="8" rx="2"/><rect x="2" y="14" width="20" height="8" rx="2"/><line x1="6" y1="6" x2="6.01" y2="6"/><line x1="6" y1="18" x2="6.01" y2="18"/>`),
	"config":   lineIcon(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>`),
	"moon":     lineIcon(`<path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>`),
	"sun":      lineIcon(`<circle cx="12" cy="12" r="5"/><line x1="12" y1="1" x2="12" y2="3"/><line x1="12" y1="21" x2="12" y2="23"/><line x1="4.22" y1="4.22" x2="5.64" y2="5.64"/><line x1="18.36" y1="18.36" x2="19.78" y2="19.78"/><line x1="1" y1="12" x2="3" y2="12"/><line x1="21" y1="12" x2="23" y2="12"/><line x1="4.22" y1="19.78" x2="5.64" y2="18.36"/><line x1="18.36" y1="5.64" x2="19.78" y2="4.22"/>`),
	"palette":  lineIcon(`<path d="M12 3a9 9 0 1 0 0 18c1.3 0 2-.8 2-1.8 0-.6-.2-1-.6-1.3-.4-.3-.6-.7-.6-1.2 0-1 .8-1.7 1.8-1.7H16a5 5 0 0 0 5-5c0-4.4-4-7-9-7z"/><circle cx="7.5" cy="10.5" r="1"/><circle cx="9.5" cy="7" r="1"/><circle cx="13.5" cy="6.5" r="1"/><circle cx="16.8" cy="9" r="1"/>`),
	"maximize": lineIcon(`<path d="M8 3H5a2 2 0 0 0-2 2v3m18 0V5a2 2 0 0 0-2-2h-3m0 18h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3"/>`),
	"shrink":   lineIcon(`<path d="M8 3v3a2 2 0 0 1-2 2H3m18 0h-3a2 2 0 0 1-2-2V3M3 16h3a2 2 0 0 1 2 2v3m8 0v-3a2 2 0 0 1 2-2h3"/>`),
	"down":     lineIcon(`<polyline points="6 9 12 15 18 9"/>`),
	"right":    lineIcon(`<polyline points="9 18 15 12 9 6"/>`),
	"left":     lineIcon(`<polyline points="15 18 9 12 15 6"/>`),
	"return":   lineIcon(`<polyline points="9 14 4 9 9 4"/><path d="M20 20v-7a4 4 0 0 0-4-4H4"/>`),
	"up":       lineIcon(`<polyline points="18 15 12 9 6 15"/>`),
	"play":     fillIcon(`<path d="M8 5v14l11-7z"/>`),
	"pause":    fillIcon(`<rect x="7" y="5" width="3.6" height="14" rx="1"/><rect x="13.4" y="5" width="3.6" height="14" rx="1"/>`),
	"stop":     fillIcon(`<rect x="6" y="6" width="12" height="12" rx="1"/>`),
	"edit":     lineIcon(`<path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4z"/>`),
	"trash":    lineIcon(`<polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/><line x1="10" y1="11" x2="10" y2="17"/><line x1="14" y1="11" x2="14" y2="17"/>`),
	"clock":    lineIcon(`<circle cx="12" cy="12" r="9"/><polyline points="12 7 12 12 16 14"/>`),
	"refresh":  lineIcon(`<polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/>`),
	"search":   lineIcon(`<circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>`),
	"copy":     lineIcon(`<rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`),
	"info":     lineIcon(`<circle cx="12" cy="12" r="9"/><line x1="12" y1="8" x2="12.01" y2="8"/><line x1="12" y1="11.5" x2="12" y2="16.5"/>`),
	"close":    lineIcon(`<line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>`),
	"external": lineIcon(`<path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/><polyline points="15 3 21 3 21 9"/><line x1="10" y1="14" x2="21" y2="3"/>`),
	"power":    lineIcon(`<path d="M18.36 6.64a9 9 0 1 1-12.73 0"/><line x1="12" y1="2" x2="12" y2="12"/>`),
	"eye":      lineIcon(`<path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/>`),
	"grid":     lineIcon(`<rect x="3" y="3" width="7" height="7"/><rect x="14" y="3" width="7" height="7"/><rect x="14" y="14" width="7" height="7"/><rect x="3" y="14" width="7" height="7"/>`),
	"all":      lineIcon(`<circle cx="12" cy="12" r="9"/><line x1="3" y1="12" x2="21" y2="12"/><path d="M12 3a15 15 0 0 1 0 18a15 15 0 0 1 0-18z"/>`),
	"folder":   lineIcon(`<path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/>`),
	"list":     lineIcon(`<line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/>`),
	"tree":     lineIcon(`<path d="M4 4h5v4H4z"/><path d="M4 16h5v4H4z"/><path d="M15 10h5v4h-5z"/><path d="M6.5 8v8"/><path d="M9 12h6"/>`),
	"camera":   lineIcon(`<path d="M23 19a2 2 0 0 1-2 2H3a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4l2-3h6l2 3h4a2 2 0 0 1 2 2z"/><circle cx="12" cy="13" r="4"/>`),
	"plus":     lineIcon(`<line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/>`),
	"bell":     lineIcon(`<path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9"/><path d="M13.73 21a2 2 0 0 1-3.46 0"/>`),
	// The pin stands upright while the window stays above the others (pinOn),
	// and lies on its side when it may be covered (pin).
	"pin":      lineIcon(`<g transform="rotate(90 12 12)"><path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/></g>`),
	"pinOn":    lineIcon(`<path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/>`),
	"winmin":   lineIcon(`<line x1="5" y1="12" x2="19" y2="12"/>`),
	"winmax":   lineIcon(`<rect x="5" y="5" width="14" height="14" rx="1"/>`),
	"download": lineIcon(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/>`),
	"check":    lineIcon(`<polyline points="20 6 9 17 4 12"/>`),
	"key":      lineIcon(`<path d="M21 2l-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.778 7.778 5.5 5.5 0 0 1 7.777-7.777zm0 0L15.5 7.5m0 0l3 3L22 7l-3-3m-3.5 3.5L19 4"/>`),
	"monitor":  lineIcon(`<rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/>`),
	// 朱漆: a lacquered bowl — rim, curved body, foot ring.
	"lacquer": lineIcon(`<path d="M3 10h18"/><path d="M4 10c0 4.4 3.6 8 8 8s8-3.6 8-8"/><path d="M9.5 21h5"/>`),
	// 黑金: an ingot — a narrow top flaring to a wide foot, with the cast line.
	"ingot": lineIcon(`<path d="M7 8h10l4 8H3z"/><path d="M9 12h6"/>`),
	// 松石: a cut stone — table, girdle and the facets below it.
	"gem": lineIcon(`<path d="M7 3h10l4 6-9 12L3 9z"/><path d="M3 9h18"/><path d="M9.5 3 8 9l4 12 4-12-1.5-6"/>`),
	// 漆黑 draws a closed lacquer box, 纸面 a laid sheet with a turned
	// corner: the object each look is named for, in the same line language.
	"lacquerbox": lineIcon(`<rect x="3" y="8" width="18" height="12" rx="2"/><path d="M3 12h18"/><path d="M10 5h4"/><path d="M12 5v3"/>`),
	"skipback":   lineIcon(`<polygon points="19 20 9 12 19 4 19 20"/><line x1="5" y1="19" x2="5" y2="5"/>`),
	"skipfwd":    lineIcon(`<polygon points="5 4 15 12 5 20 5 4"/><line x1="19" y1="5" x2="19" y2="19"/>`),
	"paper":      lineIcon(`<path d="M6 2h9l5 5v15H6z"/><path d="M15 2v5h5"/><path d="M9 13h6"/><path d="M9 17h6"/>`),
	"log":        lineIcon(`<path d="M13.4 3.5H6.6a1.6 1.6 0 0 0-1.6 1.6v13.8a1.6 1.6 0 0 0 1.6 1.6h10.8a1.6 1.6 0 0 0 1.6-1.6V8.4z"/><path d="M13.4 3.5v4.9h5.6"/><path d="M8.2 12.6h7.6M8.2 16.2h5.4"/>`),
	"sd":         lineIcon(`<path d="M7.4 3.6h6.9l4.3 4.3v10.9a1.6 1.6 0 0 1-1.6 1.6H7.4a1.6 1.6 0 0 1-1.6-1.6V5.2a1.6 1.6 0 0 1 1.6-1.6z"/><path d="M9.4 3.9v3.3M12 3.9v3.3M14.6 3.9v3.3"/>`),
	"disk":       lineIcon(`<rect x="3.2" y="12.6" width="17.6" height="7.6" rx="1.8"/><path d="M5.6 12.6 7.9 5.4a1.8 1.8 0 0 1 1.7-1.2h4.8a1.8 1.8 0 0 1 1.7 1.2l2.3 7.2"/><circle cx="7.6" cy="16.4" r="1"/><path d="M11.4 16.4h6"/>`),
}
