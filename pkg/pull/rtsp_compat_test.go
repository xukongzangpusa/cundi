// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package pull

import (
	"testing"

	"github.com/bluenviron/gortsplib/v5/pkg/base"
	"github.com/bluenviron/gortsplib/v5/pkg/headers"
)

func TestNormalizeRTSPTransport(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		want  string
		parse bool
	}{
		{
			name:  "puwell comma between mode and ssrc",
			in:    "RTP/AVP/TCP;unicast;interleaved=0-1;mode=PLAY,ssrc=FFFFCCCC",
			want:  "RTP/AVP/TCP;unicast;interleaved=0-1;mode=PLAY;ssrc=FFFFCCCC",
			parse: true,
		},
		{
			name:  "lowercase record with extra comma pair",
			in:    "RTP/AVP/TCP;unicast;interleaved=2-3;mode=record,ssrc=00000001,source=192.168.1.2",
			want:  "RTP/AVP/TCP;unicast;interleaved=2-3;mode=record;ssrc=00000001;source=192.168.1.2",
			parse: true,
		},
		{
			name:  "standard header unchanged",
			in:    "RTP/AVP/TCP;unicast;interleaved=0-1;mode=play;ssrc=FFFFCCCC",
			want:  "RTP/AVP/TCP;unicast;interleaved=0-1;mode=play;ssrc=FFFFCCCC",
			parse: true,
		},
		{
			name: "multiple transport specs left untouched",
			in:   "RTP/AVP;unicast;client_port=8000-8001,RTP/AVP/TCP;unicast;interleaved=0-1",
			want: "RTP/AVP;unicast;client_port=8000-8001,RTP/AVP/TCP;unicast;interleaved=0-1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeRTSPTransport(tc.in)
			if got != tc.want {
				t.Fatalf("normalizeRTSPTransport(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if !tc.parse {
				return
			}
			var th headers.Transport
			if err := th.Unmarshal(base.HeaderValue{got}); err != nil {
				t.Fatalf("gortsplib cannot parse normalized header %q: %v", got, err)
			}
		})
	}
}

func TestNormalizeRTSPResponse(t *testing.T) {
	res := &base.Response{
		StatusCode: base.StatusOK,
		Header: base.Header{
			"Transport": base.HeaderValue{"RTP/AVP/TCP;unicast;interleaved=0-1;mode=PLAY,ssrc=FFFFCCCC"},
			"Session":   base.HeaderValue{"3025028080;timeout=60"},
		},
	}
	normalizeRTSPResponse(res)

	var th headers.Transport
	if err := th.Unmarshal(res.Header["Transport"]); err != nil {
		t.Fatalf("Transport still invalid: %v", err)
	}
	if th.Protocol != headers.TransportProtocolTCP || th.InterleavedIDs == nil ||
		*th.InterleavedIDs != [2]int{0, 1} || th.Mode == nil || *th.Mode != headers.TransportModePlay ||
		th.SSRC == nil || *th.SSRC != 0xFFFFCCCC {
		t.Fatalf("unexpected parsed transport: %+v", th)
	}
	if res.Header["Session"][0] != "3025028080;timeout=60" {
		t.Fatalf("unrelated header changed: %v", res.Header["Session"])
	}

	// A response with no Transport header must be left alone.
	bare := &base.Response{StatusCode: base.StatusOK}
	normalizeRTSPResponse(bare)
	if len(bare.Header) != 0 {
		t.Fatalf("empty response gained headers: %v", bare.Header)
	}
}
