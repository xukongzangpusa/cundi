// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package pull

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

func TestWHEPTargets(t *testing.T) {
	cases := []struct {
		raw  string
		want []string
	}{
		{
			raw:  "webrtcs://node:10010/webrtc/play/live/a.whep?expired=1",
			want: []string{"https://node:10010/webrtc/play/live/a.whep?expired=1"},
		},
		{
			raw: "webrtc://node/live/a.whep",
			want: []string{
				"http://node/live/a.whep",
				"https://node/live/a.whep",
			},
		},
		{
			raw:  "https://node/live/a.whep?expired=2",
			want: []string{"https://node/live/a.whep?expired=2"},
		},
		{
			raw:  "http://node/live/a.whep",
			want: []string{"http://node/live/a.whep"},
		},
	}
	for _, tc := range cases {
		got, err := whepTargets(tc.raw)
		if err != nil {
			t.Errorf("whepTargets(%q): %v", tc.raw, err)
			continue
		}
		if strings.Join(got, " ") != strings.Join(tc.want, " ") {
			t.Errorf("whepTargets(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
	if _, err := whepTargets("ftp://node/live/a.whep"); err == nil {
		t.Error("whepTargets(ftp) error = nil, want a refusal")
	}
}

const whepTestAnswer = "v=0\r\n" +
	"o=- 1 1 IN IP4 127.0.0.1\r\n" +
	"s=-\r\n" +
	"t=0 0\r\n" +
	"a=group:BUNDLE 0 1\r\n" +
	"a=datachannel audio:AAC/1/8000\r\n" +
	"m=video 9 UDP/TLS/RTP/SAVPF 96 97\r\n" +
	"a=mid:0\r\n" +
	"a=sendonly\r\n" +
	"a=rtpmap:96 H264/90000\r\n" +
	"a=rtpmap:97 H265/90000\r\n" +
	"m=audio 9 UDP/TLS/RTP/SAVPF 8 0\r\n" +
	"a=mid:1\r\n" +
	"a=sendonly\r\n" +
	"a=rtpmap:8 PCMA/8000\r\n" +
	"a=rtpmap:0 PCMU/8000\r\n"

// TestWHEPAnswerCodecs keeps the fragile SDP reading honest: the first carryable
// payload wins, and the non-standard a=datachannel line must not disturb it.
func TestWHEPAnswerCodecs(t *testing.T) {
	cleaned := whepCleanAnswer(whepTestAnswer)
	if strings.Contains(strings.ToLower(cleaned), "datachannel") {
		t.Fatalf("whepCleanAnswer kept the datachannel line:\n%s", cleaned)
	}
	codecs, err := whepAnswerCodecs(cleaned)
	if err != nil {
		t.Fatal(err)
	}
	if !codecs.hasVideo || codecs.video != flvVideoH264 {
		t.Errorf("video = %+v, want H264", codecs)
	}
	if !codecs.hasAudio || codecs.audio != flvAudioALaw {
		t.Errorf("audio = %+v, want A-law", codecs)
	}

	// A video section whose payload type matches no video codec is not carryable.
	if _, err := whepAnswerCodecs("m=video 9 UDP/TLS/RTP/SAVPF 0\n"); err == nil {
		t.Error("whepAnswerCodecs(unknown video PT) error = nil, want a refusal")
	}

	codecs, err = whepAnswerCodecs("m=audio 9 UDP/TLS/RTP/SAVPF 8\n")
	if err != nil {
		t.Fatal(err)
	}
	if !codecs.hasAudio || codecs.audio != flvAudioALaw || codecs.hasVideo {
		t.Errorf("codecs = %+v, want A-law only", codecs)
	}

	codecs, err = whepAnswerCodecs("m=video 9 UDP/TLS/RTP/SAVPF 97\na=rtpmap:97 H265/90000\n")
	if err != nil {
		t.Fatal(err)
	}
	if !codecs.hasVideo || codecs.video != flvVideoH265 {
		t.Errorf("codecs = %+v, want H265", codecs)
	}

	if _, err := whepAnswerCodecs("m=audio 9 UDP/TLS/RTP/SAVPF 111\na=rtpmap:111 opus/48000/2\n"); err == nil {
		t.Error("whepAnswerCodecs(opus) error = nil, want a refusal")
	}
}

// TestWHEPReorder covers the ordering that decides whether an I-frame survives:
// packets may arrive out of order, duplicates are harmless, and a missing packet
// is declared lost once the window fills so the pull never stalls.
func TestWHEPReorder(t *testing.T) {
	seqs := func(packets []whepPacket) []uint16 {
		out := make([]uint16, len(packets))
		for i, p := range packets {
			out[i] = p.seq
		}
		return out
	}
	reorder := newWHEPReorder()
	push := func(seq uint16) ([]uint16, bool) {
		ready, gap := reorder.push(whepPacket{seq: seq})
		return seqs(ready), gap
	}
	if got, _ := push(10); len(got) != 1 || got[0] != 10 {
		t.Fatalf("first push = %v, want [10]", got)
	}
	if got, gap := push(12); gap || len(got) != 0 {
		t.Fatalf("out-of-order push = %v gap=%v, want no output", got, gap)
	}
	if got, _ := push(11); len(got) != 2 || got[0] != 11 || got[1] != 12 {
		t.Fatalf("filling the hole = %v, want [11 12]", got)
	}
	if got, _ := push(12); len(got) != 0 {
		t.Fatalf("duplicate push = %v, want no output", got)
	}

	reorder = newWHEPReorder()
	if got, _ := push(100); len(got) != 1 {
		t.Fatalf("first push = %v", got)
	}
	// 101 never arrives; the packets after it pile up until the window is full.
	var (
		released []uint16
		gap      bool
	)
	for seq := uint16(102); seq <= 133; seq++ {
		released, gap = push(seq)
		if gap {
			break
		}
		if len(released) != 0 {
			t.Fatalf("push %d released %v before the window filled", seq, released)
		}
	}
	if !gap {
		t.Fatal("a full window did not report the missing packet")
	}
	if len(released) == 0 || released[0] != 102 || released[len(released)-1] != 133 {
		t.Fatalf("released %v, want 102..133 after the gap", released)
	}
	if got, _ := push(134); len(got) != 1 || got[0] != 134 {
		t.Fatalf("after the gap push(134) = %v, want [134]", got)
	}

	reorder = newWHEPReorder()
	var wrap []uint16
	for _, seq := range []uint16{65534, 65535, 0, 1} {
		ready, gap := reorder.push(whepPacket{seq: seq})
		if gap {
			t.Fatalf("wraparound reported a gap at %d", seq)
		}
		wrap = append(wrap, seqs(ready)...)
	}
	if len(wrap) != 4 || wrap[0] != 65534 || wrap[3] != 1 {
		t.Fatalf("wraparound order = %v, want 65534 65535 0 1", wrap)
	}
}

// TestWHEPPostRefusesStatus keeps a 404 from looking like a stream: the page
// must be able to tell a bad token from a node that is merely busy.
func TestWHEPPostRefusesStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/sdp" {
			t.Errorf("Content-Type = %q", r.Header.Get("Content-Type"))
		}
		http.Error(w, "token expired", http.StatusNotFound)
	}))
	defer srv.Close()
	_, err := whepPost(context.Background(), srv.URL, "v=0\r\n", 3*time.Second)
	status, ok := err.(*StatusError)
	if !ok {
		t.Fatalf("error = %v, want *StatusError", err)
	}
	if status.Code != http.StatusNotFound || !strings.Contains(status.Status, "token expired") {
		t.Fatalf("status = %+v", status)
	}
	if !status.Permanent() {
		t.Error("a 404 was not marked permanent")
	}
}

// TestWHEPNoMediaClosesSession drives a real in-process WHEP answerer that
// negotiates ICE/DTLS but sends no media. When openWHEPSignal gives up waiting
// for video, it must close its PeerConnection; otherwise every live reconnect
// leaks a connection and its ICE/DTLS goroutines.
func TestWHEPNoMediaClosesSession(t *testing.T) {
	api, err := whepAPI()
	if err != nil {
		t.Fatal(err)
	}
	serverPC := make(chan *webrtc.PeerConnection, 1)
	closed := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		offer, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		pc, err := api.NewPeerConnection(webrtc.Configuration{})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
			if state == webrtc.PeerConnectionStateClosed || state == webrtc.PeerConnectionStateFailed {
				select {
				case <-closed:
				default:
					close(closed)
				}
			}
		})
		if err := pc.SetRemoteDescription(webrtc.SessionDescription{
			Type: webrtc.SDPTypeOffer, SDP: string(offer),
		}); err != nil {
			_ = pc.Close()
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		answer, err := pc.CreateAnswer(nil)
		if err != nil {
			_ = pc.Close()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := pc.SetLocalDescription(answer); err != nil {
			_ = pc.Close()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		select {
		case <-webrtc.GatheringCompletePromise(pc):
		case <-time.After(3 * time.Second):
		}
		select {
		case serverPC <- pc:
		default:
			_ = pc.Close()
		}
		w.Header().Set("Content-Type", "application/sdp")
		_, _ = w.Write([]byte(pc.LocalDescription().SDP))
	}))
	defer srv.Close()
	defer func() {
		select {
		case pc := <-serverPC:
			_ = pc.Close()
		default:
		}
	}()

	st, err := openWHEPSignal(context.Background(), srv.URL, Options{Timeout: 2 * time.Second})
	if !errors.Is(err, ErrBadStream) {
		t.Fatalf("openWHEPSignal = (%v, %v), want ErrBadStream", st, err)
	}
	if st != nil {
		t.Fatal("openWHEPSignal returned a stream on error")
	}
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("WHEP peer connection was not closed after no-media timeout")
	}
}
