// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"bytes"
	"encoding/binary"
)

// psmStart is the MPEG-PS Program Stream Map. GB28181 puts the real stream
// types (H.264/H.265/G.711/AAC) in it, so audio does not have to be guessed from
// the PES id alone.
var psmStart = []byte{0x00, 0x00, 0x01, 0xBC}

// inspectPS reads the stream's declarations and elementary streams: the codecs,
// whether a Program Stream Map exists, and whether video and audio are present.
// The findings let the event panel explain a silent or colour-striped picture.
func inspectPS(frames []playFrame) (video, audio string, hasPSM, hasVideo, hasAudio bool) {
	buf := make([]byte, 0, 256<<10)
	remaining := codecScanBudget
	for _, f := range frames {
		p := f.payload
		if f.skip > 0 && f.skip < len(p) {
			p = p[f.skip:]
		}
		if remaining <= 0 {
			break
		}
		if len(p) > remaining {
			p = p[:remaining]
		}
		buf = append(buf, p...)
		remaining -= len(p)
	}

	for i := 0; ; {
		at := bytes.Index(buf[i:], psmStart)
		if at < 0 {
			break
		}
		at += i
		if v, a, ok := parsePSM(buf, at); ok {
			hasPSM = true
			if v != "" {
				video = v
				hasVideo = true
			}
			if a != "" {
				audio = a
				hasAudio = true
			}
		}
		i = at + 4
	}

	if pesVideo, pesAudio := scanPES(buf); pesVideo || pesAudio {
		hasVideo = hasVideo || pesVideo
		hasAudio = hasAudio || pesAudio
	}
	if !hasVideo && !hasAudio {
		// A PSM that declares only unsupported stream types still proves the
		// stream is there; the picture is what decides playability.
		hasVideo = video != ""
		hasAudio = audio != ""
	}
	if video == "" && hasVideo {
		video = scanNAL(buf)
	}
	return video, audio, hasPSM, hasVideo, hasAudio
}

// parsePSM reads one Program Stream Map at at: version flags, the program
// stream info it may carry, then the elementary stream entries.
func parsePSM(buf []byte, at int) (video, audio string, ok bool) {
	if at+6 > len(buf) {
		return "", "", false
	}
	length := int(binary.BigEndian.Uint16(buf[at+4 : at+6]))
	if length < 10 || at+6+length > len(buf) {
		return "", "", false
	}
	p := buf[at+6 : at+6+length]
	if len(p) < 6 {
		return "", "", false
	}
	psiLen := int(binary.BigEndian.Uint16(p[2:4]))
	off := 4 + psiLen
	if off+2 > len(p) {
		return "", "", false
	}
	mapLen := int(binary.BigEndian.Uint16(p[off : off+2]))
	off += 2
	end := off + mapLen
	if end > len(p) {
		end = len(p)
	}
	for off+4 <= end {
		streamType := p[off]
		infoLen := int(binary.BigEndian.Uint16(p[off+2 : off+4]))
		off += 4 + infoLen
		switch streamType {
		case 0x1B:
			video = "H.264"
		case 0x24:
			video = "H.265"
		case 0x90:
			audio = "G.711A"
		case 0x91:
			audio = "G.711U"
		case 0x0F:
			audio = "AAC"
		case 0x03, 0x04:
			audio = "MPEG Audio"
		}
	}
	return video, audio, true
}

// scanPES looks for PES headers of the video (0xE0-0xEF) and audio (0xC0-0xDF)
// ranges. The byte after the two length bytes carries the 0b10 marker, which
// keeps a chance start code inside compressed data from counting as a stream.
func scanPES(buf []byte) (hasVideo, hasAudio bool) {
	for i := 0; i+7 <= len(buf); i++ {
		if buf[i] != 0 || buf[i+1] != 0 || buf[i+2] != 1 {
			continue
		}
		if buf[i+6]&0xC0 != 0x80 {
			continue
		}
		id := buf[i+3]
		switch {
		case id >= 0xE0 && id <= 0xEF:
			hasVideo = true
		case id >= 0xC0 && id <= 0xDF:
			hasAudio = true
		}
	}
	return hasVideo, hasAudio
}

// scanNAL names the video codec from the parameter sets when the PS carries no
// Program Stream Map.
func scanNAL(buf []byte) string {
	for i := 0; i+5 < len(buf); i++ {
		if buf[i] != 0 || buf[i+1] != 0 || buf[i+2] != 1 {
			continue
		}
		nal := buf[i+3]
		if nal&0x80 != 0 {
			continue
		}
		switch nal {
		case 0x67, 0x68, 0x65, 0x61:
			return "H.264"
		}
		switch (nal >> 1) & 0x3F {
		case 32, 33, 34:
			return "H.265"
		}
	}
	return ""
}
