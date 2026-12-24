// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package pull

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/bluenviron/gortmplib"
	gcodecs "github.com/bluenviron/gortmplib/pkg/codecs"

	"github.com/xukongzangpusa/cundi/pkg/crash"
)

// rtmpTarget fills the default port RTMP servers listen on, as mediamtx does:
// 1935 for plain RTMP and 1936 for RTMPS. It also rewrites the standard URL —
// rtmp://host/app/stream[?query] — into the form gortmplib takes, where the
// path is the app and the fragment is the stream key: the library sends the
// fragment as the key to play, so handing it the whole path would play an empty
// stream, which a real server like EasyGBS answers with silence. The query
// belongs to the play path as librtmp and FFmpeg put it, so an expiring token
// travels with the stream name.
func rtmpTarget(rawURL string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("pull: invalid RTMP address: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "rtmp" && scheme != "rtmps" {
		return nil, fmt.Errorf("pull: not an RTMP address: %s", rawURL)
	}
	if u.Fragment == "" {
		app, key := splitRTMPPath(u.Path)
		u.Path, u.RawPath = app, ""
		if key != "" {
			u.Fragment = key
			if u.RawQuery != "" {
				u.Fragment += "?" + u.RawQuery
			}
			u.RawQuery, u.RawFragment = "", ""
		}
	}
	if u.Port() == "" {
		port := "1935"
		if scheme == "rtmps" {
			port = "1936"
		}
		u.Host = net.JoinHostPort(u.Hostname(), port)
	}
	return u, nil
}

// splitRTMPPath cuts a URL path into the app, its first segment, and the stream
// key, everything after it. An address with no stream keeps a single-segment
// path as the app, and a query on such an address stays on the app.
func splitRTMPPath(p string) (app, key string) {
	p = strings.TrimPrefix(p, "/")
	if p == "" {
		return "", ""
	}
	if i := strings.IndexByte(p, '/'); i >= 0 {
		return "/" + p[:i], p[i+1:]
	}
	return "/" + p, ""
}

// openRTMP plays a RTMP/RTMPS stream with the Go stack mediamtx uses. The
// protocol delivers complete FLV-style access units already, so the pull only
// repackages H264/H265 plus AAC, MP3 or G711 into FLV and hands that to FFmpeg.
func openRTMP(ctx context.Context, rawURL string, o Options) (*Stream, error) {
	u, err := rtmpTarget(rawURL)
	if err != nil {
		return nil, err
	}

	c := &gortmplib.Client{
		URL:         u,
		DialContext: (&net.Dialer{Timeout: o.Timeout}).DialContext,
	}
	// gortmplib's Close dereferences the connection it never got when dialing
	// fails, so it is only closed once it exists.
	safeClose := func() {
		if c.NetConn() != nil {
			c.Close()
		}
	}
	// Initialize watches ctx itself and closes only the raw connection; the
	// client's Close must wait until it returns.
	if err := c.Initialize(ctx); err != nil {
		safeClose()
		return nil, fmt.Errorf("pull: connect RTMP failed: %w", err)
	}
	watcher := watchClose(ctx, safeClose)
	fail := func(err error) (*Stream, error) {
		watcher()
		safeClose()
		return nil, err
	}

	r := &gortmplib.Reader{Conn: c}
	_ = c.NetConn().SetReadDeadline(time.Now().Add(o.Timeout))
	if err := r.Initialize(); err != nil {
		return fail(fmt.Errorf("pull: RTMP cannot read stream info: %w", err))
	}

	var (
		videoTrack *gortmplib.Track
		audioTrack *gortmplib.Track
		vcodec     = flvVideoH264
		acodec     = flvAudioAAC
		videoCfg   *flvVideoParams
		audioCfg   *flvAudioParams
	)
	for _, track := range r.Tracks() {
		switch codec := track.Codec.(type) {
		case *gcodecs.H264:
			if videoTrack == nil {
				videoTrack = track
				vcodec = flvVideoH264
				videoCfg = &flvVideoParams{Codec: vcodec, SPS: codec.SPS, PPS: codec.PPS}
			}
		case *gcodecs.H265:
			if videoTrack == nil {
				videoTrack = track
				vcodec = flvVideoH265
				videoCfg = &flvVideoParams{Codec: vcodec, VPS: codec.VPS, SPS: codec.SPS, PPS: codec.PPS}
			}
		case *gcodecs.MPEG4Audio:
			if audioTrack == nil && codec.Config != nil {
				raw, cerr := codec.Config.Marshal()
				if cerr != nil {
					return fail(fmt.Errorf("pull: invalid RTMP AAC config: %w", cerr))
				}
				audioTrack = track
				acodec = flvAudioAAC
				audioCfg = &flvAudioParams{
					Codec:    acodec,
					Config:   raw,
					SampleHz: codec.Config.SampleRate,
					Channels: int(codec.Config.ChannelConfig),
				}
			}
		case *gcodecs.MPEG1Audio:
			if audioTrack == nil {
				audioTrack = track
				acodec = flvAudioMP3
				audioCfg = &flvAudioParams{Codec: acodec, SampleHz: 44100, Channels: 2}
			}
		case *gcodecs.G711:
			if audioTrack == nil {
				audioTrack = track
				acodec = flvAudioALaw
				if codec.MULaw {
					acodec = flvAudioMuLaw
				}
				audioCfg = &flvAudioParams{Codec: acodec, SampleHz: 8000, Channels: codec.ChannelCount}
			}
		}
	}
	if videoTrack == nil && audioTrack == nil {
		return fail(fmt.Errorf("%w (RTMP stream has no H264/H265/AAC/MP3/G711)", ErrBadStream))
	}

	pr, pw := io.Pipe()
	mux := newFLVMuxer(pw, videoCfg, audioCfg)

	if videoTrack != nil {
		onVideo := func(pts, dts time.Duration, au [][]byte) {
			if vcodec == flvVideoH264 {
				_ = mux.writeH264(au, durationTS(pts), durationTS(dts), true)
			} else {
				_ = mux.writeH265(au, durationTS(pts), durationTS(dts), true)
			}
		}
		if vcodec == flvVideoH264 {
			r.OnDataH264(videoTrack, onVideo)
		} else {
			r.OnDataH265(videoTrack, onVideo)
		}
	}
	if audioTrack != nil {
		switch acodec {
		case flvAudioAAC:
			r.OnDataMPEG4Audio(audioTrack, func(pts time.Duration, au []byte) {
				_ = mux.writeAAC([][]byte{au}, durationTS(pts))
			})
		case flvAudioMP3:
			r.OnDataMPEG1Audio(audioTrack, func(pts time.Duration, frame []byte) {
				_ = mux.writeMP3([][]byte{frame}, durationTS(pts))
			})
		default:
			r.OnDataG711(audioTrack, func(pts time.Duration, samples []byte) {
				_ = mux.writeG711(samples, durationTS(pts))
			})
		}
	}

	watcher()
	st := newStream(ProtoRTMP, "flv", pr)
	st.addCloser(safeClose)
	go func() {
		defer crash.Recover("pull.rtmp.read")
		defer func() { _ = pw.CloseWithError(errors.New("pull: RTMP connection ended")) }()
		for {
			// The deadline is set before every read, never while a callback is
			// writing into the pipe, so backpressure cannot look like a timeout.
			_ = c.NetConn().SetReadDeadline(time.Now().Add(o.Timeout))
			if err := r.Read(); err != nil {
				return
			}
		}
	}()
	return st, nil
}

// durationTS converts a gortmplib timestamp for the 90 kHz clock.
func durationTS(d time.Duration) int64 {
	return rescale(int64(d), 90000, int64(time.Second))
}
