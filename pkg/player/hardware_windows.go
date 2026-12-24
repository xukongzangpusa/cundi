// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

//go:build windows

package player

import "github.com/asticode/go-astiav"

// hardwareDeviceTypes is the preference order: D3D11VA drives current drivers,
// DXVA2 the older Windows drivers that never got a D3D11 decode path. The first
// one whose device can be created wins; a machine with neither simply decodes on
// the CPU.
var hardwareDeviceTypes = []astiav.HardwareDeviceType{
	astiav.HardwareDeviceTypeD3D11VA,
	astiav.HardwareDeviceTypeDXVA2,
}
