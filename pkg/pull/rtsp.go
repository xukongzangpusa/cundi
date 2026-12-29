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
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/bluenviron/gortsplib/v5"
	"github.com/bluenviron/gortsplib/v5/pkg/base"
	"github.com/bluenviron/gortsplib/v5/pkg/format"
	"github.com/bluenviron/gortsplib/v5/pkg/format/rtph264"
	"github.com/bluenviron/gortsplib/v5/pkg/format/rtph265"
	"github.com/bluenviron/gortsplib/v5/pkg/format/rtplpcm"
	"github.com/bluenviron/gortsplib/v5/pkg/format/rtpmpeg1audio"
	"github.com/bluenviron/gortsplib/v5/pkg/format/rtpmpeg4audio"
	"github.com/pion/rtp"

	"github.com/xukongzangpusa/cundi/pkg/crash"
)

// watchClose runs closeFn when ctx ends, until done is called. The player bounds
// an open with a timeout; without this a session round trip that never answers
// would ignore it. closeFn must be safe to call concurrently with the session's
// reads, so it is only mounted after Start or Initialize has returned: the
// libraries' Close writes client fields those calls are still writing.
func watchClose(ctx context.Context, closeFn func()) (done func()) {
	finished := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer crash.Recover("pull.watchClose")
		defer close(stopped)
		select {
		case <-ctx.Done():
			closeFn()
		case <-finished:
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(finished)
			<-stopped
		})
	}
}

// rtspTarget strips the transport preference out of the address and answers the
// URL plus the RTP protocol it asks for. The order of precedence is:
//
//  1. rtsps:// always uses TCP, because TLS cannot carry plain UDP RTP;
//  2. an explicit "?transport=tcp" / "?transport=udp" on the address wins for
//     that one stream;
//  3. otherwise defaultTransport ("udp" or anything else meaning TCP) applies,
//     which comes from player.rtsp_transport and defaults to TCP.
//
// The parameter is removed so it never reaches the server as part of the request.
func rtspTarget(rawURL, defaultTransport string) (string, gortsplib.Protocol, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", 0, fmt.Errorf("pull: invalid RTSP address: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "rtsp" && scheme != "rtsps" {
		return "", 0, fmt.Errorf("pull: not an RTSP address: %s", rawURL)
	}
	q := u.Query()
	want := strings.ToLower(strings.TrimSpace(q.Get("transport")))
	if want == "" {
		want = strings.ToLower(strings.TrimSpace(defaultTransport))
	}
	proto := gortsplib.ProtocolTCP
	if want == "udp" && scheme == "rtsp" {
		proto = gortsplib.ProtocolUDP
	}
	if q.Has("transport") {
		q.Del("transport")
		u.RawQuery = q.Encode()
	}
	return u.String(), proto, nil
}

// rtspReconnectStart and rtspReconnectMax bound the delay between transparent
// RTSP sessions. Some NVR relays (Puwell/EasyNVR among them) close every RTSP
// connection after only a few seconds; reopening immediately on the same FLV
// pipe keeps the picture and sound going instead of surfacing a drop to the wall.
const (
	rtspReconnectStart  = 150 * time.Millisecond
	rtspReconnectMax    = 2 * time.Second
	rtspReconnectStable = 3 * time.Second
)

// openRTSP pulls a camera with the Go RTSP stack mediamtx uses, depacketizes its
// RTP and repackages it as FLV for FFmpeg. H264/H265 video plus AAC, MP3 or G711
// sound can enter FLV; anything else is left out and the rest still plays.
//
// The first session's handshake finishes before Open returns, so a bad address
// fails here. Later sessions reconnect on the same pipe without returning an
// error to the player: from FFmpeg's point of view the FLV byte stream is
// continuous, with a new sequence header and keyframe at each new session.
func openRTSP(ctx context.Context, rawURL string, o Options) (*Stream, error) {
	raw, proto, err := rtspTarget(rawURL, o.RTSPTransport)
	if err != nil {
		return nil, err
	}
	u, err := base.ParseURL(raw)
	if err != nil {
		return nil, fmt.Errorf("pull: invalid RTSP address: %w", err)
	}

	pr, pw := io.Pipe()
	// The opening ctx is cancelled by the caller once player.OpenSource returns;
	// the stream itself lives on its own context, released by st.Close.
	runCtx, runCancel := context.WithCancel(context.Background())
	st := newStream(ProtoRTSP, "flv", pr)
	st.addCloser(runCancel)
	stopOpenWatch := watchClose(ctx, runCancel)
	ready := make(chan error, 1)
	go func() {
		defer crash.Recover("pull.rtsp.sessions")
		defer stopOpenWatch()
		runRTSPSessions(runCtx, u, proto, o, pw, ready)
	}()
	select {
	case err := <-ready:
		if err != nil {
			runCancel()
			_ = pr.Close()
			return nil, err
		}
		stopOpenWatch()
		return st, nil
	case <-ctx.Done():
		runCancel()
		_ = pr.Close()
		return nil, ctx.Err()
	}
}

// runRTSPSessions keeps one RTSP session alive, quietly replacing it whenever
// the server drops the connection. The pipe and the FLV muxer outlive each
// session, so the decoder never has to be rebuilt and the wall never sees a
// transient disconnect.
func runRTSPSessions(ctx context.Context, u *base.URL, proto gortsplib.Protocol, o Options, pw *io.PipeWriter, ready chan<- error) {
	var (
		mux      *flvMuxer
		first    = true
		delay    = rtspReconnectStart
		attempts = 0
	)
	for {
		if ctx.Err() != nil {
			return
		}
		started := time.Now()
		var onPlay func()
		if first {
			onPlay = func() { ready <- nil }
		}
		established, activeMux, err := runOneRTSPSession(ctx, u, proto, o, pw, mux, onPlay)
		if first {
			first = false
			if !established {
				ready <- err
				_ = pw.CloseWithError(err)
				return
			}
		}
		if ctx.Err() != nil {
			return
		}
		if activeMux != nil {
			mux = activeMux
		}
		// A session that held up for a while earns a fresh, short delay; a
		// server that refuses or drops immediately backs off to avoid a hot loop.
		if time.Since(started) >= rtspReconnectStable {
			attempts = 0
			delay = rtspReconnectStart
		} else {
			attempts++
			delay = rtspReconnectStart << min(attempts, 4)
			if delay > rtspReconnectMax {
				delay = rtspReconnectMax
			}
		}
		t := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// runOneRTSPSession performs DESCRIBE/SETUP/PLAY for one connection, streams
// until it ends, and returns whether PLAY succeeded so the caller can decide
// between reporting an initial failure and reconnecting transparently. The
// muxer bound to the pipe is passed back so the next session can reuse it.
func runOneRTSPSession(ctx context.Context, u *base.URL, proto gortsplib.Protocol, o Options, pw *io.PipeWriter, mux *flvMuxer, onPlay func()) (bool, *flvMuxer, error) {
	sessCtx, sessCancel := context.WithCancel(ctx)
	defer sessCancel()

	dialer := &net.Dialer{Timeout: o.Timeout}
	c := &gortsplib.Client{
		Scheme:       u.Scheme,
		Host:         u.Host,
		Protocol:     &proto,
		ReadTimeout:  o.Timeout,
		WriteTimeout: o.Timeout,
		// Start dials with its own context, so the open's cancellation is wired
		// into the dial here: it interrupts a dial that never answers without
		// touching the client while Start is still writing its fields.
		DialContext: func(_ context.Context, network, addr string) (net.Conn, error) {
			return dialer.DialContext(sessCtx, network, addr)
		},
		OnResponse: normalizeRTSPResponse,
	}
	if err := c.Start(); err != nil {
		c.Close()
		return false, nil, fmt.Errorf("pull: connect RTSP failed: %w", err)
	}
	watcher := watchClose(sessCtx, c.Close)
	fail := func(err error) (bool, *flvMuxer, error) {
		watcher()
		c.Close()
		return false, nil, err
	}

	desc, _, err := c.Describe(u)
	if err != nil {
		return fail(fmt.Errorf("pull: RTSP cannot get media description: %w", err))
	}

	var (
		h264Format *format.H264
		h265Format *format.H265
		aacFormat  *format.MPEG4Audio
		mp3Format  *format.MPEG1Audio
		g711Format *format.G711
	)
	videoMedia := desc.FindFormat(&h264Format)
	vcodec := flvVideoH264
	if videoMedia == nil {
		videoMedia = desc.FindFormat(&h265Format)
		vcodec = flvVideoH265
	}
	audioMedia := desc.FindFormat(&aacFormat)
	acodec := flvAudioAAC
	if audioMedia == nil {
		audioMedia = desc.FindFormat(&mp3Format)
		acodec = flvAudioMP3
	}
	if audioMedia == nil {
		audioMedia = desc.FindFormat(&g711Format)
		acodec = flvAudioALaw
		if g711Format != nil && g711Format.MULaw {
			acodec = flvAudioMuLaw
		}
	}
	if videoMedia == nil && audioMedia == nil {
		return fail(fmt.Errorf("%w (RTSP stream has no H264/H265/AAC/MP3/G711)", ErrBadStream))
	}

	var h264Dec *rtph264.Decoder
	var h265Dec *rtph265.Decoder
	var aacDec *rtpmpeg4audio.Decoder
	var mp3Dec *rtpmpeg1audio.Decoder
	var g711Dec *rtplpcm.Decoder
	if videoMedia != nil {
		if vcodec == flvVideoH264 {
			h264Dec, err = h264Format.CreateDecoder()
		} else {
			h265Dec, err = h265Format.CreateDecoder()
		}
		if err != nil {
			return fail(fmt.Errorf("pull: RTSP video depacketize failed: %w", err))
		}
	}
	if audioMedia != nil {
		switch acodec {
		case flvAudioAAC:
			aacDec, err = aacFormat.CreateDecoder()
		case flvAudioMP3:
			mp3Dec, err = mp3Format.CreateDecoder()
		default:
			g711Dec, err = g711Format.CreateDecoder()
		}
		if err != nil {
			return fail(fmt.Errorf("pull: RTSP audio depacketize failed: %w", err))
		}
	}

	closeAll := func(err error) (bool, *flvMuxer, error) {
		watcher()
		c.Close()
		return false, nil, err
	}

	var videoParams *flvVideoParams
	if videoMedia != nil {
		videoParams = &flvVideoParams{Codec: vcodec}
		if vcodec == flvVideoH264 {
			videoParams.SPS, videoParams.PPS = h264Format.SPS, h264Format.PPS
		} else {
			videoParams.VPS, videoParams.SPS, videoParams.PPS = h265Format.VPS, h265Format.SPS, h265Format.PPS
		}
	}
	var audioParams *flvAudioParams
	if audioMedia != nil {
		audioParams = &flvAudioParams{Codec: acodec}
		switch acodec {
		case flvAudioAAC:
			cfg, cerr := aacFormat.Config.Marshal()
			if cerr != nil {
				return closeAll(fmt.Errorf("pull: invalid RTSP AAC config: %w", cerr))
			}
			audioParams.Config = cfg
			audioParams.SampleHz = aacFormat.ClockRate()
			audioParams.Channels = int(aacFormat.Config.ChannelConfig)
		case flvAudioMP3:
			audioParams.SampleHz = mp3Format.ClockRate()
			audioParams.Channels = 2
		default:
			audioParams.SampleHz = g711Format.SampleRate
			audioParams.Channels = g711Format.ChannelCount
		}
	}
	// The first session creates the muxer; later sessions reuse the one bound to
	// the pipe, with fresh sequence headers and monotonic timestamps.
	var activeMux *flvMuxer
	if mux == nil {
		activeMux = newFLVMuxer(pw, videoParams, audioParams)
	} else {
		mux.resetForReconnect(videoParams, audioParams)
		activeMux = mux
	}

	// Setup only the formats the muxer can carry; anything else is left alone so
	// the server never sends a stream nobody reads.
	if videoMedia != nil {
		medi := *videoMedia
		var forma format.Format = h264Format
		if vcodec == flvVideoH265 {
			forma = h265Format
		}
		medi.Formats = []format.Format{forma}
		if _, err := c.Setup(desc.BaseURL, &medi, 0, 0); err != nil {
			return closeAll(fmt.Errorf("pull: RTSP setup session failed: %w", err))
		}
		if vcodec == flvVideoH264 {
			c.OnPacketRTP(&medi, forma, func(pkt *rtp.Packet) {
				pts, ok := c.PacketPTS(&medi, pkt)
				if !ok {
					return
				}
				au, derr := h264Dec.Decode(pkt)
				if derr != nil {
					return
				}
				_ = activeMux.writeH264(au, pts, 0, false)
			})
		} else {
			c.OnPacketRTP(&medi, forma, func(pkt *rtp.Packet) {
				pts, ok := c.PacketPTS(&medi, pkt)
				if !ok {
					return
				}
				au, derr := h265Dec.Decode(pkt)
				if derr != nil {
					return
				}
				_ = activeMux.writeH265(au, pts, 0, false)
			})
		}
	}
	if audioMedia != nil {
		medi := *audioMedia
		var forma format.Format = aacFormat
		switch acodec {
		case flvAudioAAC:
			forma = aacFormat
		case flvAudioMP3:
			forma = mp3Format
		default:
			forma = g711Format
		}
		medi.Formats = []format.Format{forma}
		if _, err := c.Setup(desc.BaseURL, &medi, 0, 0); err != nil {
			return closeAll(fmt.Errorf("pull: RTSP setup audio session failed: %w", err))
		}
		switch acodec {
		case flvAudioAAC:
			c.OnPacketRTP(&medi, forma, func(pkt *rtp.Packet) {
				pts, ok := c.PacketPTS(&medi, pkt)
				if !ok {
					return
				}
				aus, derr := aacDec.Decode(pkt)
				if derr != nil || len(aus) == 0 {
					return
				}
				_ = activeMux.writeAAC(aus, rescale(pts, 90000, int64(aacFormat.ClockRate())))
			})
		case flvAudioMP3:
			c.OnPacketRTP(&medi, forma, func(pkt *rtp.Packet) {
				pts, ok := c.PacketPTS(&medi, pkt)
				if !ok {
					return
				}
				frames, derr := mp3Dec.Decode(pkt)
				if derr != nil || len(frames) == 0 {
					return
				}
				_ = activeMux.writeMP3(frames, rescale(pts, 90000, int64(mp3Format.ClockRate())))
			})
		default:
			c.OnPacketRTP(&medi, forma, func(pkt *rtp.Packet) {
				pts, ok := c.PacketPTS(&medi, pkt)
				if !ok {
					return
				}
				samples, derr := g711Dec.Decode(pkt)
				if derr != nil || len(samples) == 0 {
					return
				}
				_ = activeMux.writeG711(samples, rescale(pts, 90000, int64(g711Format.ClockRate())))
			})
		}
	}

	if _, err := c.Play(nil); err != nil {
		return closeAll(fmt.Errorf("pull: RTSP PLAY failed: %w", err))
	}
	watcher()
	if onPlay != nil {
		onPlay()
	}

	// Wait returns when the session ends, either because Close ran or the
	// camera dropped. The caller decides whether to reconnect or stop.
	werr := c.Wait()
	if werr == nil {
		werr = io.EOF
	}
	return true, activeMux, fmt.Errorf("pull: RTSP connection ended: %w", werr)
}

// rescale converts a timestamp between clock rates without overflowing.
func rescale(v, to, from int64) int64 {
	if from <= 0 || to <= 0 {
		return 0
	}
	return (v/from)*to + (v%from)*to/from
}
