// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package pull

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xukongzangpusa/cundi/internal/player"
)

func TestDetect(t *testing.T) {
	cases := map[string]Protocol{
		"http://1.2.3.4:8080/live/channel.flv":           ProtoFLV,
		"https://node/live/channel.flv?token=1":          ProtoFLV,
		"http://node/live/channel.m3u8":                  ProtoHLS,
		"https://node/live/channel.m3u8?sign=abc":        ProtoHLS,
		"ws://node:8080/live/channel.flv":                ProtoWSFLV,
		"wss://node/live/channel.flv":                    ProtoWSFLV,
		"rtmp://node/live/channel":                       ProtoRTMP,
		"rtsp://node/live/channel":                       ProtoRTSP,
		"webrtc://node/live/channel":                     ProtoWebRTC,
		"webrtcs://node/live/channel.whep":               ProtoWebRTC,
		"https://node/live/channel.whep?expired=1":       ProtoWebRTC,
		"http://node/live/channel.whep":                  ProtoWebRTC,
		"gb28181://192.168.1.64:5060?device=1&channel=2": ProtoGB28181,
		"http://node/live/channel":                       "",
		"not a url":                                      "",
		"":                                               "",
	}
	for raw, want := range cases {
		if got := Detect(raw); got != want {
			t.Errorf("Detect(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestSupportedProtocols(t *testing.T) {
	for _, p := range []Protocol{ProtoFLV, ProtoWSFLV, ProtoHLS, ProtoRTMP, ProtoRTSP, ProtoWebRTC, ProtoGB28181} {
		if !Supported(p) {
			t.Errorf("Supported(%q) = false", p)
		}
	}
}

func TestOpenRejectsUnknownProtocols(t *testing.T) {
	if _, err := Open(context.Background(), "ftp://node/live/x"); err == nil {
		t.Error("Open(ftp) error = nil, want an unrecognized-protocol error")
	}
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestOpenFLV pulls a real FLV from a local HTTP server and checks the header
// the puller adds in front of the FLV tags.
func TestOpenFLV(t *testing.T) {
	body := readFixture(t, "av.flv")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/x-flv")
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	st, err := Open(context.Background(), srv.URL+"/live/channel.flv", WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	if st.Protocol() != ProtoFLV || st.Format() != "flv" {
		t.Fatalf("protocol/format = %q/%q", st.Protocol(), st.Format())
	}
	got, err := io.ReadAll(st)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.HasPrefix(got, flvHeader) {
		t.Fatalf("stream does not start with an FLV header: %x", got[:min(16, len(got))])
	}
	if len(got) < len(body)-13 {
		t.Fatalf("pulled %d bytes, want at least %d", len(got), len(body)-13)
	}
}

// TestOpenWSFLV runs the desktop's WebSocket client against a hand-rolled
// server; no ws-flv client library is available to test against. The test server sends the
// FLV header as its own first binary frame, so the client must forward it rather
// than prepend a second one.
func TestOpenWSFLV(t *testing.T) {
	payload := bytes.Repeat([]byte("ws-flv-payload."), 100)
	var gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		key := r.Header.Get("Sec-WebSocket-Key")
		if key == "" || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			t.Errorf("bad upgrade request: %+v", r.Header)
			return
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Error("response writer cannot hijack")
			return
		}
		conn, _, err := hj.Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\n"+
			"Upgrade: websocket\r\nConnection: Upgrade\r\n"+
			"Sec-WebSocket-Accept: "+wsAccept(key)+"\r\n\r\n")
		writeServerFrame(conn, wsOpBinary, flvHeader)
		// Split the tags over two frames to exercise reassembly.
		writeServerFrame(conn, wsOpBinary, payload[:len(payload)/2])
		writeServerFrame(conn, wsOpBinary, payload[len(payload)/2:])
		time.Sleep(50 * time.Millisecond)
	}))
	defer srv.Close()

	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/live/channel.flv?expired=20270121175118"
	st, err := Open(context.Background(), url, WithTimeout(3*time.Second))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	if st.Format() != "flv" {
		t.Fatalf("format = %q", st.Format())
	}
	got, err := io.ReadAll(st)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if gotPath != "/live/channel.flv" || gotQuery != "expired=20270121175118" {
		t.Fatalf("upgrade request path/query = %q?%q, want the address's own", gotPath, gotQuery)
	}
	want := append(append([]byte{}, flvHeader...), payload...)
	if !bytes.Equal(got, want) {
		t.Fatalf("stream = %d bytes starting %q, want one FLV header plus %d tag bytes",
			len(got), got[:min(3, len(got))], len(payload))
	}
}

// TestOpenWSFLVEchoesClose: RFC 6455 requires the client to answer a close
// frame. A server that waits for the reply holds the connection until its own
// timeout, which the wall shows as a stream that hangs instead of ending.
func TestOpenWSFLVEchoesClose(t *testing.T) {
	echoed := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Sec-WebSocket-Key")
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Error("response writer cannot hijack")
			return
		}
		conn, rw, err := hj.Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\n"+
			"Upgrade: websocket\r\nConnection: Upgrade\r\n"+
			"Sec-WebSocket-Accept: "+wsAccept(key)+"\r\n\r\n")
		writeServerFrame(conn, wsOpBinary, flvHeader)
		writeServerFrame(conn, wsOpClose, nil)
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		if op, _, err := (&wsConn{br: rw.Reader}).readFrame(); err == nil && op == wsOpClose {
			echoed <- struct{}{}
		}
	}))
	defer srv.Close()

	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/live/channel.flv"
	st, err := Open(context.Background(), url, WithTimeout(3*time.Second))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	if _, err := io.ReadAll(st); err != nil {
		t.Fatalf("read: %v", err)
	}
	select {
	case <-echoed:
	case <-time.After(3 * time.Second):
		t.Fatal("the client did not echo the close frame")
	}
}

// TestOpenWSFLVHeaderlessPeer keeps a peer that starts straight with tags
// working: the client writes the one header FFmpeg needs.
func TestOpenWSFLVHeaderlessPeer(t *testing.T) {
	payload := bytes.Repeat([]byte("tag."), 40)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj := w.(http.Hijacker)
		conn, _, err := hj.Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\n"+
			"Upgrade: websocket\r\nConnection: Upgrade\r\n"+
			"Sec-WebSocket-Accept: "+wsAccept(r.Header.Get("Sec-WebSocket-Key"))+"\r\n\r\n")
		writeServerFrame(conn, wsOpBinary, payload)
		time.Sleep(50 * time.Millisecond)
	}))
	defer srv.Close()

	st, err := Open(context.Background(), "ws"+strings.TrimPrefix(srv.URL, "http")+"/live/channel.flv")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	got, err := io.ReadAll(st)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(got, append(append([]byte{}, flvHeader...), payload...)) {
		t.Fatalf("stream = %d bytes, want one header plus the tag bytes", len(got))
	}
}

// TestOpenWSFLVVerifiesTLS: wss must check the chain, so a self-signed server is
// refused instead of silently trusted.
func TestOpenWSFLVVerifiesTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("the untrusted server was reached after the handshake")
	}))
	defer srv.Close()

	url := "wss" + strings.TrimPrefix(srv.URL, "https") + "/live/channel.flv"
	st, err := Open(context.Background(), url, WithTimeout(3*time.Second))
	if err == nil {
		_ = st.Close()
		t.Fatal("wss accepted a self-signed certificate")
	}
}

func writeServerFrame(w io.Writer, opcode byte, payload []byte) {
	head := []byte{0x80 | opcode}
	n := len(payload)
	if n < 126 {
		head = append(head, byte(n))
	} else {
		head = append(head, 126, byte(n>>8), byte(n))
	}
	_, _ = w.Write(append(head, payload...))
}

// TestOpenHLS serves a two-segment finished playlist and checks both segments
// reach FFmpeg as one TS stream.
func TestOpenHLS(t *testing.T) {
	seg := readFixture(t, "av.ts")
	mux := http.NewServeMux()
	mux.HandleFunc("/live.m3u8", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:2\n"+
			"#EXT-X-MEDIA-SEQUENCE:7\n#EXTINF:2.0,\nseg.ts\n#EXTINF:2.0,\nseg.ts\n#EXT-X-ENDLIST\n")
	})
	mux.HandleFunc("/seg.ts", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(seg)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	st, err := Open(context.Background(), srv.URL+"/live.m3u8", WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	if st.Protocol() != ProtoHLS || st.Format() != "mpegts" {
		t.Fatalf("protocol/format = %q/%q", st.Protocol(), st.Format())
	}
	got, err := io.ReadAll(st)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(got) != 2*len(seg) {
		t.Fatalf("pulled %d bytes, want %d", len(got), 2*len(seg))
	}
}

// TestOpenHLSMasterFollowsVariant covers the master playlist indirection.
func TestOpenHLSMasterFollowsVariant(t *testing.T) {
	seg := readFixture(t, "av.ts")
	mux := http.NewServeMux()
	mux.HandleFunc("/master.m3u8", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=800000\nmedia/live.m3u8\n")
	})
	mux.HandleFunc("/media/live.m3u8", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "#EXTM3U\n#EXT-X-TARGETDURATION:2\n#EXTINF:2.0,\n../seg.ts\n#EXT-X-ENDLIST\n")
	})
	mux.HandleFunc("/seg.ts", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(seg)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	st, err := Open(context.Background(), srv.URL+"/master.m3u8", WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	got, err := io.ReadAll(st)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(got, seg) {
		t.Fatalf("pulled %d bytes, want %d", len(got), len(seg))
	}
}

// TestCloseUnblocksStalledRead proves a closed stream releases a reader that is
// parked waiting for a segment the server never finishes.
func TestCloseUnblocksStalledRead(t *testing.T) {
	blocked := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/live.m3u8", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "#EXTM3U\n#EXT-X-TARGETDURATION:2\n#EXTINF:2.0,\nseg.ts\n#EXT-X-ENDLIST\n")
	})
	mux.HandleFunc("/seg.ts", func(w http.ResponseWriter, r *http.Request) {
		<-blocked
	})
	srv := httptest.NewServer(mux)
	defer func() {
		close(blocked)
		srv.Close()
	}()
	st, err := Open(context.Background(), srv.URL+"/live.m3u8", WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	done := make(chan struct{})
	go func() {
		_, _ = io.ReadAll(st)
		close(done)
	}()
	_ = st.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("read did not return after Close")
	}
}

// countSink stands in for the sound card and counts the samples it is given.
type countSink struct {
	mu      sync.Mutex
	samples int
	closed  bool
	muted   bool
}

func (c *countSink) SampleRate() int { return 48000 }

func (c *countSink) WritePCM(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.samples += len(p) / 4 // 16-bit stereo
	return len(p), nil
}

func (c *countSink) Buffered() time.Duration { return 0 }

func (c *countSink) SetMuted(m bool) {
	c.mu.Lock()
	c.muted = m
	c.mu.Unlock()
}

func (c *countSink) Muted() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.muted
}

func (c *countSink) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	return nil
}

func (c *countSink) got() (int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.samples, c.closed
}

// TestPulledFLVDecodesWithAudio is the end-to-end check the player page relies
// on: pulled bytes go through the custom AVIO, the video decodes and the audio
// reaches an output sink.
func TestPulledFLVDecodesWithAudio(t *testing.T) {
	body := readFixture(t, "av.flv")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	st, err := Open(context.Background(), srv.URL+"/live/channel.flv", WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	sink := &countSink{}
	ps, err := player.OpenSource(context.Background(), st, st.Format(), player.WithAudio(sink))
	if err != nil {
		t.Fatalf("OpenSource: %v", err)
	}
	defer func() { _ = ps.Close() }()
	frames := 0
	for {
		if _, err := ps.Next(); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Fatalf("frame %d: %v", frames, err)
		}
		frames++
	}
	samples, _ := sink.got()
	if frames == 0 || samples == 0 {
		t.Fatalf("frames=%d samples=%d", frames, samples)
	}
}

// watchOpen must survive a second done() and wait for its watcher: needing a
// second call is a caller bug, panicking on it is worse.
func TestWatchOpenDoneIsIdempotent(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := watchOpen(ctx, cancel)
	done()
	done()
}

// TestReadFrameReusesBuffer: one connection carries thousands of frames, so the
// reader keeps a single buffer and overwrites it. This pins all three length
// encodings, the masked form and shrinking back to a short frame: every read
// must return exactly the bytes of that frame, never a leftover of the previous.
func TestReadFrameReusesBuffer(t *testing.T) {
	payloads := [][]byte{
		bytes.Repeat([]byte{0x11}, 7),     // 7-bit length
		bytes.Repeat([]byte{0x22}, 130),   // 16-bit length
		bytes.Repeat([]byte{0x33}, 70000), // 64-bit length
		bytes.Repeat([]byte{0x44}, 5),     // back to a short frame
	}
	var raw bytes.Buffer
	for _, p := range payloads {
		raw.Write(writeMaskedFrame(wsOpBinary, p))
	}
	c := &wsConn{br: bufio.NewReaderSize(&raw, 4096)}
	for i, want := range payloads {
		op, got, err := c.readFrame()
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if op != wsOpBinary {
			t.Fatalf("frame %d: op = %d, want binary", i, op)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("frame %d: %d bytes, want %d", i, len(got), len(want))
		}
	}
}

// writeMaskedFrame builds a masked client frame, which is what the reader's
// tolerance for odd peers is exercised against.
func writeMaskedFrame(opcode byte, payload []byte) []byte {
	n := len(payload)
	head := []byte{0x80 | opcode}
	switch {
	case n < 126:
		head = append(head, 0x80|byte(n))
	case n <= 0xFFFF:
		head = append(head, 0x80|126, byte(n>>8), byte(n))
	default:
		head = append(head, 0x80|127, 0, 0, 0, 0, byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
	}
	mask := [4]byte{0x5A, 0xA5, 0x0F, 0xF0}
	head = append(head, mask[:]...)
	for i, b := range payload {
		head = append(head, b^mask[i%4])
	}
	return head
}
