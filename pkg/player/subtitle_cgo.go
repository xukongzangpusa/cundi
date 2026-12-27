// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package player

/*
#cgo pkg-config: libavcodec libavformat libavutil
#include <stdlib.h>
#include <stdint.h>
#include "subtitle_decode.h"
*/
import "C"

import (
	"fmt"
	"image"
	"time"
	"unsafe"

	"github.com/asticode/go-astiav"
)

// subFrame is one decoded AVSubtitle rect, already converted to Go values.
// Times are relative to the packet PTS, as FFmpeg reports them.
type subFrame struct {
	isBitmap   bool
	x, y, w, h int
	start, end time.Duration
	text       string
	rgba       *image.RGBA
}

func cU8(b []byte) *C.uint8_t {
	if len(b) == 0 {
		return nil
	}
	return (*C.uint8_t)(unsafe.Pointer(&b[0]))
}

// decodeSubtitlePacket decodes one subtitle packet with FFmpeg's native
// subtitle decoders. No network access is involved: the caller already demuxed
// a local file.
func decodeSubtitlePacket(codecID astiav.CodecID, extra []byte, width, height int, data []byte, ptsUS int64, durationMS int64) ([]subFrame, error) {
	var out C.cundi_sub_output
	rc := C.cundi_decode_subtitle(
		C.int(codecID), cU8(extra), C.int(len(extra)),
		C.int(width), C.int(height),
		cU8(data), C.int(len(data)), C.int64_t(ptsUS), C.int(durationMS), &out,
	)
	if rc < 0 {
		return nil, fmt.Errorf("player: subtitle decode failed (%d)", int(rc))
	}
	defer C.cundi_free_subtitle_output(&out)
	if out.count <= 0 {
		return nil, nil
	}
	frames := make([]subFrame, 0, int(out.count))
	raw := unsafe.Slice(out.frames, int(out.count))
	for _, f := range raw {
		sf := subFrame{
			isBitmap: f.is_bitmap != 0,
			x:        int(f.x),
			y:        int(f.y),
			w:        int(f.w),
			h:        int(f.h),
			start:    time.Duration(f.start_ms) * time.Millisecond,
			end:      time.Duration(f.end_ms) * time.Millisecond,
		}
		if sf.isBitmap {
			if f.rgba != nil && f.rgba_len > 0 && sf.w > 0 && sf.h > 0 {
				pix := C.GoBytes(unsafe.Pointer(f.rgba), f.rgba_len)
				sf.rgba = &image.RGBA{
					Pix:    pix,
					Stride: sf.w * 4,
					Rect:   image.Rect(0, 0, sf.w, sf.h),
				}
			}
		} else if f.text != nil {
			sf.text = C.GoString(f.text)
		}
		if sf.isBitmap && sf.rgba == nil {
			continue
		}
		if !sf.isBitmap && sf.text == "" {
			continue
		}
		frames = append(frames, sf)
	}
	return frames, nil
}
