// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

//go:build !windows

package gui

import (
	"os"
	"strings"
)

// detectOSLang reports the interface language the OS runs in, from the usual
// locale environment variables: a Chinese locale reads as Chinese, anything
// else as English. It runs once per start, before the first frame.
func detectOSLang() lang {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		v := strings.TrimSpace(os.Getenv(k))
		if v == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(v), "zh") {
			return langZh
		}
		return langEn
	}
	return langEn
}
