// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	_ "embed"
)

// icon.png is the 48px 准提镜 medallion handed to the shell via SetIcon, so the
// taskbar button and Alt-Tab carry the same mirror as the exe resource. The
// la 字轮 stays out of the shell: the window corner and the empty-slot watermark
// draw it straight from mark.svg. Both rasters come from cmd/cundi/icon-gen.mjs.
//
//go:embed icon.png
var appIconPNG []byte

// AppIcon returns the shell icon as the PNG bytes Window.SetIcon expects.
// The lacquer tile with its amber mirror reads on both light and dark taskbars.
func AppIcon() []byte { return appIconPNG }
