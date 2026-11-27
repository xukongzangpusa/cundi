// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"errors"
	"time"
)

// errStreamEnded is what a live cell reports when its decoder runs out of frames
// without an error: a pulled connection that dropped answers EOF, which would
// otherwise leave the last picture frozen on screen forever. The wording is
// resolved by message at display time, so it follows a language switch instead
// of freezing the one the process started in.
var errStreamEnded = errors.New("stream ended")

// reconnectDelay is how long to wait before attempt n (1-based): the configured
// minimum doubled per attempt, capped at the configured maximum. The doubling
// keeps a node that restarts quickly from being waited on for long, while the cap
// keeps a node that is gone from being retried in a tight loop.
func (a *App) reconnectDelay(attempt int) time.Duration {
	min := a.cfg.Player.ReconnectMin.D()
	limit := a.cfg.Player.ReconnectMax.D()
	if min <= 0 {
		min = time.Second
	}
	if limit < min {
		limit = min
	}
	d := min
	for i := 1; i < attempt && d < limit; i++ {
		d *= 2
		if d > limit {
			d = limit
		}
	}
	return d
}

// stablePlayReset is how long a stream must have played before its failure
// clears the backoff. A source that connects and drops at once must not reset
// the count on every open, or the cell re-pulls at reconnect_min forever
// instead of settling into the reconnect_max pace.
const stablePlayReset = 10 * time.Second

// retryable reports whether a live cell should try the same address again. The
// protocol was checked before the first attempt, so whatever the server answers
// afterwards — a 4xx refusal, a body that is not a stream, a dropped connection
// — the cell keeps retrying at the capped backoff: the address may be fixed on
// the server side at any time, and the wall must come back on its own. Only the
// operator's switch and a cancelled attempt end the retries.
func (a *App) retryable(err error) bool {
	return a.cfg.Player.Reconnect && !errors.Is(err, context.Canceled)
}
