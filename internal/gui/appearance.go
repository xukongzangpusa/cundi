// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The appearance is one family in two forms: 深色 and 浅色, the IINA-style looks
// with roomier panels and a white/dark accent. themeFor copies MyGo's base theme
// and overrides the tokens from the prototype's CSS variables; colors derives the
// extra fills (badges, bar tracks, video surfaces) from that theme so the palette
// stays coherent without a hard-coded green.
//
// 深色 is what a fresh profile opens with; 跟随系统 follows the OS appearance.

// themeModes are the appearance menu's choices. They used to be called 影院 and
// 影院·浅; a stored document keeps working through normalTheme. Each carries the
// icon the 外观 menu prints beside its row — the three colour looks draw the
// object they are named for, in the same line style as 深色's moon.
//
// 跟随系统 opens the list: it is the one choice that decides for you, and a
// reader looking for "just follow the system" should not have to walk past the
// two looks it chooses between.
//
// labelID holds a message id, not wording: the row text is read through T while
// the menu paints, so a language switch re-labels the list on the next frame.
var themeModes = []struct{ value, labelID, icon string }{
	{"system", "theme.followSystem", "monitor"},
	{"cinema", "theme.dark", "moon"},
	{"cinema-light", "theme.light", "sun"},
	{"red", "theme.red", "lacquer"},
	{"yellow", "theme.gold", "ingot"},
	{"cyan", "theme.cyan", "gem"},
	{"lacquer", "theme.lacquer", "lacquerbox"},
	{"paper", "theme.paper", "paper"},
}

// scaleModes are the three interface scales. normal (适中) is the default and
// the size the operator lands on first; small keeps the old prototype size.
// SetZoom scales text, controls, menus and dialogs together while the window
// keeps its size, and draws at the screen's resolution times the factor so
// nothing turns into a magnified picture.
var scaleModes = []struct {
	value, labelID string
	factor         float32
}{
	{"small", "scale.small", 1},
	{"normal", "scale.normal", 1.15},
	{"large", "scale.large", 1.3},
}

// look is one appearance's token set copied from the prototype's CSS.
type look struct {
	bg             string
	surface        string
	surfaceHover   string
	surfacePressed string
	text           string
	textMuted      string
	accent         string
	accentHover    string
	accentPressed  string
	accentText     string
	warning        string
	danger         string
	success        string
	// hair is the one-pixel line the prototype draws between chrome areas: a
	// whisper of white on the dark looks, of black on the light ones, and of the
	// look's own pigment on the two lacquer skins.
	hair ui.Color
	// sel is the wash a hover or an open menu wears: quiet enough to read as
	// light behind the label rather than a block of paint.
	sel ui.Color
	// trkbg is the unfilled part of a seek or level track; tick is the seek
	// thumb's own ink, which the gold skins lift above their text.
	trkbg ui.Color
	tick  ui.Color
	// wm is the watermark's opacity: faint on every look, a touch stronger where
	// the stage is light so the mark still reads on paper.
	wm float32
	// bar is the fill of the two chrome strips — the menu bar above and the
	// foot below. Empty means they keep the canvas, which is what 深色 and
	// 浅色 do.
	bar string
	// stage is the wall behind the pictures: the recessed field an empty window
	// shows. Empty means true black, which every playing picture keeps — a
	// tinted letterbox would stain the film, so the stage is dyed only where
	// there is no picture in it.
	stage string
	// colour marks the three dyed skins. It is a field rather than a guess from
	// the accent: 浅色 carries a dark neutral accent, and 深色 a white one, so
	// asking "is something painted here" from the accent alone is the wrong
	// question.
	colour bool
	// light picks the platform's light theme as the base: 浅色 and 纸面.
	// The field exists so a skin's darkness is read from the data instead of from
	// its name.
	light bool
}

// tinted reports whether this appearance is one of the three colour looks.
func (l look) tinted() bool {
	return l.colour
}

// darkMode reports whether a stored appearance name paints a dark window. Every
// appearance is dark except 浅色; 跟随系统 answers from the platform at paint
// time, so it resolves to the dark side here.
func darkMode(mode string) bool {
	return !lookFor(mode).light
}

var looks = map[string]look{
	// 深色 follows IINA 1.5: a near-black canvas, lifted charcoal panels and a
	// white accent.
	"cinema": {
		bg: "#0d0d0f", surface: "#161618", surfaceHover: "#202024", surfacePressed: "#2b2b30",
		text: "#f2f2f4", textMuted: "#9a9aa3",
		accent: "#f2f2f4", accentHover: "#ffffff", accentPressed: "#e6e6ea", accentText: "#101012",
		warning: "#e3b04b", danger: "#e5656b", success: "#5fbf8f",
		hair:  ui.RGBA(255, 255, 255, 0.08),
		sel:   ui.RGBA(255, 255, 255, 0.07),
		trkbg: ui.RGBA(255, 255, 255, 0.22),
		tick:  ui.Hex("#ffffff"),
		wm:    0.07,
	},
	// 浅色 is the same layout on a light canvas: white panels, dark text and a
	// dark accent, the way IINA looks under a light system appearance. It stays
	// deliberately uncoloured — no frame, no pigment — because a light window is
	// already the quietest thing on a desktop, and dyeing it only makes it read
	// as a tinted page. The three colour looks carry all the dye.
	//
	// Its stage is paper, not black: a dead-black rectangle inside a white window
	// is the one thing that never belonged to this appearance, and an empty slot
	// is furniture, not film. The moment a picture arrives the bed goes black
	// again (see cellBed), so the letterbox never gets dyed.
	"cinema-light": {
		bg: "#f4f4f6", surface: "#ffffff", surfaceHover: "#f0f0f3", surfacePressed: "#e5e5ea",
		text: "#1c1c1e", textMuted: "#6e6e76",
		accent: "#1c1c1e", accentHover: "#333336", accentPressed: "#101012", accentText: "#ffffff",
		warning: "#a8710f", danger: "#c0392b", success: "#2f7d4f",
		stage: "#e6e6ea",
		hair:  ui.RGBA(0, 0, 0, 0.09),
		sel:   ui.RGBA(0, 0, 0, 0.05),
		trkbg: ui.RGBA(0, 0, 0, 0.18),
		tick:  ui.Hex("#1c1c1e"),
		wm:    0.10,
		light: true,
	},
	// The three colour looks dye the whole window, not one strip. Every dark
	// surface — canvas, panels, hover, selection, the recessed stage — sits on
	// one hue and is separated by brightness alone. That is the difference
	// between a theme and a stain: a hue mixed with neutral grey goes muddy
	// (cinnabar into liver, gold into khaki), while a hue stepped in luminance
	// with its own chroma reads as lacquer. So the ramps below are generated,
	// not eyeballed: one hue per look, chroma held near constant, lightness
	// climbing bg → surface → hover → pressed.
	//
	// 朱漆: 朱红 controls on an oxblood lacquer. The name is the look, not the
	// pigment the row was first named after — the frame no longer carries the
	// bright cinnabar it had when this look was called 中国红. A deep wine
	// (#5e1a1c) closes the window instead: a 50px strip can hold a real
	// red, but the moment that red is pushed to full strength the frame stops
	// closing the window and starts sitting on top of it like a sticker. So the
	// pigment is spent on the controls, and the frame only carries its memory.
	"red": {
		bg: "#331114", surface: "#3d161a", surfaceHover: "#4a2024", surfacePressed: "#572a2f",
		text: "#f9eef0", textMuted: "#c2a4a6",
		accent: "#e0392f", accentHover: "#f04a3d", accentPressed: "#c42f26", accentText: "#ffffff",
		warning: "#e8b44f", danger: "#ff9068", success: "#58c08d",
		bar: "#5e1a1c", stage: "#2a0c0f", colour: true,
		hair:  ui.RGBA(249, 238, 240, 0.10),
		sel:   ui.RGBA(224, 57, 47, 0.14),
		trkbg: ui.RGBA(255, 255, 255, 0.22),
		tick:  ui.Hex("#ffffff"),
		wm:    0.08,
	},
	// 黑金: gold on a warm near-black. Yellow cannot hold a large area — any
	// bronze panel light enough
	// to notice turns olive, and any olive panel reads as dirt, which six drafts
	// (烟熏棕 / 深琥珀 / 铂金 / 鎏金框 / 缃绢) all confirmed. So the body stays a
	// near-neutral warm near-black and the pigment is spent on gold alone: the
	// mark, the tab underline, the count, the selection wash, the played track.
	// Gold at full chroma against a body with almost none is the one arrangement
	// where it still looks like gold instead of mustard.
	"yellow": {
		bg: "#1c1813", surface: "#241f18", surfaceHover: "#2f2921", surfacePressed: "#3b342a",
		text: "#faf5e9", textMuted: "#b2a794",
		accent: "#eec257", accentHover: "#f9d26c", accentPressed: "#d6a93c", accentText: "#201705",
		warning: "#e8894f", danger: "#e8665c", success: "#58c08d",
		bar: "#262019", stage: "#17130e", colour: true,
		hair:  ui.RGBA(250, 245, 233, 0.10),
		sel:   ui.RGBA(238, 194, 87, 0.14),
		trkbg: ui.RGBA(255, 255, 255, 0.22),
		tick:  ui.Hex("#ffffff"),
		wm:    0.08,
	},
	// 松石: 松石绿 on deep jade. Green tolerates the most chroma of the three,
	// so its panels carry the clearest cast.
	"cyan": {
		bg: "#0b231c", surface: "#0e2b23", surfaceHover: "#153429", surfacePressed: "#1c4034",
		text: "#f0f8f5", textMuted: "#a6c0b8",
		accent: "#3ecfa0", accentHover: "#55dfb0", accentPressed: "#2fb287", accentText: "#04231a",
		warning: "#dfa94a", danger: "#e8837c", success: "#3ecfa0",
		bar: "#114034", stage: "#081a14", colour: true,
		hair:  ui.RGBA(240, 248, 245, 0.10),
		sel:   ui.RGBA(62, 207, 160, 0.14),
		trkbg: ui.RGBA(255, 255, 255, 0.22),
		tick:  ui.Hex("#ffffff"),
		wm:    0.08,
	},
	// 漆黑: the first draft's lacquer black — a warm near-black body with
	// old-gold controls. Where 黑金 keeps a neutral warm body, this one lets the
	// gold reach every surface: the hairlines, the track and the selection wash
	// all carry it, so the window reads as one lacquered object.
	"lacquer": {
		bg: "#0d0b08", surface: "#16110b", surfaceHover: "#221a10", surfacePressed: "#2b2114",
		text: "#f2ead8", textMuted: "#a8977b",
		accent: "#e8bd5f", accentHover: "#f6dc9a", accentPressed: "#d6a93c", accentText: "#201705",
		warning: "#e8b44f", danger: "#e8665c", success: "#58c08d",
		stage: "#070503", colour: true,
		hair:  ui.RGBA(232, 189, 95, 0.16),
		sel:   ui.RGBA(232, 189, 95, 0.10),
		trkbg: ui.RGBA(232, 189, 95, 0.20),
		tick:  ui.Hex("#f6dc9a"),
		wm:    0.08,
	},
	// 纸面: the first draft's paper — a warm cream window with bronze
	// controls, the light counterpart of 漆黑. Its stage is laid paper rather
	// than black, and its glass is a pane of cream, so an empty slot is furniture
	// in a warm room instead of a hole in a white page.
	"paper": {
		bg: "#f3ead8", surface: "#fbf5e8", surfaceHover: "#efe4cd", surfacePressed: "#e9dcc3",
		text: "#2a1e10", textMuted: "#6b5b43",
		accent: "#a9762a", accentHover: "#b9822e", accentPressed: "#8a5f1f", accentText: "#201509",
		warning: "#a8710f", danger: "#c0392b", success: "#2f7d4f",
		stage: "#e6dcc6",
		hair:  ui.RGBA(42, 30, 16, 0.16),
		sel:   ui.RGBA(169, 118, 42, 0.12),
		trkbg: ui.RGBA(42, 30, 16, 0.18),
		tick:  ui.Hex("#7a5518"),
		wm:    0.09,
		light: true,
	},
}

// stageFill is the wall behind an empty window. A colour look recesses the
// canvas into its own hue so the slot reads as that skin's room rather than a
// black rectangle sunk into a red frame; 浅色 lays paper down so a white window
// has no dead-black hole in it; 深色 keeps true black, which is what its canvas
// already is. 播放模式 and 全屏 drop the chrome, so they drop the room with it.
//
// Nothing that carries a picture ever uses this: see cellBed.
func (a *App) stageFill() ui.Color {
	if a.bareMode || a.gridFullScreen {
		return ui.Hex("#000000")
	}
	if l := lookFor(a.effectiveMode()); l.stage != "" {
		return ui.Hex(l.stage)
	}
	return ui.Hex("#000000")
}

// cellBed is the fill behind one window. A live picture keeps black in every
// appearance — a dyed or papered letterbox would stain the film it frames — and
// only a slot with nothing to show wears the skin's stage. The same colour backs
// the cell's outer box, because ui.Video handles a picture's aspect ratio inside
// its own element: leaving that box paper would put a pale bar around the film.
func (a *App) cellBed(cell *playerCell) ui.Color {
	if cell.state == cellPlaying && cell.video != nil {
		return ui.Hex("#000000")
	}
	return a.stageFill()
}

// cellShowsPicture reports whether the slot has an image under its overlay: a
// live frame, or the snapshot a stopped window keeps standing in for one. The
// overlay inks follow this, not the state alone — a paused file is still a
// picture, and so is a wall of stills.
func (a *App) cellShowsPicture(cell *playerCell) bool {
	if cell.state == cellPlaying && cell.video != nil {
		return true
	}
	return cell.snap != nil && cell.addr != ""
}

// stageInks is one window's overlay palette. Everything floating on a picture —
// the title band, the transport capsule, the switches — is light ink on dark
// glass; everything floating on 浅色's empty paper is dark ink on white glass.
// The two sets collapse into one on the dark and colour looks, where the stage
// is already dark.
type stageInks struct {
	ink, muted, dim, success, warning, danger ui.Color
	glass, hair, shadow                       ui.Color
}

func (a *App) inkSet(c *ui.Context, cell *playerCell) stageInks {
	p := colors(c)
	if a.cellShowsPicture(cell) {
		return stageInks{
			ink: p.stageInk, muted: p.stageMuted, dim: p.stageDim,
			success: p.stageSuccess, warning: p.stageWarning, danger: p.stageDanger,
			glass: p.glass, hair: c.Theme().Border, shadow: ui.RGBA(0, 0, 0, 0.5),
		}
	}
	return stageInks{
		ink: p.emptyInk, muted: p.emptyMuted, dim: p.emptyDim,
		success: p.emptySuccess, warning: p.emptyWarn, danger: p.emptyDanger,
		glass: p.emptyGlass, hair: c.Theme().Border, shadow: ui.RGBA(0, 0, 0, 0.16),
	}
}

// footChrome is the fill of the window's foot strip. Every column that reaches
// the bottom edge paints with it — the player's toolbar and the play list's
// counter — so one continuous band crosses the window instead of stopping at
// the wall's edge. The band separates from the stage by tone alone; the returned
// hair survives only for the play list's counter rule. The prototype keeps the
// foot on the panel surface in every appearance; only the title strip takes the
// frame colour, so the bottom stays as quiet as the wall above it.
func (a *App) footChrome(c *ui.Context) (fill, hair ui.Color) {
	t := c.Theme()
	return t.Surface, t.Border
}

// normalTheme canonicalizes a stored appearance name. The retired light/dark pair
// and 黑色 map onto the two looks that remain; an unknown name opens 深色. The
// colour looks stand for themselves.
func normalTheme(mode string) string {
	switch mode {
	case "cinema-light", "light":
		return "cinema-light"
	case "system":
		return "system"
	case "red", "yellow", "cyan", "lacquer", "paper":
		return mode
	}
	return "cinema"
}

// lookFor resolves the token set for an appearance.
func lookFor(mode string) look {
	if l, ok := looks[normalTheme(mode)]; ok {
		return l
	}
	return looks["cinema"]
}

// themeFor builds the MyGo theme for one appearance. The preferences store the
// mode, so a restart resolves to the same tokens before the first frame paints.
func themeFor(mode string) *ui.Theme {
	l := lookFor(mode)
	var t *ui.Theme
	if l.light {
		t = ui.LightTheme()
	} else {
		t = ui.DarkTheme()
	}
	t.Background = ui.Hex(l.bg)
	t.Surface = ui.Hex(l.surface)
	t.SurfaceHover = ui.Hex(l.surfaceHover)
	t.SurfacePressed = ui.Hex(l.surfacePressed)
	t.Text = ui.Hex(l.text)
	t.TextMuted = ui.Hex(l.textMuted)
	t.Accent = ui.Hex(l.accent)
	t.AccentHover = ui.Hex(l.accentHover)
	t.AccentPressed = ui.Hex(l.accentPressed)
	t.AccentText = ui.Hex(l.accentText)
	t.InactiveAccent = ui.Hex(l.accent)
	t.Danger = ui.Hex(l.danger)
	t.Warning = ui.Hex(l.warning)
	t.Success = ui.Hex(l.success)
	t.Selection = l.sel
	t.Focus = ui.Hex(l.accent)
	t.Inverse = ui.Hex(l.text)
	t.InverseText = ui.Hex(l.bg)
	t.Scrollbar = l.trkbg
	// The appearance is allowed to breathe: IINA's panels and controls are
	// rounded, and both forms keep that look.
	t.Radius = 10
	// Areas separate by tone, not by rules: the border pigment now belongs to
	// controls, drops and dialogs only, and the split divider keeps its own
	// green handle.
	t.Border = l.hair
	t.Spacing = 4
	t.FontSize = 14
	t.Font = "Microsoft YaHei"
	// Tips come up while the pointer is still on the way to a control: the
	// stock half-second read as nothing happening on this wall.
	t.TooltipDelay = 250 * time.Millisecond
	return t
}

// WindowBackground is the window's pre-paint color: the app sets it from the
// loaded preferences so opening the window never flashes MyGo's default gray.
// A following-system choice hands both colors to the platform.
func (a *App) WindowBackground() string {
	if a.themePref == "system" {
		return "light-dark(" + looks["cinema-light"].bg + ", " + looks["cinema"].bg + ")"
	}
	return lookFor(a.effectiveMode()).bg
}

// palette holds the semantic fills the prototype keeps in CSS variables beyond
// ui.Theme: badge tints, bar tracks and the video surfaces. The pictures always
// sit on a true black stage, as the prototype keeps it.
type palette struct {
	ink         ui.Color
	soft        ui.Color
	success     ui.Color
	successBg   ui.Color
	warning     ui.Color
	warningBg   ui.Color
	danger      ui.Color
	dangerBg    ui.Color
	neutralBg   ui.Color
	neutralInk  ui.Color
	surface2    ui.Color
	track       ui.Color
	dotOff      ui.Color
	activeCell  ui.Color
	liveTag     ui.Color
	placeholder ui.Color
	// Everything painted over a picture — cell names, the transport's figures,
	// the floating switches — sits on black in every appearance, so it cannot
	// borrow the panel inks: 浅色's dark text would vanish, and the neutral
	// blue-greys the player used to hard-code read as foreign parts under 朱漆
	// and 黑金. These carry the skin's own light inks instead.
	stageInk     ui.Color
	stageMuted   ui.Color
	stageDim     ui.Color
	stageSuccess ui.Color
	stageWarning ui.Color
	stageDanger  ui.Color
	// glass is the dark chrome that floats over the picture: the transport
	// capsule, the per-window switches. It takes the skin's canvas so the chrome
	// belongs to the same family as the panels behind it.
	glass ui.Color
	// The empty stage is not always black — 浅色 lays paper down — so the inks
	// that sit on an empty slot cannot be the ones that sit on a picture. These
	// are the same roles for that paper: dark marks, and a pane of white for the
	// transport instead of a pane of night. A slot showing a picture, a snapshot
	// included, keeps the stage inks above.
	emptyInk     ui.Color
	emptyMuted   ui.Color
	emptyDim     ui.Color
	emptyGlass   ui.Color
	emptyWarn    ui.Color
	emptyDanger  ui.Color
	emptySuccess ui.Color
	// wash is the accent at reading weight: the fill a selected row or an open
	// tab wears. A selection that fills with a solid hue is a block of paint;
	// the same hue at 14% is a light behind the text, which is how the system
	// selection reads on a dark canvas.
	wash ui.Color
}

func colors(c *ui.Context) palette {
	t := c.Theme()
	p := palette{
		ink:         t.Accent,
		soft:        t.Selection,
		success:     t.Success,
		warning:     t.Warning,
		danger:      t.Danger,
		neutralBg:   t.SurfacePressed,
		neutralInk:  t.TextMuted,
		surface2:    t.SurfaceHover,
		track:       t.Scrollbar,
		dotOff:      t.SurfacePressed,
		activeCell:  t.Accent,
		liveTag:     t.Danger,
		placeholder: t.TextMuted.Alpha(0.78),
		wash:        t.Selection,
	}
	if t.Dark {
		p.successBg = ui.Hex("#12291d")
		p.warningBg = ui.Hex("#2b2213")
		p.dangerBg = ui.Hex("#311821")
		p.stageInk = t.Text
		p.stageMuted = t.TextMuted
		p.stageDim = t.TextMuted.Alpha(0.62)
		p.stageSuccess = t.Success
		p.stageWarning = t.Warning
		p.stageDanger = t.Danger
		// The glass takes the panel surface, as the prototype's --mglass does, so
		// the capsule belongs to the same family as the chrome behind it.
		p.glass = t.Surface.Alpha(0.82)
		p.emptyInk, p.emptyMuted, p.emptyDim = p.stageInk, p.stageMuted, p.stageDim
		p.emptyGlass, p.emptyWarn, p.emptyDanger = p.glass, p.stageWarning, p.stageDanger
		p.emptySuccess = p.stageSuccess
		return p
	}
	p.successBg = ui.Hex("#e9f7ef")
	p.warningBg = ui.Hex("#fcf4e8")
	p.dangerBg = ui.Hex("#fcebed")
	// The light looks float a pane of their own surface over the picture — cream
	// on 纸面, white on 浅色 — with the window's dark inks on it, exactly as the
	// prototype's light dock reads over a film.
	p.stageInk = t.Text
	p.stageMuted = t.TextMuted
	p.stageDim = t.TextMuted.Alpha(0.62)
	p.stageSuccess = t.Success
	p.stageWarning = t.Warning
	p.stageDanger = t.Danger
	p.glass = t.Surface.Alpha(0.90)
	// The empty slot is paper here, so its marks are ink and its transport is a
	// pane of the surface rather than a pane of night.
	p.emptyInk = t.Text
	p.emptyMuted = t.TextMuted
	p.emptyDim = t.TextMuted.Alpha(0.62)
	p.emptyGlass = t.Surface.Alpha(0.94)
	p.emptyWarn = t.Warning
	p.emptyDanger = t.Danger
	p.emptySuccess = t.Success
	return p
}
