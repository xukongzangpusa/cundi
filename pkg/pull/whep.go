// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package pull

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/sdp/v3"
	"github.com/pion/webrtc/v4"

	"github.com/xukongzangpusa/cundi/pkg/crash"
)

// whepMaxAnswer bounds the SDP answer an endpoint may send. A WHEP answer is a
// few kilobytes; anything larger is not an answer this player can use.
const whepMaxAnswer = 1 << 20

// whepTargets maps an address the operator typed to the signaling URLs to try.
// EasyGBS publishes its WebRTC play endpoint as webrtc:// or webrtcs:// but the
// WHEP handshake itself is plain HTTP, so the scheme only chooses the transport.
// A webrtc:// address is tried over plain HTTP first and falls back to TLS.
func whepTargets(rawURL string) ([]string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("pull: invalid WHEP address: %s", rawURL)
	}
	switch strings.ToLower(u.Scheme) {
	case "webrtcs":
		secure := *u
		secure.Scheme = "https"
		return []string{secure.String()}, nil
	case "webrtc":
		plain := *u
		plain.Scheme = "http"
		secure := *u
		secure.Scheme = "https"
		return []string{plain.String(), secure.String()}, nil
	case "http", "https":
		return []string{u.String()}, nil
	default:
		return nil, fmt.Errorf("pull: not a WHEP address: %s", rawURL)
	}
}

// openWHEP negotiates a WHEP session and repackages the received RTP into FLV,
// the same container RTSP and RTMP fill, so FFmpeg needs no WebRTC support. Only
// H264/H265 video and G711 sound can enter FLV; a source that negotiates Opus is
// drained but silent.
func openWHEP(ctx context.Context, rawURL string, o Options) (*Stream, error) {
	targets, err := whepTargets(rawURL)
	if err != nil {
		return nil, err
	}
	var lastErr error
	for i, target := range targets {
		st, err := openWHEPSignal(ctx, target, o)
		if err == nil {
			return st, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return nil, lastErr
		}
		// A status answer proves the transport works, so the fallback from
		// plain HTTP to TLS would only repeat the same refusal.
		var status *StatusError
		if errors.As(err, &status) || i == len(targets)-1 {
			return nil, lastErr
		}
	}
	return nil, lastErr
}

// openWHEPSignal runs one signaling attempt against target: it offers recvonly
// video and audio, posts the gathered offer, and waits until ICE and DTLS are up.
// The peer connection outlives this call and is closed by the returned stream.
func openWHEPSignal(ctx context.Context, target string, o Options) (*Stream, error) {
	api, err := whepAPI()
	if err != nil {
		return nil, err
	}
	pc, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, fmt.Errorf("pull: create WebRTC session failed: %w", err)
	}
	stop := make(chan struct{})
	// release owns cleanup up to the point where the returned Stream takes
	// over; it is replaced rather than stacked so stop/pc are closed once.
	var release func()
	defer func() {
		if release != nil {
			release()
		}
	}()
	release = func() {
		close(stop)
		_ = pc.Close()
	}

	for _, kind := range []webrtc.RTPCodecType{webrtc.RTPCodecTypeVideo, webrtc.RTPCodecTypeAudio} {
		if _, err := pc.AddTransceiverFromKind(kind, webrtc.RTPTransceiverInit{
			Direction: webrtc.RTPTransceiverDirectionRecvonly,
		}); err != nil {
			return nil, fmt.Errorf("pull: WebRTC add receive track failed: %w", err)
		}
	}
	// EasyGBS's /webrtc/play route does not use media tracks at all: it opens its
	// own SCTP channel and writes raw FLV bytes into it. Offering a channel is what
	// makes the answer carry an application section the server can use.
	if _, err := pc.CreateDataChannel("flv", nil); err != nil {
		return nil, fmt.Errorf("pull: WebRTC create data channel failed: %w", err)
	}

	// ICE and DTLS failures must surface as a failed open instead of a cell that
	// waits forever on a connection that never carries media.
	states := make(chan webrtc.PeerConnectionState, 8)
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		select {
		case states <- state:
		default:
		}
	})

	// A node that writes no a=ssrc lines in its answer (EasyGBS's /webrtc/play
	// endpoint) only tells us which media section a packet belongs to through the
	// MID header extension. Pion then creates the track on the first packet, so
	// OnTrack is the only way to see such a track, and it must be mounted before
	// the answer is applied.
	tracks := make(chan *webrtc.TrackRemote, 4)
	pc.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		select {
		case tracks <- track:
		default:
		}
	})
	// Register the message handler as soon as the channel is announced: the
	// server starts writing the FLV header the moment it opens, and messages that
	// arrive before a handler exists are lost.
	flvParts := make(chan []byte, 256)
	pc.OnDataChannel(func(channel *webrtc.DataChannel) {
		channel.OnMessage(func(msg webrtc.DataChannelMessage) {
			if msg.IsString || len(msg.Data) == 0 {
				return
			}
			buf := append([]byte(nil), msg.Data...)
			select {
			case flvParts <- buf:
			case <-stop:
			}
		})
	})

	offer, err := pc.CreateOffer(nil)
	if err != nil {
		return nil, fmt.Errorf("pull: create WebRTC offer failed: %w", err)
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(offer); err != nil {
		return nil, fmt.Errorf("pull: set WebRTC local description failed: %w", err)
	}
	// WHEP without trickle: the offer must already list every candidate, because
	// EasyGBS does not accept the PATCH fragments trickle ICE would need.
	select {
	case <-gathered:
	case <-time.After(o.Timeout):
		return nil, errors.New("pull: WebRTC ICE gathering timeout")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	local := pc.LocalDescription()
	if local == nil || local.SDP == "" {
		return nil, errors.New("pull: WebRTC local description is empty")
	}

	answer, err := whepPost(ctx, target, local.SDP, o.Timeout)
	if err != nil {
		return nil, err
	}
	answer = whepCleanAnswer(answer)
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{
		Type: webrtc.SDPTypeAnswer,
		SDP:  answer,
	}); err != nil {
		return nil, fmt.Errorf("pull: invalid WHEP server answer: %w", err)
	}
	if err := whepWaitConnected(ctx, pc, states, o.Timeout); err != nil {
		return nil, err
	}

	// Parse the answer's codecs before waiting for media: the muxer needs them,
	// and parsing now overlaps with the track arriving. A parse error is not
	// fatal yet — DataChannel mode never reads codecs, so the failure is only
	// reported if we end up on the RTP path.
	var codecs whepCodecs
	var codecErr error
	codecs, codecErr = whepAnswerCodecs(answer)
	// codecErr is checked again below on the RTP path; DataChannel mode ignores it.

	// Create the pipe and stream before waiting for media so the reader can
	// start the moment the video track appears, with no gap for setup.
	pr, pw := io.Pipe()
	st := newStream(ProtoWebRTC, "flv", pr)
	st.addCloser(func() {
		close(stop)
		_ = pc.Close()
	})
	// st owns pc/stop from here on: if the media wait fails, Close must run
	// before returning, otherwise the PeerConnection and its goroutines leak.
	release = func() { _ = st.Close() }

	var videoTrack, audioTrack *webrtc.TrackRemote
	collect := func(track *webrtc.TrackRemote) {
		switch track.Kind() {
		case webrtc.RTPCodecTypeVideo:
			if videoTrack == nil {
				videoTrack = track
			}
		case webrtc.RTPCodecTypeAudio:
			if audioTrack == nil {
				audioTrack = track
			}
		}
	}
	for _, transceiver := range pc.GetTransceivers() {
		if track := transceiver.Receiver().Track(); track != nil {
			collect(track)
		}
	}
	// Wait for whichever transport the node uses: a media track (created by its
	// SSRC or by the first RTP packet) or the first FLV bytes of a data channel.
	var firstFLV []byte
	waitMedia := time.NewTimer(o.Timeout)
	defer waitMedia.Stop()
waitMedia:
	for {
		select {
		case track := <-tracks:
			collect(track)
			if videoTrack != nil {
				break waitMedia
			}
		case part := <-flvParts:
			firstFLV = part
			break waitMedia
		case <-waitMedia.C:
			return nil, fmt.Errorf("%w (WHEP session received no video)", ErrBadStream)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	if firstFLV != nil {
		// The data channel already carries the FLV header and tags, so it needs no
		// muxer: the bytes go straight to FFmpeg.
		go writeWHEPFLV(pw, firstFLV, flvParts, states, stop, o.Timeout)
		return st, nil
	}

	if codecErr != nil || !codecs.hasVideo {
		if codecErr != nil {
			return nil, codecErr
		}
		return nil, fmt.Errorf("%w (WHEP session negotiated no H264/H265 video)", ErrBadStream)
	}

	var audioParams *flvAudioParams
	if codecs.hasAudio && audioTrack != nil {
		audioParams = &flvAudioParams{Codec: codecs.audio, Channels: 1, SampleHz: 8000}
	}
	mux := newFLVMuxer(pw, &flvVideoParams{Codec: codecs.video}, audioParams)

	// Only the video reader decides the stream's fate: a camera that stops its
	// sound must not tear down a picture that still flows.
	go readWHEPVideo(videoTrack, mux, codecs.video, o.Timeout, func(err error) {
		_ = pw.CloseWithError(err)
	}, func() {
		_ = pc.WriteRTCP([]rtcp.Packet{&rtcp.PictureLossIndication{MediaSSRC: uint32(videoTrack.SSRC())}})
	})
	if audioTrack != nil {
		go readWHEPAudio(audioTrack, mux, codecs.audio, codecs.hasAudio, o.Timeout)
	}
	// The audio track can appear after the picture (it is the second media
	// section and may start silently); keep watching for it until Close.
	go func() {
		defer crash.Recover("pull.whep.tracks")
		audioStarted := audioTrack != nil
		for {
			select {
			case track := <-tracks:
				if track.Kind() != webrtc.RTPCodecTypeAudio || audioStarted {
					continue
				}
				audioStarted = true
				go readWHEPAudio(track, mux, codecs.audio, codecs.hasAudio, o.Timeout)
			case <-stop:
				return
			}
		}
	}()
	release = nil
	return st, nil
}

// whepAPI builds the media engine this player negotiates with. H264 uses the
// baseline fmtp EasyGBS answers with; H265 is offered so an HEVC-only source can
// still be carried into FLV. G711 audio is first because FLV can store it, Opus
// is offered last and drained silently. The API is a singleton: the engine and
// interceptor registry are immutable once built, and every PeerConnection shares
// the same configuration, so rebuilding them per-stream only wastes CPU.
var (
	whepAPIOnce   sync.Once
	whepAPISingle *webrtc.API
	whepAPIError  error
)

func whepAPI() (*webrtc.API, error) {
	whepAPIOnce.Do(func() {
		engine := &webrtc.MediaEngine{}
		video := []webrtc.RTPCodecParameters{
			{
				RTPCodecCapability: webrtc.RTPCodecCapability{
					MimeType:    webrtc.MimeTypeH264,
					ClockRate:   90000,
					SDPFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
				},
				PayloadType: 96,
			},
			{
				RTPCodecCapability: webrtc.RTPCodecCapability{
					MimeType:  webrtc.MimeTypeH265,
					ClockRate: 90000,
				},
				PayloadType: 97,
			},
		}
		for _, codec := range video {
			if err := engine.RegisterCodec(codec, webrtc.RTPCodecTypeVideo); err != nil {
				whepAPIError = fmt.Errorf("pull: register WebRTC video codec failed: %w", err)
				return
			}
		}
		audio := []webrtc.RTPCodecParameters{
			{
				RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypePCMA, ClockRate: 8000},
				PayloadType:        8,
			},
			{
				RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypePCMU, ClockRate: 8000},
				PayloadType:        0,
			},
			{
				RTPCodecCapability: webrtc.RTPCodecCapability{
					MimeType:    webrtc.MimeTypeOpus,
					ClockRate:   48000,
					Channels:    2,
					SDPFmtpLine: "minptime=10;useinbandfec=1",
				},
				PayloadType: 111,
			},
		}
		for _, codec := range audio {
			if err := engine.RegisterCodec(codec, webrtc.RTPCodecTypeAudio); err != nil {
				whepAPIError = fmt.Errorf("pull: register WebRTC audio codec failed: %w", err)
				return
			}
		}

		settings := webrtc.SettingEngine{}
		// The camera node advertises a public UDP address; outbound UDP4/UDP6 is
		// enough to reach it. Listening TCP candidates would only open ports Windows
		// then asks the operator to allow.
		settings.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4, webrtc.NetworkTypeUDP6})
		// The MID extension tells the receiver which media section a packet belongs
		// to when the answer declares no SSRC; EasyGBS's /webrtc/play endpoint writes
		// none. Registering it makes the offer name the extension, so the answer and
		// the RTP packets carry it.
		mid := webrtc.RTPHeaderExtensionCapability{URI: sdp.SDESMidURI}
		for _, kind := range []webrtc.RTPCodecType{webrtc.RTPCodecTypeVideo, webrtc.RTPCodecTypeAudio} {
			if err := engine.RegisterHeaderExtension(mid, kind); err != nil {
				whepAPIError = fmt.Errorf("pull: register WebRTC header extension failed: %w", err)
				return
			}
		}
		registry := &interceptor.Registry{}
		if err := webrtc.RegisterDefaultInterceptors(engine, registry); err != nil {
			whepAPIError = fmt.Errorf("pull: init WebRTC interceptor failed: %w", err)
			return
		}
		whepAPISingle = webrtc.NewAPI(
			webrtc.WithMediaEngine(engine),
			webrtc.WithSettingEngine(settings),
			webrtc.WithInterceptorRegistry(registry),
		)
	})
	return whepAPISingle, whepAPIError
}

// whepPost sends the offer and returns the answer body. A refused offer carries
// the node's status, so the page can tell a bad address from a node that is down.
func whepPost(ctx context.Context, target, offer string, timeout time.Duration) (string, error) {
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: timeout}).DialContext,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		ForceAttemptHTTP2:     false,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(offer))
	if err != nil {
		return "", fmt.Errorf("pull: invalid WHEP signaling request: %w", err)
	}
	req.Header.Set("Content-Type", "application/sdp")
	req.Header.Set("Accept", "application/sdp")
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("pull: WHEP signaling failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, whepMaxAnswer))
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("pull: read WHEP answer failed: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		status := resp.Status
		if snippet := strings.TrimSpace(string(body)); snippet != "" {
			if len(snippet) > 160 {
				snippet = snippet[:160]
			}
			status += "：" + snippet
		}
		return "", &StatusError{URL: target, Code: resp.StatusCode, Status: status}
	}
	if strings.TrimSpace(string(body)) == "" {
		return "", fmt.Errorf("%w (empty WHEP answer)", ErrBadStream)
	}
	return string(body), nil
}

// whepCleanAnswer drops the non-SDP lines EasyGBS appends to its answer. The
// sdp parser refuses the page-stream attributes ("a=datachannel audio:AAC/…"),
// and they carry nothing this player needs.
func whepCleanAnswer(answer string) string {
	var b strings.Builder
	for _, line := range strings.Split(answer, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "a=datachannel") {
			continue
		}
		b.WriteString(line)
		b.WriteString("\r\n")
	}
	return b.String()
}

// whepCodecs is what the answer negotiated and this player can carry into FLV.
type whepCodecs struct {
	video    flvVideoCodec
	hasVideo bool
	audio    flvAudioCodec
	hasAudio bool
}

// whepAnswerCodecs reads the codec each media section settled on. The first
// carryable payload of a section wins, matching the offer's preference order.
func whepAnswerCodecs(answer string) (whepCodecs, error) {
	var out whepCodecs
	var section string
	active := false
	formats := []string{}
	rtpmaps := map[string]string{}
	flush := func() {
		if !active || section == "" {
			return
		}
		for _, pt := range formats {
			name := strings.ToLower(rtpmaps[pt])
			if name == "" {
				// Static payload types may be answered without an rtpmap line.
				switch pt {
				case "0":
					name = "pcmu"
				case "8":
					name = "pcma"
				}
			}
			switch {
			case section == "video" && name == "h264" && !out.hasVideo:
				out.video, out.hasVideo = flvVideoH264, true
			case section == "video" && (name == "h265" || name == "hevc") && !out.hasVideo:
				out.video, out.hasVideo = flvVideoH265, true
			case section == "audio" && name == "pcma" && !out.hasAudio:
				out.audio, out.hasAudio = flvAudioALaw, true
			case section == "audio" && name == "pcmu" && !out.hasAudio:
				out.audio, out.hasAudio = flvAudioMuLaw, true
			}
		}
	}
	for _, raw := range strings.Split(answer, "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		switch {
		case strings.HasPrefix(line, "m="):
			flush()
			fields := strings.Fields(strings.TrimPrefix(line, "m="))
			section, active, formats, rtpmaps = "", false, nil, map[string]string{}
			if len(fields) < 2 || fields[1] == "0" {
				continue
			}
			section, active, formats = fields[0], true, fields[2:]
		case active && strings.HasPrefix(line, "a=rtpmap:"):
			rest := strings.TrimPrefix(line, "a=rtpmap:")
			fields := strings.SplitN(rest, " ", 2)
			if len(fields) != 2 {
				continue
			}
			name := fields[1]
			if i := strings.IndexByte(name, '/'); i >= 0 {
				name = name[:i]
			}
			rtpmaps[fields[0]] = name
		case active && line == "a=inactive":
			active = false
		}
	}
	flush()
	if !out.hasVideo && !out.hasAudio {
		return out, fmt.Errorf("%w (WHEP answer has no muxable H264/H265/G711)", ErrBadStream)
	}
	return out, nil
}

// whepWaitConnected waits for ICE and DTLS to finish. Disconnected is transient
// and keeps waiting; Failed and Closed end the open.
func whepWaitConnected(ctx context.Context, pc *webrtc.PeerConnection, states <-chan webrtc.PeerConnectionState, timeout time.Duration) error {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case state := <-states:
			switch state {
			case webrtc.PeerConnectionStateConnected:
				return nil
			case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed:
				return fmt.Errorf("pull: WebRTC connection failed (%s)", state)
			}
		case <-timer.C:
			return errors.New("pull: WebRTC connection timeout")
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// writeWHEPFLV forwards the FLV bytes an EasyGBS data channel delivers. The
// bytes are already a complete FLV stream, split across messages only because
// SCTP caps a message at 64 KiB. A silent channel means the picture is gone, so
// the reader fails like the RTP deadline does and lets the cell reconnect.
func writeWHEPFLV(pw *io.PipeWriter, first []byte, parts <-chan []byte, states <-chan webrtc.PeerConnectionState, stop <-chan struct{}, timeout time.Duration) {
	defer crash.Recover("pull.whep.flv")
	if _, err := pw.Write(first); err != nil {
		return
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	reset := func() {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(timeout)
	}
	for {
		select {
		case part := <-parts:
			if _, err := pw.Write(part); err != nil {
				return
			}
			reset()
		case state := <-states:
			if state == webrtc.PeerConnectionStateFailed || state == webrtc.PeerConnectionStateClosed {
				_ = pw.CloseWithError(fmt.Errorf("pull: WebRTC connection disconnected (%s)", state))
				return
			}
		case <-timer.C:
			_ = pw.CloseWithError(errors.New("pull: WHEP data channel idle for too long"))
			return
		case <-stop:
			return
		}
	}
}

// readWHEPVideo depacketizes one track into FLV access units. The marker bit ends
// an access unit; a timestamp change is the fallback for a peer that omits it.
//
// RTP can arrive out of order, and a single misplaced fragment corrupts the
// whole picture, so packets are sorted by sequence number before depacketization.
// When the window overflows, the missing packet is treated as lost: the access
// unit in flight is dropped whole and a keyframe is requested, because writing a
// half frame would only fail in the decoder and leave a long visible artifact.
func readWHEPVideo(track *webrtc.TrackRemote, mux *flvMuxer, codec flvVideoCodec, timeout time.Duration, fail func(error), requestKeyframe func()) {
	defer crash.Recover("pull.whep.video")
	newDepacketizer := func() (func([]byte) ([]byte, error), func([]byte) [][]byte) {
		if codec == flvVideoH265 {
			packet := &codecs.H265Depacketizer{}
			return packet.Unmarshal, annexbNALUs
		}
		packet := &codecs.H264Packet{IsAVC: true}
		return packet.Unmarshal, avccNALUs
	}
	unmarshal, split := newDepacketizer()

	var (
		base        uint32
		haveBase    bool
		haveCur     bool
		curTS       uint32
		lastPTS     int64
		au          [][]byte
		broken      bool
		brokenTS    uint32
		brokenKnown bool
		lastPLI     time.Time
	)
	request := func() {
		if requestKeyframe == nil || time.Since(lastPLI) < time.Second {
			return
		}
		lastPLI = time.Now()
		requestKeyframe()
	}
	write := func(pts int64) error {
		if len(au) == 0 {
			return nil
		}
		var err error
		if codec == flvVideoH265 {
			err = mux.writeH265(au, pts, pts, false)
		} else {
			err = mux.writeH264(au, pts, pts, false)
		}
		au = au[:0]
		return err
	}

	reorder := newWHEPReorder()
	for {
		_ = track.SetReadDeadline(time.Now().Add(timeout))
		pkt, _, err := track.ReadRTP()
		if err != nil {
			fail(fmt.Errorf("pull: WHEP video receive interrupted: %w", err))
			return
		}
		ready, gap := reorder.push(whepPacket{
			seq:     pkt.SequenceNumber,
			ts:      pkt.Timestamp,
			marker:  pkt.Marker,
			payload: append([]byte(nil), pkt.Payload...),
		})
		if gap {
			au = au[:0]
			unmarshal, split = newDepacketizer()
			broken, brokenTS, brokenKnown = true, curTS, haveCur
			request()
		}
		for _, p := range ready {
			curTS, haveCur = p.ts, true
			if broken {
				// A new timestamp means the incomplete unit already ended; until then
				// everything belongs to it and is dropped.
				if brokenKnown && p.ts != brokenTS {
					broken = false
				} else {
					if p.marker {
						broken = false
					}
					continue
				}
			}
			if !haveBase {
				base, haveBase = p.ts, true
			}
			pts := int64(uint32(p.ts - base))
			if len(au) > 0 && pts != lastPTS {
				if err := write(lastPTS); err != nil {
					fail(err)
					return
				}
			}
			lastPTS = pts
			payload, err := unmarshal(p.payload)
			if err == nil && len(payload) > 0 {
				au = append(au, split(payload)...)
			}
			if p.marker {
				if err := write(pts); err != nil {
					fail(err)
					return
				}
			}
		}
	}
}

// whepPacket is one RTP packet copied out of the track's read buffer so it can
// wait in the reorder window.
type whepPacket struct {
	seq     uint16
	ts      uint32
	marker  bool
	payload []byte
}

// whepReorderWindow is how many later packets may pile up before the expected
// one is declared lost. A few dozen covers the reordering public networks show
// without delaying recovery from a real gap.
const whepReorderWindow = 32

// whepReorder releases packets in sequence order. It never waits for more than
// whepReorderWindow packets, so a lost packet cannot stall the pull.
type whepReorder struct {
	window  map[uint16]whepPacket
	next    uint16
	started bool
}

func newWHEPReorder() *whepReorder {
	return &whepReorder{window: make(map[uint16]whepPacket)}
}

// push adds pkt and returns the packets now deliverable in order. gap reports
// that the expected sequence number was skipped, so the access unit in progress
// cannot be trusted.
func (r *whepReorder) push(pkt whepPacket) (ready []whepPacket, gap bool) {
	if !r.started {
		r.started, r.next = true, pkt.seq
	}
	if int16(pkt.seq-r.next) < 0 {
		return nil, false // duplicate or too late to matter
	}
	if _, exists := r.window[pkt.seq]; !exists {
		r.window[pkt.seq] = pkt
	}
	drain := func() {
		for {
			p, ok := r.window[r.next]
			if !ok {
				return
			}
			delete(r.window, r.next)
			ready = append(ready, p)
			r.next++
		}
	}
	drain()
	if len(r.window) < whepReorderWindow {
		return ready, false
	}
	// The oldest missing packet is presumed lost. Jump to the nearest buffered
	// sequence, which is the earliest data still worth decoding.
	jump, best := r.next, uint16(0xFFFF)
	for seq := range r.window {
		if d := seq - r.next; d < best {
			best, jump = d, seq
		}
	}
	r.next = jump
	drain()
	return ready, true
}

// readWHEPAudio turns G711 RTP into FLV audio tags. Unsupported codecs (Opus) are
// drained and dropped: not reading would stall the receiver's buffer, but FLV
// has no place to put them.
func readWHEPAudio(track *webrtc.TrackRemote, mux *flvMuxer, codec flvAudioCodec, carry bool, timeout time.Duration) {
	defer crash.Recover("pull.whep.audio")
	var (
		base     uint32
		haveBase bool
	)
	for {
		_ = track.SetReadDeadline(time.Now().Add(timeout))
		pkt, _, err := track.ReadRTP()
		if err != nil {
			return
		}
		if !carry || len(pkt.Payload) == 0 {
			continue
		}
		if !haveBase {
			base, haveBase = pkt.Timestamp, true
		}
		pts := int64(uint32(pkt.Timestamp - base))
		if err := mux.writeG711(pkt.Payload, rescale(pts, 90000, 8000)); err != nil {
			return
		}
	}
}

// avccNALUs splits the length-prefixed NALUs H264Packet returns with IsAVC set.
func avccNALUs(payload []byte) [][]byte {
	var out [][]byte
	for len(payload) >= 4 {
		size := int(binary.BigEndian.Uint32(payload[:4]))
		if size <= 0 || size > len(payload)-4 {
			break
		}
		out = append(out, payload[4:4+size])
		payload = payload[4+size:]
	}
	return out
}

// annexbNALUs splits the start-code prefixed NALUs H265Depacketizer returns.
func annexbNALUs(payload []byte) [][]byte {
	var out [][]byte
	start := -1
	for i := 0; i+3 <= len(payload); {
		if payload[i] == 0 && payload[i+1] == 0 {
			if payload[i+2] == 1 {
				if start >= 0 && i > start {
					out = append(out, payload[start:i])
				}
				i += 3
				start = i
				continue
			}
			if i+4 <= len(payload) && payload[i+2] == 0 && payload[i+3] == 1 {
				if start >= 0 && i > start {
					out = append(out, payload[start:i])
				}
				i += 4
				start = i
				continue
			}
		}
		i++
	}
	if start >= 0 && start < len(payload) {
		out = append(out, payload[start:])
	}
	return out
}
