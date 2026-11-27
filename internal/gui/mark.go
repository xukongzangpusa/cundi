// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

// mark.svg is the 字轮 seed-syllable mark that stands behind a slot without a
// picture. It replaces the Cundi wordmark, so it is drawn the same way: a
// monochrome icon in the cell's text colour at a whisper of opacity, which
// keeps it a watermark on any theme instead of a coloured sticker. The file
// carries its own blue and the parser ignores it, as ui.Icon tints by text
// colour.
//
//go:embed mark.svg
var markSVG []byte

// mark is parsed once at start, the way icons.go parses its icon set.
var mark = ui.MustParseSVG(markSVG)
