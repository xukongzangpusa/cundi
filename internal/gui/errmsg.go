// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import "errors"

// message is the operator-facing sentence of a failure. Pull and player errors
// already carry a Chinese description, so a nil error simply has no sentence.
func message(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, errStreamEnded) {
		return T("msg.streamEnded")
	}
	return err.Error()
}
