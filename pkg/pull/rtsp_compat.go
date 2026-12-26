// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package pull

import (
	"strings"

	"github.com/bluenviron/gortsplib/v5/pkg/base"
)

// normalizeRTSPResponse repairs non-standard Transport headers sent by some
// NVRs before gortsplib parses them. Puwell/Dahua devices answer SETUP with
// "RTP/AVP/TCP;unicast;interleaved=0-1;mode=PLAY,ssrc=FFFFCCCC", using a comma
// between parameters that RTSP separates with semicolons. gortsplib splits on
// ';' only, so the trailing ",ssrc=..." becomes part of the mode value and
// SETUP fails with "invalid transport mode: 'play,ssrc=ffffcccc'".
func normalizeRTSPResponse(res *base.Response) {
	hdr := res.Header["Transport"]
	if len(hdr) == 0 {
		return
	}
	fixed := make(base.HeaderValue, len(hdr))
	for i, v := range hdr {
		fixed[i] = normalizeRTSPTransport(v)
	}
	res.Header["Transport"] = fixed
}

func normalizeRTSPTransport(v string) string {
	if !strings.Contains(v, ",") {
		return v
	}
	parts := strings.Split(v, ";")
	for i, part := range parts {
		if !strings.Contains(part, ",") {
			continue
		}
		var b strings.Builder
		b.Grow(len(part))
		for j := 0; j < len(part); {
			if part[j] == ',' {
				// A comma followed by "<key>=" is a misplaced parameter
				// separator, not a list of alternative transport specs.
				k := j + 1
				for k < len(part) && part[k] != '=' && part[k] != ',' && part[k] != ';' {
					k++
				}
				if k < len(part) && part[k] == '=' {
					b.WriteByte(';')
					j++
					continue
				}
			}
			b.WriteByte(part[j])
			j++
		}
		parts[i] = b.String()
	}
	return strings.Join(parts, ";")
}
