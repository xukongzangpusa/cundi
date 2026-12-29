// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
// Package pull fetches a stream with the desktop's own Go network stack and
// hands FFmpeg a demuxable byte stream. FFmpeg never opens a URL itself: it only
// reads what this package writes, so every protocol lives here.
//
// http-flv reads the HTTP body directly, ws-flv needs a small WebSocket client
// because only the server side is commonly available, hls follows the media
// playlist and feeds the TS segments straight through, rtmp/rtsp reuse the Go
// stacks mediamtx is built on, and whep negotiates a WebRTC receive session with
// pion. The compressed frames of rtmp/rtsp/whep are repackaged into FLV. Each
// Stream closes its connection and every goroutine it started, which the
// 64-cell page depends on.
package pull

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/xukongzangpusa/cundi/pkg/crash"
)

// Protocol is the transport a stream address speaks.
type Protocol string

const (
	ProtoFLV     Protocol = "flv"
	ProtoWSFLV   Protocol = "ws-flv"
	ProtoHLS     Protocol = "hls"
	ProtoRTMP    Protocol = "rtmp"
	ProtoRTSP    Protocol = "rtsp"
	ProtoWebRTC  Protocol = "webrtc"
	ProtoGB28181 Protocol = "gb28181"
)

var (
	// ErrUnsupported marks a stream this release recognizes but cannot pull,
	// such as HLS packaged as fMP4.
	ErrUnsupported = errors.New("pull: protocol not supported")
	// ErrClosed is what reads answer once Close ran.
	ErrClosed = errors.New("pull: stream closed")
	// ErrBadStream marks an answer that can never become the stream asked for,
	// such as an HTML page served with 200 where FLV was expected. Retrying the
	// same address cannot fix it.
	ErrBadStream = errors.New("pull: server did not return a playable stream")
)

// StatusError is an HTTP answer that did not carry the stream. The status tells
// apart what the request can fix: 4xx names a bad address, token or expiry, so
// retrying hammers the node with the same refusal, while 5xx and throttling are
// the node being briefly unable to answer.
type StatusError struct {
	URL    string
	Code   int
	Status string
}

func (e *StatusError) Error() string {
	if e.URL == "" {
		return "server returned " + e.Status
	}
	return e.URL + " returned " + e.Status
}

// Permanent reports a refusal the same request cannot get past.
func (e *StatusError) Permanent() bool {
	return e.Code >= 400 && e.Code < 500 && e.Code != 408 && e.Code != 429
}

// watchOpen cancels run when the caller's context ends, until done is called
// once the open finished. A caller bounds an open with a timeout, but the stream
// it returns outlives that timeout: without done, everything opened here would
// be torn down the moment Open returns. done may be called more than once.
func watchOpen(ctx context.Context, cancel context.CancelFunc) (done func()) {
	finished := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer crash.Recover("pull.watchOpen")
		defer close(stopped)
		select {
		case <-ctx.Done():
			cancel()
		case <-finished:
		}
	}()
	// The returned function is safe to call twice and waits for the watcher to
	// leave: cancelling a request while the caller reaps the transport is the
	// same race the player had with its own watcher.
	var once sync.Once
	return func() {
		once.Do(func() {
			close(finished)
			<-stopped
		})
	}
}

// Detect answers which protocol an address speaks, or "" when the address says
// nothing about it. It only inspects the URL, never the network.
func Detect(rawURL string) Protocol {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "rtmp", "rtmps":
		return ProtoRTMP
	case "rtsp", "rtsps":
		return ProtoRTSP
	case "webrtc", "webrtcs":
		return ProtoWebRTC
	case "gb28181", "gb28181s":
		return ProtoGB28181
	case "ws", "wss":
		return ProtoWSFLV
	case "http", "https":
		path := strings.ToLower(u.Path)
		query := strings.ToLower(u.RawQuery)
		switch {
		case strings.HasSuffix(path, ".whep"):
			// EasyGBS also publishes its play endpoint as a plain HTTP address
			// whose path ends in .whep; the scheme only carries the signaling.
			return ProtoWebRTC
		case strings.HasSuffix(path, ".m3u8") || strings.Contains(query, ".m3u8"):
			return ProtoHLS
		case strings.HasSuffix(path, ".flv") || strings.Contains(query, ".flv"):
			return ProtoFLV
		}
	}
	return ""
}

// Supported reports whether this release can play the protocol.
func Supported(p Protocol) bool {
	return p == ProtoFLV || p == ProtoWSFLV || p == ProtoHLS ||
		p == ProtoRTMP || p == ProtoRTSP || p == ProtoWebRTC || p == ProtoGB28181
}

// Options tune a pull.
type Options struct {
	// Timeout bounds connecting, each playlist fetch and each segment read.
	Timeout time.Duration
	// RTSPTransport is the default RTP transport for RTSP(S) addresses: "tcp"
	// (interleaved) or "udp". An explicit "?transport=" on the address wins,
	// and rtsps:// always uses TCP. Empty means TCP.
	RTSPTransport string
}

// Option customizes a pull.
type Option func(*Options)

// WithTimeout bounds the pull's network operations.
func WithTimeout(d time.Duration) Option {
	return func(o *Options) { o.Timeout = d }
}

// WithRTSPTransport sets the default RTP transport for RTSP(S) streams. Only
// "tcp" and "udp" are recognized; an empty or unknown value leaves the TCP
// default intact. A per-address "?transport=" parameter still takes precedence.
func WithRTSPTransport(v string) Option {
	return func(o *Options) {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "udp":
			o.RTSPTransport = "udp"
		default:
			o.RTSPTransport = "tcp"
		}
	}
}

// Stream is an open pull. It is the io.ReadCloser player.OpenSource consumes and
// remembers which demuxer FFmpeg should use for it.
type Stream struct {
	proto  Protocol
	format string
	pr     *io.PipeReader

	mu      sync.Mutex
	closers []func()
	closed  bool
}

func newStream(proto Protocol, format string, pr *io.PipeReader) *Stream {
	return &Stream{proto: proto, format: format, pr: pr}
}

// Protocol is the transport this stream was opened with.
func (s *Stream) Protocol() Protocol { return s.proto }

// Format is the FFmpeg demuxer that understands the bytes Read yields.
func (s *Stream) Format() string { return s.format }

// Read hands the pulled bytes to FFmpeg.
func (s *Stream) Read(p []byte) (int, error) { return s.pr.Read(p) }

// Close stops the pull and releases its connection and goroutines. It is safe to
// call twice and from inside a read callback.
func (s *Stream) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	closers := s.closers
	s.closers = nil
	s.mu.Unlock()

	_ = s.pr.CloseWithError(ErrClosed)
	for _, fn := range closers {
		fn()
	}
	return nil
}

// addCloser registers a resource Close must release. Registers are made before
// the stream is handed to FFmpeg, so nothing can race with the first Close.
func (s *Stream) addCloser(fn func()) {
	s.mu.Lock()
	s.closers = append(s.closers, fn)
	s.mu.Unlock()
}

// Open starts pulling rawURL and returns a stream for player.OpenSource. It waits
// for the connection handshake so a bad address fails here instead of showing up
// later as a generic probe timeout.
func Open(ctx context.Context, rawURL string, opts ...Option) (*Stream, error) {
	o := Options{Timeout: 10 * time.Second}
	for _, opt := range opts {
		opt(&o)
	}
	if o.Timeout <= 0 {
		return nil, errors.New("pull: timeout must be positive")
	}
	switch p := Detect(rawURL); p {
	case ProtoFLV:
		return openFLV(ctx, rawURL, o)
	case ProtoWSFLV:
		return openWSFLV(ctx, rawURL, o)
	case ProtoHLS:
		return openHLS(ctx, rawURL, o)
	case ProtoRTMP:
		return openRTMP(ctx, rawURL, o)
	case ProtoRTSP:
		return openRTSP(ctx, rawURL, o)
	case ProtoWebRTC:
		return openWHEP(ctx, rawURL, o)
	case ProtoGB28181:
		return openGB28181(ctx, rawURL, o)
	default:
		return nil, fmt.Errorf("%w: cannot detect protocol from address: %s", ErrUnsupported, rawURL)
	}
}
