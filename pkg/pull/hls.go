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
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xukongzangpusa/cundi/pkg/crash"
)

// hlsSegment is one media segment, its media sequence number and its declared
// duration. The sequence is how a refreshed playlist is diffed against what has
// already been played; the duration is how far behind the live edge the
// remaining segments are.
type hlsSegment struct {
	url string
	seq int
	dur time.Duration
	// disc marks the first segment after an #EXT-X-DISCONTINUITY tag: its
	// timestamps start a new timeline, so a live-edge resume must not sum
	// durations or skip across this boundary.
	disc bool
}

// hlsBacklogMax is the most stream time a live playlist may keep queued ahead
// of the segment being downloaded. A slow segment or a stalled follow leaves
// whole windows unplayed, and pushing those through would hold the picture that
// far behind the live edge until something else reconnects the stream.
const hlsBacklogMax = 6 * time.Second

type hlsPlaylist struct {
	segments []hlsSegment
	variants []string
	target   time.Duration
	master   bool
	end      bool
	hasMap   bool
}

// openHLS follows an HLS media playlist and writes the raw TS segments into the
// pipe, so FFmpeg demuxes mpegts and both the picture and the sound come from
// the same bytes. Playlist fetching stays in Go and is cancellable, which
// a library hls pull session cannot offer: its Dispose is a no-op and its
// gohlslib client would outlive a stopped grid cell.
func openHLS(ctx context.Context, rawURL string, o Options) (*Stream, error) {
	// One transport for this stream, so stopping it also drops the idle
	// keep-alive connections instead of leaving sockets to a node nothing is
	// watching any more.
	tr := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         (&net.Dialer{Timeout: o.Timeout}).DialContext,
		TLSHandshakeTimeout: o.Timeout,
		MaxIdleConnsPerHost: 2,
	}
	client := &http.Client{Transport: tr, Timeout: o.Timeout}
	// Segment bodies can be a few megabytes on a slow node, so they carry the
	// stream's context instead of the playlist's wall-clock timeout.
	segClient := &http.Client{Transport: tr}
	mediaURL, pl, err := loadPlaylist(ctx, client, rawURL, 3)
	if err != nil {
		tr.CloseIdleConnections()
		return nil, err
	}
	if pl.hasMap {
		tr.CloseIdleConnections()
		return nil, fmt.Errorf("%w (fMP4-packaged HLS)", ErrUnsupported)
	}
	if len(pl.segments) == 0 {
		tr.CloseIdleConnections()
		return nil, errors.New("pull: HLS playlist has no segments")
	}
	// A live playlist lists the last few seconds; joining at its last segment
	// keeps the delay down. A finished playlist plays from the beginning.
	start := 0
	if !pl.end && len(pl.segments) > 1 {
		start = len(pl.segments) - 1
	}

	runCtx, cancel := context.WithCancel(context.Background())
	done := watchOpen(ctx, cancel)
	defer done()
	pr, pw := io.Pipe()
	st := newStream(ProtoHLS, "mpegts", pr)
	var once sync.Once
	st.addCloser(func() {
		once.Do(func() {
			cancel()
			_ = pw.Close()
			tr.CloseIdleConnections()
		})
	})

	// Segments can be a few megabytes on a slow node, so only the playlist
	// fetches carry a wall-clock timeout; the segments live and die with the
	// stream's context.
	go followHLS(runCtx, client, segClient, pw, mediaURL, pl, pl.segments[start].seq)
	return st, nil
}

// followHLS downloads every segment not yet played, refreshes the playlist, and
// repeats until the playlist ends or the stream is closed.
//
// A live playlist is not a monotonically growing list: a live source serves a sliding
// window, and when the node restarts the source the window restarts at
// #EXT-X-MEDIA-SEQUENCE:0. Both are normal. Ending the stream on either would
// freeze the picture, which is exactly what a viewer sees as "plays a while,
// then stops", so the window is diffed by sequence number and a rewind is
// followed instead of ignored. Transient HTTP failures are retried too: a single
// 5xx or a segment the window just dropped must not end a live stream.
func followHLS(ctx context.Context, plClient, segClient *http.Client, pw *io.PipeWriter, mediaURL string, pl *hlsPlaylist, next int) {
	defer crash.Recover("pull.hls.follow")
	defer pw.Close()
	for {
		for _, seg := range pl.segments {
			if seg.seq < next {
				continue
			}
			if err := downloadSegment(ctx, segClient, seg.url, pw); err != nil {
				if ctx.Err() != nil {
					return
				}
				// A permanent refusal (an expired token's 403, a gone 404) will
				// not heal on the next segment: end the stream with the status so
				// the player shows the failure instead of reconnecting forever.
				var se *StatusError
				if errors.As(err, &se) && se.Permanent() {
					pw.CloseWithError(err)
					return
				}
				// The window may have dropped this segment between the playlist
				// fetch and the download (its session_id expired, for instance).
				// Skip it and refresh rather than ending the stream.
				next = seg.seq + 1
				break
			}
			next = seg.seq + 1
		}
		if pl.end {
			return
		}
		wait := pl.target / 2
		if wait < 500*time.Millisecond {
			wait = 500 * time.Millisecond
		}
		if wait > 3*time.Second {
			wait = 3 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		_, refreshed, err := loadPlaylist(ctx, plClient, mediaURL, 1)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			var se *StatusError
			if errors.As(err, &se) && se.Permanent() {
				pw.CloseWithError(err)
				return
			}
			// A live stream survives a bad playlist fetch: wait and ask again.
			// A permanently dead node is caught by the player's read timeout,
			// which interrupts the read and closes this puller.
			continue
		}
		if len(refreshed.segments) > 0 && len(pl.segments) > 0 &&
			refreshed.segments[0].seq < pl.segments[0].seq {
			// The window's start moved backwards, which a sliding window never
			// does; the source restarted and the sequence went back to zero.
			// Resume from the new window's beginning instead of waiting for
			// numbers that will never come.
			next = refreshed.segments[0].seq
		}
		pl = refreshed
		if !pl.end {
			// A slow segment or a stalled follow leaves whole windows unplayed.
			// Pushing them all through would keep the picture that far behind the
			// live edge for the rest of the session, so resume near the edge.
			next = hlsLiveStart(pl.segments, next, hlsBacklogMax)
		}
	}
}

// loadPlaylist fetches a playlist, following a master playlist to its first
// variant, and returns the URL the media playlist lives at.
func loadPlaylist(ctx context.Context, client *http.Client, rawURL string, depth int) (string, *hlsPlaylist, error) {
	cur := rawURL
	for i := 0; i < depth; i++ {
		body, err := fetchText(ctx, client, cur)
		if err != nil {
			return "", nil, fmt.Errorf("pull: fetch HLS playlist failed: %w", err)
		}
		pl, err := parsePlaylist(cur, body)
		if err != nil {
			return "", nil, err
		}
		if !pl.master {
			return cur, pl, nil
		}
		if len(pl.variants) == 0 {
			return "", nil, errors.New("pull: HLS master playlist has no usable variant")
		}
		cur = pl.variants[0]
	}
	return "", nil, errors.New("pull: HLS playlist nesting too deep")
}

func fetchText(ctx context.Context, client *http.Client, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &StatusError{URL: rawURL, Code: resp.StatusCode, Status: resp.Status}
	}
	// A playlist is a few kilobytes; the cap keeps a wrong address from
	// streaming a whole file into memory.
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

func downloadSegment(ctx context.Context, client *http.Client, rawURL string, w io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &StatusError{URL: rawURL, Code: resp.StatusCode, Status: resp.Status}
	}
	_, err = io.Copy(w, resp.Body)
	return err
}

// parsePlaylist reads the subset of the HLS specification a live stream needs:
// media sequence, target duration, end list and segment URIs, plus master
// playlist variants. Alternative audio renditions (EXT-X-MEDIA TYPE=AUDIO) are
// muxed into the segments by every node this desktop talks to; a playlist that
// separates them would play without sound, not fail. Encrypted playlists
// (EXT-X-KEY with a METHOD other than NONE) are refused as unsupported, and
// EXT-X-DISCONTINUITY is remembered on the segment that starts the new timeline.
func parsePlaylist(baseURL string, body []byte) (*hlsPlaylist, error) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("pull: invalid playlist URL: %w", err)
	}
	text := strings.TrimPrefix(string(body), "\ufeff")
	pl := &hlsPlaylist{target: 2 * time.Second}
	seq := 0
	wantVariant := false
	// EXTINF names the segment that follows it, so the value is held until the
	// URI line arrives. A discontinuity tag likewise marks the next segment.
	nextDur := time.Duration(0)
	nextDisc := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			switch {
			case strings.HasPrefix(line, "#EXT-X-STREAM-INF"):
				pl.master, wantVariant = true, true
			case strings.HasPrefix(line, "#EXT-X-MEDIA-SEQUENCE:"):
				if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "#EXT-X-MEDIA-SEQUENCE:"))); err == nil && n >= 0 {
					seq = n
				}
			case strings.HasPrefix(line, "#EXT-X-TARGETDURATION:"):
				if f, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(line, "#EXT-X-TARGETDURATION:")), 64); err == nil && f > 0 && f < 60 {
					pl.target = time.Duration(f * float64(time.Second))
				}
			case strings.HasPrefix(line, "#EXTINF:"):
				v := strings.TrimPrefix(line, "#EXTINF:")
				if i := strings.IndexByte(v, ','); i >= 0 {
					v = v[:i]
				}
				if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && f > 0 && f < 3600 {
					nextDur = time.Duration(f * float64(time.Second))
				}
			case strings.HasPrefix(line, "#EXT-X-ENDLIST"):
				pl.end = true
			case strings.HasPrefix(line, "#EXT-X-MAP"):
				pl.hasMap = true
			case strings.HasPrefix(line, "#EXT-X-KEY:"):
				// Encrypted segments cannot be decrypted here (the player
				// expects plain MPEG-TS), so refuse the stream up front the
				// same way fMP4-packaged HLS is refused.
				method, ok := hlsAttr(line, "METHOD")
				if !ok || !strings.EqualFold(method, "NONE") {
					if !ok || method == "" {
						method = "unknown"
					}
					return nil, fmt.Errorf("%w (encrypted HLS: %s)", ErrUnsupported, method)
				}
			case line == "#EXT-X-DISCONTINUITY":
				nextDisc = true
			}
			continue
		}
		ref, err := url.Parse(line)
		if err != nil {
			continue
		}
		resolved := base.ResolveReference(ref).String()
		if wantVariant {
			pl.variants = append(pl.variants, resolved)
			wantVariant = false
			continue
		}
		pl.segments = append(pl.segments, hlsSegment{url: resolved, seq: seq, dur: nextDur, disc: nextDisc})
		nextDur = 0
		nextDisc = false
		seq++
	}
	return pl, nil
}

// hlsAttr reads one NAME=VALUE attribute out of an HLS tag's attribute list,
// stripping the quotes around a quoted string value.
func hlsAttr(line, name string) (string, bool) {
	i := strings.IndexByte(line, ':')
	if i < 0 {
		return "", false
	}
	list := line[i+1:]
	for len(list) > 0 {
		part := list
		if j := strings.IndexByte(list, ','); j >= 0 {
			part, list = list[:j], list[j+1:]
		} else {
			list = ""
		}
		eq := strings.IndexByte(part, '=')
		if eq < 0 || !strings.EqualFold(strings.TrimSpace(part[:eq]), name) {
			continue
		}
		v := strings.TrimSpace(part[eq+1:])
		if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
			v = v[1 : len(v)-1]
		}
		return v, true
	}
	return "", false
}

// hlsLiveStart answers the sequence number the follower should resume at so the
// segments it has not played yet cover no more than max stream time. next is
// what it was about to play; the answer is next when the backlog already fits,
// and a later sequence when a stalled follow left whole windows queued.
func hlsLiveStart(segments []hlsSegment, next int, max time.Duration) int {
	first := -1
	for i, seg := range segments {
		if seg.seq >= next {
			first = i
			break
		}
	}
	if first < 0 {
		return next
	}
	total := time.Duration(0)
	keep := next
	// Walking back from the newest segment keeps the newest whole segments and
	// never cuts into one, so the picture resumes at a segment boundary rather
	// than in the middle of a group of pictures.
	for i := len(segments) - 1; i >= first; i-- {
		d := segments[i].dur
		if d <= 0 {
			d = 2 * time.Second
		}
		if total+d > max {
			break
		}
		total += d
		keep = segments[i].seq
		if segments[i].disc {
			// Everything before this segment belongs to the previous timeline;
			// resuming there would stitch two epochs together, so stop here.
			break
		}
	}
	return keep
}
