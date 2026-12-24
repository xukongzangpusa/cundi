// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package pull

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xukongzangpusa/cundi/internal/player"
)

// TestWHEPLiveDecodes is the end-to-end check for a real WHEP endpoint: pion
// negotiates the session, the RTP becomes FLV, and FFmpeg decodes pictures from
// it. It needs the network, so it only runs when CUNDI_WHEP_URLS names one or
// more comma-separated addresses.
func TestWHEPLiveDecodes(t *testing.T) {
	raw := strings.TrimSpace(os.Getenv("CUNDI_WHEP_URLS"))
	if raw == "" {
		t.Skip("set CUNDI_WHEP_URLS to run the live WHEP check")
	}
	for _, addr := range strings.Split(raw, ",") {
		addr = strings.TrimSpace(addr)
		if addr == "" {
			continue
		}
		addr := addr
		t.Run(addr, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()

			start := time.Now()
			st, err := Open(ctx, addr, WithTimeout(15*time.Second))
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			t.Logf("signaling took %s", time.Since(start))
			if st.Protocol() != ProtoWebRTC || st.Format() != "flv" {
				t.Fatalf("protocol/format = %q/%q, want webrtc/flv", st.Protocol(), st.Format())
			}
			ps, err := player.OpenSource(ctx, st, st.Format(), player.WithTimeout(15*time.Second), player.WithLowLatency())
			if err != nil {
				t.Fatalf("OpenSource: %v", err)
			}
			t.Logf("first frame open took %s", time.Since(start))
			defer func() { _ = ps.Close() }()

			frames := 0
			for frames < 5 {
				if _, err := ps.Next(); err != nil {
					t.Fatalf("frame %d: %v", frames, err)
				}
				frames++
			}
		})
	}
}
