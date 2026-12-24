// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package pull

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/xukongzangpusa/cundi/pkg/crash"
)

const (
	wsOpContinuation = 0x0
	wsOpText         = 0x1
	wsOpBinary       = 0x2
	wsOpClose        = 0x8
	wsOpPing         = 0x9
	wsOpPong         = 0xA

	wsAcceptGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	// wsMaxFrame caps one frame so a broken peer cannot make the desktop
	// allocate unbounded memory.
	wsMaxFrame = 16 << 20
)

// wsConn is an upgraded WebSocket connection plus the buffered reader the
// handshake response left behind. buf is readFrame's reuse buffer: a live
// channel sends 25-30 tags a second, so allocating one payload per frame is the
// only per-frame allocation on the whole pull path.
type wsConn struct {
	net.Conn
	br  *bufio.Reader
	buf []byte
	// hdr holds the fixed part of a frame header (2 + 8 extended length + 4
	// mask) so reading it does not make a stack array escape through io.Reader.
	hdr [14]byte
}

// openWSFLV pulls ws-flv. The shared library ships the WebSocket server side but
// no client, so the handshake and framing live here; everything after the upgrade is plain
// FLV bytes, which the player already understands.
func openWSFLV(ctx context.Context, rawURL string, o Options) (*Stream, error) {
	conn, err := dialWS(ctx, rawURL, o.Timeout)
	if err != nil {
		return nil, fmt.Errorf("pull: connect WS-FLV failed: %w", err)
	}
	pr, pw := io.Pipe()
	st := newStream(ProtoWSFLV, "flv", pr)
	st.addCloser(func() { _ = conn.Close() })

	go func() {
		defer crash.Recover("pull.wsflv.read")
		defer pw.Close()
		// The WS-FLV server sends the 13-byte FLV header as its own first
		// frame. A peer that starts straight with tags gets one written here, so
		// FFmpeg always sees exactly one header: a second "FLV" magic would be
		// read as a tag type and the demuxer would fail.
		headered := false
		write := func(payload []byte) bool {
			if !headered {
				headered = true
				if len(payload) < 3 || string(payload[:3]) != "FLV" {
					if _, err := pw.Write(flvHeader); err != nil {
						return false
					}
				}
			}
			_, err := pw.Write(payload)
			return err == nil
		}
		for {
			op, payload, err := conn.readFrame()
			if err != nil {
				return
			}
			switch op {
			case wsOpText, wsOpBinary, wsOpContinuation:
				if !write(payload) {
					return
				}
			case wsOpPing:
				if err := writeWSFrame(conn.Conn, wsOpPong, payload); err != nil {
					return
				}
			case wsOpClose:
				// RFC 6455 wants the close frame echoed; a server that waits for
				// the reply holds the connection open until its own timeout.
				_ = writeWSFrame(conn.Conn, wsOpClose, nil)
				return
			}
		}
	}()
	return st, nil
}

// dialWS performs the HTTP Upgrade handshake and returns the raw connection.
func dialWS(ctx context.Context, rawURL string, timeout time.Duration) (*wsConn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "ws" && u.Scheme != "wss" {
		return nil, fmt.Errorf("not a WebSocket address: %s", u.Scheme)
	}
	host := u.Host
	if u.Port() == "" {
		if u.Scheme == "wss" {
			host = net.JoinHostPort(u.Hostname(), "443")
		} else {
			host = net.JoinHostPort(u.Hostname(), "80")
		}
	}

	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", host)
	if err != nil {
		return nil, err
	}
	if u.Scheme == "wss" {
		// Verify the certificate: the demo servers present a public chain, and a
		// silently unverified TLS connection hides a real man-in-the-middle.
		tc := tls.Client(conn, &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12})
		if err := tc.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return nil, err
		}
		conn = tc
	}
	// A peer that accepts the TCP connection but never answers the upgrade must
	// not hold the cell forever.
	_ = conn.SetDeadline(time.Now().Add(timeout))
	defer conn.SetDeadline(time.Time{})

	keyBytes := make([]byte, 16)
	if _, err := rand.Read(keyBytes); err != nil {
		_ = conn.Close()
		return nil, err
	}
	key := base64.StdEncoding.EncodeToString(keyBytes)
	path := u.RequestURI()
	if path == "" {
		path = "/"
	}
	req := "GET " + path + " HTTP/1.1\r\n" +
		"Host: " + u.Host + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\n" +
		"Sec-WebSocket-Version: 13\r\n\r\n"
	if _, err := io.WriteString(conn, req); err != nil {
		_ = conn.Close()
		return nil, err
	}

	br := bufio.NewReaderSize(conn, 32*1024)
	tp := textproto.NewReader(br)
	status, err := tp.ReadLine()
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if wsStatusCode(status) != http.StatusSwitchingProtocols {
		_ = conn.Close()
		// A refused upgrade is an HTTP answer: 4xx keeps its meaning here (a bad
		// address or token), so it must not start a reconnect loop.
		return nil, &StatusError{URL: rawURL, Code: wsStatusCode(status), Status: status}
	}
	headers, err := tp.ReadMIMEHeader()
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	want := wsAccept(key)
	if got := headers.Get("Sec-WebSocket-Accept"); got != want {
		_ = conn.Close()
		return nil, errors.New("WebSocket handshake validation failed")
	}
	if !strings.EqualFold(headers.Get("Upgrade"), "websocket") {
		_ = conn.Close()
		return nil, errors.New("WebSocket response missing Upgrade header")
	}
	return &wsConn{Conn: conn, br: br}, nil
}

func wsAccept(key string) string {
	sum := sha1.Sum([]byte(key + wsAcceptGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// wsStatusCode reads the numeric status out of a "HTTP/1.1 401 Unauthorized"
// line, or 0 when the peer answered something else entirely.
func wsStatusCode(statusLine string) int {
	fields := strings.Fields(statusLine)
	if len(fields) < 2 {
		return 0
	}
	n, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0
	}
	return n
}

// readFrame reads one frame into the connection's buffer. Servers must not
// mask, but unmasking a masked frame costs nothing and makes the reader
// tolerant of odd peers. The payload stays valid only until the next call; the
// only caller writes it into an io.Pipe, whose Write does not return until the
// reader has taken the bytes, so nothing else can observe the reuse.
func (c *wsConn) readFrame() (byte, []byte, error) {
	br := c.br
	if _, err := io.ReadFull(br, c.hdr[:2]); err != nil {
		return 0, nil, err
	}
	op := c.hdr[0] & 0x0F
	masked := c.hdr[1]&0x80 != 0
	n := uint64(c.hdr[1] & 0x7F)
	switch n {
	case 126:
		ext := c.hdr[2:4]
		if _, err := io.ReadFull(br, ext); err != nil {
			return 0, nil, err
		}
		n = uint64(binary.BigEndian.Uint16(ext))
	case 127:
		ext := c.hdr[2:10]
		if _, err := io.ReadFull(br, ext); err != nil {
			return 0, nil, err
		}
		n = binary.BigEndian.Uint64(ext)
	}
	if n > wsMaxFrame {
		return 0, nil, fmt.Errorf("WebSocket frame too large: %d", n)
	}
	var mask []byte
	if masked {
		mask = c.hdr[10:14]
		if _, err := io.ReadFull(br, mask); err != nil {
			return 0, nil, err
		}
	}
	size := int(n)
	if cap(c.buf) < size {
		// Grow to the frame size and keep it: a stream's tags stay the same
		// order of magnitude, so this happens a handful of times per stream.
		c.buf = make([]byte, size)
	}
	payload := c.buf[:size]
	if _, err := io.ReadFull(br, payload); err != nil {
		return 0, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return op, payload, nil
}

// writeWSFrame sends one masked client frame; only pongs and closes are needed.
func writeWSFrame(w io.Writer, opcode byte, payload []byte) error {
	head := []byte{0x80 | opcode}
	n := len(payload)
	switch {
	case n < 126:
		head = append(head, 0x80|byte(n))
	case n <= 0xFFFF:
		head = append(head, 0x80|126, byte(n>>8), byte(n))
	default:
		head = append(head, 0x80|127, 0, 0, 0, 0, byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
	}
	// RFC 6455 requires an unpredictable mask per frame; a fixed one lets a
	// hostile proxy cache-poison the stream.
	var mask [4]byte
	if _, err := rand.Read(mask[:]); err != nil {
		return err
	}
	head = append(head, mask[:]...)
	masked := make([]byte, n)
	for i := range payload {
		masked[i] = payload[i] ^ mask[i%4]
	}
	_, err := w.Write(append(head, masked...))
	return err
}
