// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"bytes"
	"encoding/binary"
)

// The Sugar media server's own dump, written by the /api/ctrl/rtp_dump endpoint,
// is not a link-layer capture: it frames a session's packets in fixed headers
// instead of Ethernet/IP/UDP. A header is 24 bytes - version, message type, body
// length, a wall-clock timestamp and the "LALD" tag - followed by the body.
//
// Type 49 is the file header (the writer's name); the media is written as type 1
// (PsRtpData), whose body is one complete RTP packet exactly as it arrived on the
// wire. Reading those bodies back yields the same RTP packets the pcap and
// Wireshark readers produce, so the rest of the package - PS detection, mid-stream
// trimming, key-frame seek and the findings report - treats them identically.
const (
	sugarHeaderLen = 24
	sugarTag       = "LALD"
	// Message types this reader understands. The remaining types (an SDP body, a
	// customize-pub access unit, an audio config) carry no RTP packet and are
	// skipped: their bytes are not what a PS demuxer can play.
	sugarTypePsRtp   = 1  // DumpTypePsRtpData
	sugarTypeRtspRtp = 17 // DumpTypeRtspRtpData
)

// isSugarDump reports whether data opens with a Sugar dump header record. The
// "LALD" tag ends every 24-byte header, so it sits at byte 20 of the file; the
// version that precedes it is a small ordinal, which a pcap or pcapng magic at
// the same place never forms.
func isSugarDump(data []byte) bool {
	if len(data) < sugarHeaderLen || !bytes.Equal(data[20:24], []byte(sugarTag)) {
		return false
	}
	ver := binary.BigEndian.Uint32(data[0:4])
	return ver >= 1 && ver <= 1000
}

// parseSugarDump walks the header/body records and returns one raw-RTP record per
// media message. A body that runs past the file, or a header whose tag is not
// "LALD", means the write was cut short; the bytes read so far are still played
// and the truncation is reported so the event panel can say the recording is
// incomplete rather than leaving a silent window.
func parseSugarDump(data []byte, info *Info) ([]record, error) {
	var records []record
	for off := 0; off < len(data); {
		if off+sugarHeaderLen > len(data) {
			info.Problems = append(info.Problems, Problem{
				Level: LevelWarn, Code: CodeTruncated, Args: []any{len(data) - off},
			})
			break
		}
		if !bytes.Equal(data[off+20:off+24], []byte(sugarTag)) {
			info.Problems = append(info.Problems, Problem{
				Level: LevelWarn, Code: CodeTruncated, Args: []any{len(data) - off},
			})
			break
		}
		typ := binary.BigEndian.Uint32(data[off+4 : off+8])
		bodyLen := int(binary.BigEndian.Uint32(data[off+8 : off+12]))
		bodyStart := off + sugarHeaderLen
		if bodyLen < 0 || bodyStart+bodyLen > len(data) {
			info.Problems = append(info.Problems, Problem{
				Level: LevelWarn, Code: CodeTruncated, Args: []any{len(data) - bodyStart},
			})
			break
		}
		if typ == sugarTypePsRtp || typ == sugarTypeRtspRtp {
			// Header timestamp is the wall clock in milliseconds. It is what
			// tells a dump that arrived at real-time pace from one whose media
			// clock runs slower than the wire, so it feeds the wall-span check.
			ts := binary.BigEndian.Uint64(data[off+12 : off+20])
			rec := record{rawRTP: true, frame: data[bodyStart : bodyStart+bodyLen]}
			if ts != 0 {
				rec.wall, rec.hasWall = int64(ts)*1000, true
			}
			records = append(records, rec)
		}
		off = bodyStart + bodyLen
	}
	return records, nil
}
