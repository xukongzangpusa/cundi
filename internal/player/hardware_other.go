// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

//go:build !windows

package player

import "github.com/asticode/go-astiav"

// hardwareDeviceTypes is the preference order off Windows: VAAPI covers Intel
// and AMD on Linux, VDPAU the older NVIDIA path. Elsewhere neither device can be
// created and decoding stays on the CPU, which is the same fallback a Windows
// machine without a usable driver takes.
var hardwareDeviceTypes = []astiav.HardwareDeviceType{
	astiav.HardwareDeviceTypeVAAPI,
	astiav.HardwareDeviceTypeVDPAU,
}
