// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package pull

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"

	"github.com/xukongzangpusa/cundi/pkg/crash"
)

// flvHeader is the 13-byte FLV file header: signature, version, audio+video
// flags, header size and the zero PreviousTagSize0. A node's pull session opens
// with this header; the puller answers the same canonical bytes so FFmpeg sees
// exactly one header whether or not the node sent one.
var flvHeader = []byte{'F', 'L', 'V', 0x01, 0x05, 0x00, 0x00, 0x00, 0x09, 0x00, 0x00, 0x00, 0x00}

// openFLV pulls http-flv with the desktop's own HTTP client and replays the body
// into the pipe. Going through net/http (instead of a library pull session) is what
// makes a 4xx/5xx answer visible: a refused token or expired address must be an
// error with a status, not the body bytes reaching FFmpeg as a demux failure.
func openFLV(ctx context.Context, rawURL string, o Options) (*Stream, error) {
	// The open is bounded by the caller's timeout, but the stream outlives it, so
	// the request runs on its own context that Close cancels.
	runCtx, cancel := context.WithCancel(context.Background())
	done := watchOpen(ctx, cancel)

	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: o.Timeout}).DialContext,
		TLSHandshakeTimeout:   o.Timeout,
		ResponseHeaderTimeout: o.Timeout,
		ForceAttemptHTTP2:     false,
	}
	client := &http.Client{Transport: tr}
	req, err := http.NewRequestWithContext(runCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		done()
		cancel()
		tr.CloseIdleConnections()
		return nil, fmt.Errorf("pull: fetch FLV failed: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		done()
		cancel()
		tr.CloseIdleConnections()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("pull: fetch FLV failed: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		done()
		_ = resp.Body.Close()
		cancel()
		tr.CloseIdleConnections()
		return nil, &StatusError{URL: rawURL, Code: resp.StatusCode, Status: resp.Status}
	}

	// The body opens with the node's FLV header; consuming it here keeps the
	// header count at one. The open watcher stays armed until the header is in:
	// a server that answers 200 then goes silent must hit the caller's timeout
	// instead of blocking this read forever.
	head := make([]byte, len(flvHeader))
	if _, err := io.ReadFull(resp.Body, head); err != nil {
		done()
		_ = resp.Body.Close()
		cancel()
		tr.CloseIdleConnections()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("pull: read FLV header failed: %w", err)
	}
	if string(head[:3]) != "FLV" {
		done()
		_ = resp.Body.Close()
		cancel()
		tr.CloseIdleConnections()
		return nil, fmt.Errorf("%w (HTTP-FLV address returned %q)", ErrBadStream, head[:3])
	}
	done()

	pr, pw := io.Pipe()
	st := newStream(ProtoFLV, "flv", pr)
	st.addCloser(func() {
		cancel()
		_ = resp.Body.Close()
		tr.CloseIdleConnections()
	})
	go func() {
		defer crash.Recover("pull.flv.read")
		defer pw.Close()
		if _, err := pw.Write(flvHeader); err != nil {
			return
		}
		// The read loop ends on a closed connection or a broken stream; closing
		// the writer turns that into the EOF FFmpeg expects instead of a hung
		// read, which is the signal the page reconnects on.
		_, _ = io.Copy(pw, resp.Body)
	}()
	return st, nil
}
