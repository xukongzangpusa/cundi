// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package player

import (
	"encoding/binary"
	"testing"

	"github.com/asticode/go-astiav"
)

func avccPacket(nalus ...[]byte) []byte {
	var out []byte
	for _, n := range nalus {
		out = binary.BigEndian.AppendUint32(out, uint32(len(n)))
		out = append(out, n...)
	}
	return out
}

func annexbPacket(nalus ...[]byte) []byte {
	var out []byte
	for _, n := range nalus {
		out = append(out, 0, 0, 0, 1)
		out = append(out, n...)
	}
	return out
}

func TestPicturelessPacket(t *testing.T) {
	cases := []struct {
		name  string
		data  []byte
		codec astiav.CodecID
		want  bool
	}{
		{"h264 SEI only (EasyGBS 9-byte AU)", avccPacket([]byte{0x06, 0xe5, 0x01, 0x7a, 0x80}), astiav.CodecIDH264, true},
		{"h264 AUD only", avccPacket([]byte{0x09, 0xf0}), astiav.CodecIDH264, true},
		{"h264 SEI + slice", avccPacket([]byte{0x06, 0xe5, 0x01}, []byte{0x65, 0xaa}), astiav.CodecIDH264, false},
		{"h264 slice only", avccPacket([]byte{0x41, 0xaa}), astiav.CodecIDH264, false},
		{"h264 SPS kept", avccPacket([]byte{0x67, 0x42}), astiav.CodecIDH264, false},
		{"h264 annexb SEI only", annexbPacket([]byte{0x06, 0xe5, 0x01}), astiav.CodecIDH264, true},
		{"h264 annexb SEI + IDR", annexbPacket([]byte{0x06, 0xe5}, []byte{0x65, 0xaa}), astiav.CodecIDH264, false},
		{"h265 suffix SEI only", avccPacket([]byte{0x4e, 0x01}), astiav.CodecIDH265, true},
		{"h265 slice kept", avccPacket([]byte{0x26, 0x01}), astiav.CodecIDH265, false},
		{"garbage kept", []byte{0x01, 0x02, 0x03}, astiav.CodecIDH264, false},
		{"empty kept", nil, astiav.CodecIDH264, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := picturelessPacket(tc.data, tc.codec); got != tc.want {
				t.Errorf("picturelessPacket = %v, want %v", got, tc.want)
			}
		})
	}
}
