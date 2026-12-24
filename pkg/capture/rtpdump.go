// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// parseRTPDump reads the Wireshark "RTPDump" export: a text magic line, a
// 16-byte binary header, then records of (total length, payload length, offset,
// RTP bytes). The payload is a complete RTP packet, so each record skips the
// link/IP/UDP layers entirely.
func parseRTPDump(data []byte, info *Info) ([]record, error) {
	lineEnd := bytes.IndexByte(data, '\n')
	if lineEnd < 0 || !bytes.HasPrefix(data, []byte("#!rtpplay")) {
		return nil, ErrNotCapture
	}
	off := lineEnd + 1
	if off+16 > len(data) {
		return nil, fmt.Errorf("%w: rtpdump header incomplete", ErrMalformed)
	}
	off += 16

	var records []record
	for {
		if off == len(data) {
			break
		}
		if off+8 > len(data) {
			info.Problems = append(info.Problems, Problem{
				Level: LevelWarn, Code: CodeTruncated, Args: []any{len(data) - off},
			})
			break
		}
		plen := int(binary.BigEndian.Uint16(data[off+2 : off+4]))
		off += 8
		if plen < 0 || off+plen > len(data) {
			info.Problems = append(info.Problems, Problem{
				Level: LevelWarn, Code: CodeTruncated, Args: []any{len(data) - off},
			})
			break
		}
		if plen > 0 {
			records = append(records, record{rawRTP: true, frame: data[off : off+plen]})
		}
		off += plen
	}
	return records, nil
}
