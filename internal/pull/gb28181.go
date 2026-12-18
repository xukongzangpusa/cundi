// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package pull

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/xukongzangpusa/cundi/internal/crash"
	"github.com/xukongzangpusa/cundi/internal/gbsip"
)

// openGB28181 invites a GB28181 device and replays the PS payloads it sends into
// the pipe, so FFmpeg demuxes MPEG-PS without knowing a SIP dialogue ran.
func openGB28181(ctx context.Context, rawURL string, o Options) (*Stream, error) {
	cfg, err := gbsip.ParseURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("pull: %w", err)
	}
	// A device answers an INVITE in a couple of seconds on a good network; the
	// open timeout may be shorter than that, so the dialogue gets its own floor.
	wait := o.Timeout
	if wait < 8*time.Second {
		wait = 8 * time.Second
	}
	ses, err := gbsip.Open(ctx, cfg, wait)
	if err != nil {
		return nil, fmt.Errorf("pull: %w", err)
	}

	pr, pw := io.Pipe()
	st := newStream(ProtoGB28181, ses.Format(), pr)
	st.addCloser(func() { _ = ses.Close() })
	go func() {
		defer crash.Recover("pull.gb28181.read")
		defer pw.Close()
		_, _ = io.Copy(pw, ses)
	}()
	return st, nil
}
