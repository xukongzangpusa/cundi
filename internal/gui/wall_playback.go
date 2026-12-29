// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/pkg/audio"
	"github.com/xukongzangpusa/cundi/pkg/capture"
	"github.com/xukongzangpusa/cundi/pkg/crash"
	"github.com/xukongzangpusa/cundi/pkg/player"
	"github.com/xukongzangpusa/cundi/pkg/pull"
)

// ---- cell lifecycle ----

// playerDecoding counts the cells that hold a decoder, skipping except (-1 for
// none), which is the cell about to replay. A reconnecting cell waits between
// attempts with its decoder already released, so it does not count.
func (a *App) playerDecoding(except int) int {
	n := 0
	for i := range a.playerPage.cells {
		if i == except {
			continue
		}
		switch a.playerPage.cells[i].state {
		case cellLoading, cellPlaying:
			n++
		}
	}
	return n
}

// playPlayerCell opens the active cell's address through pull and hands the
// bytes to FFmpeg. The pull, the demuxer and (when audible) the output device
// open off the main thread; only the finished player is published back.
func (a *App) playPlayerCell(i int) {
	st := &a.playerPage
	cell := &st.cells[i]
	raw := strings.TrimSpace(cell.addr)
	// Typing a different address detaches the cell from the library row it was
	// playing: the wall must never claim a source it is no longer showing.
	if cell.sourceID != "" && raw != cell.sourceAddr {
		cell.sourceID, cell.sourceName, cell.sourceAddr = "", "", ""
		a.persistWallSlots()
	}
	if raw == "" {
		a.toast(T("err.needUrlFirst"))
		return
	}
	proto := pull.Detect(raw)
	local := proto == "" && isVideoFile(raw)
	switch {
	case proto == "" && !local:
		msg := T("err.protocolUnknown")
		a.toast(msg)
		a.addEvent(eventWarn, i, a.eventText(i, T("err.protocolUnrecognized")))
		return
	case !local && !pull.Supported(proto):
		msg := fmt.Sprintf(T("err.protoNotSupported"), protocolLabel(proto))
		a.toast(msg)
		a.addEvent(eventWarn, i, a.eventText(i, S("err.protocolUnsupported", protocolLabel(proto))))
		return
	}
	if max := a.cfg.Player.MaxStreams; max > 0 && a.playerDecoding(i) >= max {
		a.toast(fmt.Sprintf(T("err.decodeLimit"), max))
		return
	}
	wantAudio := st.audioFocus == i
	a.stopPlayerCell(i)
	// The wall has one sound outlet: a manual play follows the focus, not the
	// cell's own choice, because the choice is the focus. Stopping cleared the
	// focus, so capture it first.
	cell.audio = wantAudio
	cell.proto = proto
	cell.local = local
	// A different file starts with its own captions (or none); replaying the
	// same file keeps the operator's pick.
	if local && a.subtitlePrepare(cell) {
		a.updateCellSubtitle(cell)
	} else {
		a.resetCellSubtitle(cell)
	}
	// An explicit play starts the attempts over; a reconnect keeps counting.
	cell.attempt = 0
	// A local file picks up where it stopped, so a film survives a restart. A
	// capture cannot: it is read forward only, so it always starts over.
	if local {
		if isCaptureAddress(raw) {
			cell.resume = 0
		} else if sec := a.positionOf(raw); sec > 0 {
			cell.resume = time.Duration(sec * float64(time.Second))
		} else {
			cell.resume = 0
		}
	} else {
		cell.resume = 0
	}
	a.openPlayerCell(i)
}

// wallHeightCap is the decoded height a grid cell can use. A cell is a fraction
// of the window, so a 64-split wall has no use for 1080 lines. The cap follows
// the split rather than the window size on purpose: maximising the window must
// never show a picture that was scaled down for the small size, and a cap above
// the cell height costs nothing but a few lines of aliasing.
func wallHeightCap(split int) int {
	switch {
	case split <= 1:
		return 0 // one picture fills the window: keep every line
	case split <= 4:
		return 720
	case split <= 9:
		return 540
	case split <= 16:
		return 360
	case split <= 36:
		return 240
	default:
		return 180
	}
}

// videoHeightCapFor is the cap for one cell: the focused window fills the frame,
// so it decodes at the source resolution.
func (a *App) videoHeightCapFor(i int) int {
	if i == a.focusCell {
		return 0
	}
	return wallHeightCap(a.playerPage.split)
}

// syncVideoHeight re-applies the caps to the streams already open, so a split
// change or entering the focus layer re-scales instead of reopening: player's
// SetMaxHeight rebuilds the scale context on the next frame.
func (a *App) syncVideoHeight() {
	st := &a.playerPage
	wall := wallHeightCap(st.split)
	for i := 0; i < st.split; i++ {
		s := st.cells[i].stream
		if s == nil {
			continue
		}
		if i == a.focusCell {
			s.SetMaxHeight(0)
			continue
		}
		s.SetMaxHeight(wall)
	}
}

// openPlayerCell runs one attempt for a cell: pull, decode, publish. The attempt
// is the cell's seq, so a stop, clear or resplit while it opens makes the result
// drop itself instead of reviving a stream nothing watches. A failure goes
// through playerCellFailed, which decides between retrying and staying failed.
func (a *App) openPlayerCell(i int) {
	cell := &a.playerPage.cells[i]
	raw := strings.TrimSpace(cell.addr)
	cell.seq++
	cell.resumeOnRestore = false
	seq := cell.seq
	cell.state, cell.err = cellLoading, nil
	a.ensurePlayWatch()
	a.cellLog(i, eventInfo, T("msg.connectingPrefix")+raw)
	timeout := a.cfg.Player.Timeout.D()
	rtspTransport := a.cfg.Player.RTSPTransport
	wantAudio := a.playerPage.audioOn && cell.audio
	start := cell.resume
	// Everything the goroutine below touches is snapshotted here, on the main
	// thread: stopping, clearing or restarting the cell writes to it while this
	// attempt is still opening, and reading the struct from another goroutine
	// is a data race even when the value looks stable.
	local := cell.local
	lowLatency := a.lowLatency
	latency := audioLatency(cell, lowLatency)
	// The window's remembered level is read here too: the goroutine must not
	// touch the grid state while the operator drags the slider.
	volume := a.cellVolume(cell)
	// The decoder's height cap is read here, on the main thread, so the goroutine
	// below never reads the grid state while the wall is being redrawn.
	wantHeight := a.videoHeightCapFor(i)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	// Stopping the cell cancels this attempt instead of waiting out its timeout.
	cell.cancel = cancel
	a.playerChanged()
	go func() {
		defer crash.Recover("gui.openStream")
		defer cancel()
		opts := []player.Option{
			player.WithTimeout(timeout),
			player.WithMaxHeight(wantHeight),
			player.WithHardwareDecode(a.cfg.Player.HardwareDecode),
		}
		if local {
			// A file resumes where it stopped, and keeps its sound about a
			// third of a second ahead of the picture so the interleaved reads
			// never starve the device.
			opts = append(opts, player.WithStart(start), player.WithAudioPrefill(localAudioPrefill))
		} else if lowLatency {
			// A live pull opts into the shortest path: the decoder does not hold
			// pictures back for reordering, and the picture does not wait for sound.
			opts = append(opts, player.WithLowLatency())
		}
		var sink *audio.Device
		if wantAudio {
			if d, derr := audio.OpenWithLatency(latency); derr == nil {
				d.SetVolume(volume)
				d.SetDropWhenFull(!local && lowLatency)
				sink = d
				opts = append(opts, player.WithAudio(d))
			} else if a.log != nil {
				a.log.Warn("audio output unavailable", "err", derr)
			}
		}
		// A local file is handed to FFmpeg directly; a network address is pulled
		// by internal/pull first, so FFmpeg only ever sees a byte stream.
		var (
			ps      *pull.Stream
			s       *player.Stream
			err     error
			capInfo *capture.Info
		)
		if local {
			// A file that is gone or unreadable is reported as such before the
			// decoder is asked: FFmpeg answers a missing file on a path with
			// non-ASCII characters with a vague "Illegal byte sequence", which
			// reads like a codec problem instead of a missing file.
			path := localFilePath(raw)
			if _, statErr := os.Stat(path); statErr != nil {
				err = fmt.Errorf(T("err.localFileUnavailable"), statErr)
			} else if capture.IsCaptureFile(path) || capture.SniffFile(path) {
				// A capture is not a container FFmpeg opens: it is a recording of
				// the wire, so the RTP payloads are read back out here and the
				// resulting PS stream is what the demuxer sees.
				var cs *capture.Stream
				cs, capInfo, err = capture.Open(path)
				if err == nil {
					// The PS stream comes out of a pipe, so FFmpeg cannot report
					// a length; the packets' timestamps already say how long the
					// recording is, and the transport bar needs that to show a
					// clock instead of treating the capture as live.
					capOpts := append(append([]player.Option{}, opts...), player.WithDuration(capInfo.Duration))
					s, err = player.OpenSource(ctx, cs, cs.Format(), capOpts...)
				}
			} else {
				s, err = player.Open(ctx, path, opts...)
			}
		} else {
			ps, err = pull.Open(ctx, raw,
				pull.WithTimeout(timeout),
				pull.WithRTSPTransport(rtspTransport),
			)
			if err == nil {
				s, err = player.OpenSource(ctx, ps, ps.Format(), opts...)
			}
		}
		if err != nil {
			if ps != nil {
				_ = ps.Close()
			}
			if sink != nil {
				_ = sink.Close()
			}
			a.post(func() {
				if cell.seq != seq {
					return
				}
				// The findings explain the failure even when the decoder never
				// opened: the capture is readable, its contents are the problem.
				a.reportCapture(i, capInfo)
				a.playerCellFailed(i, err)
			})
			return
		}
		a.post(func() {
			if cell.seq != seq {
				go func() {
					defer crash.Recover("gui.closeStaleStream")
					_ = s.Close()
				}()
				if sink != nil {
					_ = sink.Close()
				}
				return
			}
			a.reportCapture(i, capInfo)
			// probe closed the sink when the stream had no audio track.
			if sink != nil && !s.AudioEnabled() {
				_ = sink.Close()
				sink = nil
				cell.audio = false
				a.toast(T("msg.noAudioPictureOnly"))
			}
			vp, verr := ui.NewVideoPlayer(s)
			if verr != nil {
				_ = s.Close()
				if sink != nil {
					_ = sink.Close()
				}
				a.playerCellFailed(i, verr)
				return
			}
			cell.stream, cell.video, cell.sink = s, vp, sink
			cell.state, cell.err = cellPlaying, nil
			cell.paused = false
			// A recording that outlived the last stream picks this one up.
			a.attachCellRecorder(cell)
			if img := s.Snapshot(); img != nil {
				cell.snap = ui.NewBitmap(img)
				// The first frame of a pull joins the stills on disk too, so the
				// folder holds what the window last opened even without 抓图.
				a.keepSnapshot(cell.addr, snapshotName(cell), img)
			}
			cell.startAt = s.StartOffset()
			cell.playAddr = raw
			cell.seekSet, cell.seekDrag = false, false
			// The picture is playing now: publish the cue at the starting
			// position, whether the file resumed or started over.
			a.attachSubtitle(cell)
			if local && cell.startAt > 0 {
				a.toast(fmt.Sprintf(T("msg.resuming"), a.cellName(i), mediaClock(cell.startAt)))
			}
			// The log lines carry what FFmpeg reported, so the 流信息 dialog shows
			// the same values the decoder is running.
			info := s.Info()
			a.cellLog(i, eventInfo, fmt.Sprintf(T("msg.videoReady"),
				codecLabel(info.Video.Codec, ""), resolutionLabel(info.Video.Width, info.Video.Height),
				frameRateLabel(info.Video.FrameRate)))
			if info.HasAudio {
				a.cellLog(i, eventInfo, fmt.Sprintf(T("msg.audioReady"),
					codecLabel(info.Audio.Codec, ""), sampleRateLabel(info.Audio.SampleRate)))
			}
			// A recovery after steady play starts the backoff over, so a later
			// drop retries soon. A source that connects and ends at once never
			// earns that reset: its previous session was too short, and the
			// count keeps growing toward the capped pace.
			prevPlay := cell.playedAt
			cell.playedAt = time.Now()
			if !prevPlay.IsZero() && time.Since(prevPlay) >= stablePlayReset {
				cell.attempt = 0
			}
			// A real play is what the 最近打开 group sorts by.
			a.touchPlayed(cell.sourceID)
			// Focus or the global switch may have moved while this opened.
			a.syncPlayerCellAudio(cell)
			if a.minimizePaused {
				a.pauseCellForMinimize(cell)
			}
			a.ensurePlayWatch()
			a.playerChanged()
		})
	}()
}

// playerCellFailed ends one playback session on the main thread: it frees the
// decoder and the output device first, then either waits for the next attempt
// (transient) or shows the failure (an explicit refusal, or reconnecting off).
func (a *App) playerCellFailed(i int, err error) {
	cell := &a.playerPage.cells[i]
	// A seek or restart is reopening the file beside the running stream. The old
	// decoder reaching its end (or failing) must not release the cell here: that
	// would bump the seq, discard the pending swap and forget the seek target.
	// The reopen retires the old chain itself; if it fails, the next frame
	// reports the old stream's state again.
	if cell.seekSet {
		return
	}
	a.releasePlayerCell(cell)
	// A local file reaching its end is a finished play, not a failure to retry.
	if cell.local && errors.Is(err, errStreamEnded) {
		// Its place is done with: a later play starts from the beginning unless
		// it loops, which restarts it now.
		a.forgetPosition(cell.addr)
		if cell.loop && strings.TrimSpace(cell.addr) != "" {
			cell.state, cell.err = cellLoading, nil
			cell.seekSet, cell.seekDrag = false, false
			cell.startAt, cell.resume = 0, 0
			// Reopening the file gives the loop a clean sink and decoder, which
			// is what keeps the sound in step after a long play.
			cell.audio = a.playerPage.audioFocus == i
			a.cellLog(i, eventInfo, T("msg.loopRestart"))
			a.openPlayerCell(i)
			a.playerChanged()
			return
		}
		cell.state, cell.err = cellEmpty, nil
		cell.audio = false
		cell.startAt = 0
		// The film is over and the slot reads empty: the recording is saved here
		// rather than left writing into a cell nothing plays.
		a.stopCellRecordingQuiet(i)
		a.cellLog(i, eventInfo, T("msg.localEnded"))
		a.toast(a.cellName(i) + T("frag.localEndedSuffix"))
		a.playerChanged()
		return
	}
	// A local file cannot heal by waiting: a missing file, a codec this build
	// lacks or a damaged container stays that way, so it fails at once instead of
	// counting reconnects for a file that will never open.
	if !a.retryable(err) || cell.local {
		cell.state, cell.err = cellError, err
		// The cell is dead, not reconnecting: the recording is saved instead of
		// writing into a window that will not play again.
		a.stopCellRecordingQuiet(i)
		if cell.local {
			a.cellLog(i, eventError, T("err.localPlayFailed")+message(err))
			a.addEvent(eventError, i, a.eventText(i, S("err.localPlayFailedArg", message(err))))
		} else {
			a.cellLog(i, eventError, T("err.pullFailed")+message(err))
			a.addEvent(eventError, i, a.eventText(i, S("err.pullFailedArg", message(err))))
		}
		a.playerChanged()
		return
	}
	// The backoff is cleared on the next successful open, and only when this
	// session played steadily (see the publish path). A source that connects
	// and ends at once keeps the count growing toward the capped pace instead
	// of re-pulling at reconnect_min forever.
	cell.playedAt = time.Time{}
	cell.attempt++
	cell.state, cell.err = cellReconnecting, err
	a.cellLog(i, eventWarn, fmt.Sprintf(T("msg.reconnectInterrupted"), cell.attempt, message(err)))
	a.addEvent(eventWarn, i, a.eventText(i, S("msg.reconnectAttempt", cell.attempt, message(err))))
	seq := cell.seq
	cell.retry = time.AfterFunc(a.reconnectDelay(cell.attempt), func() {
		a.post(func() {
			if cell.seq != seq {
				return
			}
			cell.retry = nil
			a.openPlayerCell(i)
		})
	})
	a.playerChanged()
}

// releasePlayerCell detaches a cell's player, stream and device on the main
// thread and frees them off it, so closing a large grid never stalls the view.
// It leaves the cell's address, desired audio state and error alone. It also
// drops the attempt in flight and any pending retry: after this returns, no
// goroutine of the old attempt can bring the stream back.
func (a *App) releasePlayerCell(cell *playerCell) {
	cell.seq++
	cell.resumeOnRestore = false
	if cell.retry != nil {
		cell.retry.Stop()
		cell.retry = nil
	}
	if cell.cancel != nil {
		cell.cancel()
		cell.cancel = nil
	}
	vp, s, sink := cell.video, cell.stream, cell.sink
	cell.video, cell.stream, cell.sink = nil, nil, nil
	// The cue goes with the picture; the chosen subtitle stays for the next open.
	a.clearSubtitleView(cell)
	if vp == nil && s == nil && sink == nil {
		return
	}
	// VideoPlayer.Close touches MyGo's main-thread timer map (cancelTick ->
	// windowHost.after's delete); calling it off-thread races with the UI's own
	// timer callbacks and ends the process with "concurrent map writes", a fatal
	// error recover() cannot catch. So the player is closed here on the main
	// thread, after interrupting the blocking read so the decoder leaves FFmpeg
	// before Close waits for it. Close owns the stream when a player exists.
	// Only the audio device and an orphan stream are released off-thread.
	if vp != nil {
		if s != nil {
			s.Interrupt()
		}
		vp.Close()
	} else if s != nil {
		go func() {
			defer crash.Recover("gui.stopCell")
			_ = s.Close()
		}()
	}
	if sink != nil {
		go func() {
			defer crash.Recover("gui.stopSink")
			_ = sink.Close()
		}()
	}
}

// stopPlayerCell releases the cell's stream and device. A pull that is still
// opening sees the new seq and drops itself.
func (a *App) stopPlayerCell(i int) {
	st := &a.playerPage
	cell := &st.cells[i]
	if cell.stream != nil || cell.state == cellLoading || cell.state == cellReconnecting {
		a.cellLog(i, eventInfo, T("msg.stoppedReleased"))
	}
	// A local file keeps its place, so 播放 picks the film up where it was.
	a.storeLocalPosition(cell)
	// The recording ends with the cell: the writer flushes what it holds before
	// the cell's address is let go, so the file is on disk by the time the slot
	// reads empty.
	a.stopCellRecordingQuiet(i)
	a.releasePlayerCell(cell)
	cell.state, cell.err = cellEmpty, nil
	cell.attempt = 0
	cell.playedAt = time.Time{}
	cell.paused = false
	cell.audio = false
	cell.seekSet, cell.seekDrag = false, false
	cell.startAt = 0
	cell.playAddr = ""
	if st.audioFocus == i {
		st.audioFocus = -1
	}
}

func (a *App) clearPlayerCell(i int) {
	a.stopPlayerCell(i)
	cell := &a.playerPage.cells[i]
	cell.addr = ""
	cell.proto = ""
	cell.snap = nil
	cell.paused = false
	cell.sourceID, cell.sourceName, cell.sourceAddr = "", "", ""
	cell.local = false
	cell.audio = false
	a.resetCellSubtitle(cell)
	if a.subtitleOpen && a.subtitleCell == i {
		a.closeSubtitleDialog()
	}
	a.persistWallSlots()
	a.playerChanged()
	a.touchLib()
}

// stopPlayerCells releases every cell; leaving the page and quitting call it.
func (a *App) stopPlayerCells() {
	for i := range a.playerPage.cells {
		a.stopPlayerCell(i)
	}
}

func (a *App) pauseForMinimize() {
	if !a.minimizePause || a.minimizePaused {
		return
	}
	a.minimizePaused = true
	for i := range a.playerPage.cells {
		cell := &a.playerPage.cells[i]
		a.pauseCellForMinimize(cell)
		if cell.sink != nil {
			cell.sink.SetMuted(true)
		}
	}
	a.playerChanged()
}

func (a *App) pauseCellForMinimize(cell *playerCell) {
	if cell.video == nil || !cell.video.Playing() {
		return
	}
	cell.video.Pause()
	cell.resumeOnRestore = true
	if cell.sink != nil {
		cell.sink.SetMuted(true)
	}
	if cell.local {
		a.storeLocalPosition(cell)
	}
}

func (a *App) resumeAfterMinimize() {
	if !a.minimizePaused {
		return
	}
	a.minimizePaused = false
	for i := range a.playerPage.cells {
		cell := &a.playerPage.cells[i]
		if cell.resumeOnRestore {
			cell.resumeOnRestore = false
			if cell.video != nil && !cell.video.Ended() {
				cell.video.Play()
			}
		}
		if cell.sink != nil {
			cell.sink.SetMuted(cell.local && cell.paused)
		}
	}
	a.playerChanged()
}

// ---- local playback: transport, seeking and the remembered place ----

const (
	// liveLowLatency is the sound queue a live low-latency cell opens with: two
	// buffers. Its writes never block (the device drops a burst), so the queue
	// only has to cover the device's own pacing.
	liveLowLatency = 40 * time.Millisecond
	// localAudioLatency is how much sound a local file keeps queued behind the
	// device. A file is read in bursts as its packets interleave with the
	// picture, and a software HEVC decoder can stall a few hundred milliseconds;
	// 800 ms rides that out without a delay the operator would notice (the audio
	// clock subtracts what the device holds, so the picture stays in sync).
	localAudioLatency = 800 * time.Millisecond
	// localAudioPrefill is how far the demuxer runs ahead to fill that queue.
	localAudioPrefill = 600 * time.Millisecond
	// defaultSeekSeconds is how far a local file moves when no step was chosen.
	defaultSeekSeconds = 5
	// positionResumeMin is the least a file must have played to be worth
	// resuming; positionSaveEvery is how often its place is written.
	positionResumeMin = 3 * time.Second
	positionSaveEvery = 5 * time.Second
)

// seekStep is how far the transport's ± buttons and the arrow keys move a local
// file, from 播放 → 快进/快退步长.
func (a *App) seekStep() time.Duration {
	return time.Duration(a.seekStepSeconds()) * time.Second
}

// seekStepSeconds is the stored step, or the 5 s default.
func (a *App) seekStepSeconds() int {
	if a.seekSeconds <= 0 {
		return defaultSeekSeconds
	}
	return a.seekSeconds
}

// setSeekStep stores the step the operator picked.
func (a *App) setSeekStep(sec int) {
	if sec <= 0 {
		sec = defaultSeekSeconds
	}
	a.seekSeconds = sec
	a.savePrefs()
	a.touchTransport()
}

// localSeekBase is where a relative seek starts: the target already pending, so
// repeated presses accumulate instead of repeating the same move.
func (a *App) localSeekBase(cell *playerCell) time.Duration {
	if cell.seekSet {
		return cell.seekTo
	}
	return a.localPosition(cell)
}

// seekLocalBy moves a local window by delta, reporting false when it holds no
// local file (so the arrow keys fall back to moving the selection).
func (a *App) seekLocalBy(i int, delta time.Duration) bool {
	if i < 0 || i >= a.playerPage.split {
		return false
	}
	cell := &a.playerPage.cells[i]
	if !cell.local || cell.video == nil || cell.stream == nil {
		return false
	}
	a.seekLocalCell(i, a.localSeekBase(cell)+delta)
	// The steps run from the keyboard most of the time: bring the bar up so the
	// jump is visible, then let it fade on its own.
	a.chromeShownAt = time.Now()
	a.after("wall-idle", wallIdle, a.updateChrome)
	a.updateChrome()
	return true
}

// audioLatency is the output queue a cell asks for: a file gets more than a
// live stream, and a low-latency live cell gets the shortest queue. Zero means
// the device's default.
func audioLatency(cell *playerCell, lowLatency bool) time.Duration {
	if cell.local {
		return localAudioLatency
	}
	if lowLatency {
		return liveLowLatency
	}
	return 0
}

// localPosition is where a cell's file is now: the offset it opened at plus the
// player's own position.
func (a *App) localPosition(cell *playerCell) time.Duration {
	if cell.video == nil {
		return cell.startAt
	}
	pos := cell.startAt + cell.video.Position()
	if total := cell.video.Duration(); total > 0 && pos > total {
		pos = total
	}
	return pos
}

// storeLocalPosition writes where a local cell's file is, when that place is
// worth returning to: past the first few seconds and not all but finished. It
// keys on the address the stream opened with, so a row bound over the cell is
// never credited with the old file's place.
func (a *App) storeLocalPosition(cell *playerCell) {
	// A capture has no seekable place to remember; storing one would make the
	// next play ask a pipe to start at an offset it cannot reach.
	if !cell.local || cell.video == nil || a.cellHoldsCapture(cell) {
		return
	}
	path := cell.playAddr
	if path == "" {
		path = cell.addr
	}
	pos := a.localPosition(cell)
	total := cell.video.Duration()
	if pos < positionResumeMin || (total > 0 && pos > total-5*time.Second) {
		return
	}
	a.rememberPosition(path, pos.Seconds())
}

// localPlaying reports whether any visible local file is running.
func (a *App) localPlaying() bool {
	for i := 0; i < a.playerPage.split; i++ {
		cell := &a.playerPage.cells[i]
		if cell.local && cell.video != nil && cell.video.Playing() {
			return true
		}
	}
	return false
}

// armPlayWatch keeps a 100 ms watchdog running while any window is loading or
// playing. mygo 1.0 repaints only when a signal changes, so a stream that ended
// or failed is noticed here instead of on a paint pass; the same timer moves
// the local transport's progress line while its bar is on screen, and never
// runs when nothing is playing.
func (a *App) armPlayWatch(c *ui.Context) {
	if a.watchArmed {
		return
	}
	a.watchArmed = true
	a.playWatchTick(c)
}

// playWatchTick runs one watchdog pass and reschedules itself while anything is
// still decoding. watchArmed stays set for the whole chain: a rebuild triggered
// from inside the pass (a cell failing, the chrome redrawing) calls armPlayWatch
// again, and it must see the running chain instead of starting a second one.
func (a *App) playWatchTick(c *ui.Context) {
	var tick func()
	tick = func() {
		active := false
		for i := 0; i < a.playerPage.split; i++ {
			cell := &a.playerPage.cells[i]
			if cell.state != cellPlaying || cell.video == nil {
				continue
			}
			active = true
			if err := ui.Untrack(cell.video.Err); err != nil {
				a.playerCellFailed(i, err)
				continue
			} else if ui.Untrack(cell.video.Ended) {
				a.playerCellFailed(i, errStreamEnded)
				continue
			}
			// The subtitle cue follows the picture on the same pass; it repaints
			// only when the cue, its size or its placement changed.
			a.updateCellSubtitle(cell)
		}
		a.watchTicks++
		if active || a.playerDecoding(-1) > 0 {
			c.After(100*time.Millisecond, tick)
			return
		}
		a.watchArmed = false
	}
	c.After(100*time.Millisecond, tick)
}

// tickLocalPositions writes the place of every playing file about every five
// seconds, so a crash or a power cut costs at most that much progress. It arms
// one timer instead of asking for a redraw: writing a number to disk must not
// replace the elements under the pointer or remount the video views.
func (a *App) tickLocalPositions() {
	if !a.localPlaying() {
		return
	}
	if wait := positionSaveEvery - time.Since(a.positionsAt); wait > 0 {
		a.armPositionSave(ui.Current(), wait)
		return
	}
	a.savePositionsNow()
	if a.localPlaying() {
		a.armPositionSave(ui.Current(), positionSaveEvery)
	}
}

// savePositionsNow stores every playing local file's place on the main thread.
func (a *App) savePositionsNow() {
	a.positionsAt = time.Now()
	for i := 0; i < a.playerPage.split; i++ {
		cell := &a.playerPage.cells[i]
		if cell.state == cellPlaying && cell.video != nil && cell.video.Playing() {
			a.storeLocalPosition(cell)
		}
	}
}

// armPositionSave keeps one position-save timer running while a local file
// plays, rescheduling itself without redrawing the wall.
func (a *App) armPositionSave(c *ui.Context, wait time.Duration) {
	if a.posArmed {
		return
	}
	a.posArmed = true
	var tick func()
	tick = func() {
		a.posArmed = false
		a.savePositionsNow()
		if a.localPlaying() {
			a.posArmed = true
			c.After(positionSaveEvery, tick)
		}
	}
	c.After(wait, tick)
}

// seekLocalCell moves a file to target. MyGo's own Seek decodes from the start
// up to the target, which a two-hour film cannot afford; the stream is reopened
// at the offset instead, and the old picture keeps playing until the new one is
// ready, so the transport never blinks out.
func (a *App) seekLocalCell(i int, target time.Duration) {
	st := &a.playerPage
	cell := &st.cells[i]
	if !cell.local || cell.video == nil || cell.stream == nil {
		return
	}
	if total := cell.video.Duration(); total > 2*time.Second && target > total-time.Second {
		target = total - time.Second
	}
	if target < 0 {
		target = 0
	}
	// The bar shows the target from the moment of the click until the new
	// position is playing, so the knob never springs back to the old place.
	cell.seekTo, cell.seekSet, cell.seekDrag = target, true, false
	cell.resume = target
	// A capture has no saved place to return to; only a real file's position
	// outlives the session.
	if !a.cellHoldsCapture(cell) {
		if target >= positionResumeMin {
			a.rememberPosition(cell.addr, target.Seconds())
		} else {
			a.forgetPosition(cell.addr)
		}
	}
	a.cellLog(i, eventInfo, T("msg.seekToPrefix")+mediaClock(target))
	a.reopenLocalCell(i, target)
}

// reopenLocalCell opens the file at target beside the running stream and swaps
// it in when the first picture is ready. The old decoder and device are closed
// afterwards, off the main thread, so a seek keeps both picture and sound up to
// the moment the new position takes over, and the transport bar never vanishes.
func (a *App) reopenLocalCell(i int, target time.Duration) {
	st := &a.playerPage
	cell := &st.cells[i]
	raw := strings.TrimSpace(cell.addr)
	if raw == "" {
		return
	}
	oldVP, oldS, oldSink := cell.video, cell.stream, cell.sink
	wasPaused := cell.video != nil && !cell.video.Playing() && !cell.video.Ended()
	cell.seq++
	seq := cell.seq
	timeout := a.cfg.Player.Timeout.D()
	// The reopen is a fresh stream, so it needs the same height cap the first
	// open gave this cell; without it a seek in a multi-cell wall would decode
	// at the source resolution.
	wantHeight := a.videoHeightCapFor(i)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	cell.cancel = cancel
	a.playerChanged()
	go func() {
		defer crash.Recover("gui.openLocalSeek")
		defer cancel()
		var (
			s        *player.Stream
			err      error
			capStart time.Duration
		)
		isCap := isCaptureAddress(raw)
		if isCap {
			// A capture is reread and entered at the key frame nearest before
			// the target: a PS stream cannot be joined anywhere else, and the
			// packets' own clock says where that key frame sits.
			var cs *capture.Stream
			var capInfo *capture.Info
			cs, capInfo, err = capture.OpenFrom(localFilePath(raw), target)
			if err == nil {
				capStart = cs.Start()
				capOpts := append([]player.Option{},
					player.WithTimeout(timeout),
					player.WithMaxHeight(wantHeight),
					player.WithHardwareDecode(a.cfg.Player.HardwareDecode),
					player.WithAudioPrefill(localAudioPrefill),
					player.WithDuration(capInfo.Duration))
				s, err = player.OpenSource(ctx, cs, cs.Format(), capOpts...)
			}
		} else {
			s, err = player.Open(ctx, localFilePath(raw),
				player.WithTimeout(timeout),
				player.WithMaxHeight(wantHeight),
				player.WithHardwareDecode(a.cfg.Player.HardwareDecode),
				player.WithStart(target),
				player.WithAudioPrefill(localAudioPrefill))
		}
		if err != nil {
			a.post(func() {
				if cell.seq == seq {
					// The old stream keeps playing where it was; drop the pending
					// target so the bar follows it again.
					cell.seekSet, cell.seekDrag = false, false
					a.toast(T("err.seekFailed") + message(err))
					a.playerChanged()
				}
			})
			return
		}
		a.post(func() {
			if cell.seq != seq {
				go func() {
					defer crash.Recover("gui.closeStaleSeekStream")
					_ = s.Close()
				}()
				return
			}
			vp, verr := ui.NewVideoPlayer(s)
			if verr != nil {
				go func() {
					defer crash.Recover("gui.closeFailedSeekStream")
					_ = s.Close()
				}()
				a.toast(T("err.seekFailed") + message(verr))
				a.playerChanged()
				return
			}
			cell.stream, cell.video, cell.sink = s, vp, nil
			cell.state, cell.err = cellPlaying, nil
			cell.paused = false
			// A recording keeps running across a seek: the recorder is still
			// open, so the new stream must be the one feeding it.
			a.attachCellRecorder(cell)
			if img := s.Snapshot(); img != nil {
				cell.snap = ui.NewBitmap(img)
			}
			if isCap {
				// The pipe itself starts at zero, but the bytes are the capture
				// from capStart on, so the clock must say so.
				cell.startAt = capStart
			} else {
				cell.startAt = s.StartOffset()
			}
			cell.playAddr = raw
			cell.seekSet, cell.seekDrag = false, false
			cell.resume = target
			// The new stream starts at the seek target: repaint the cue there.
			a.attachSubtitle(cell)
			if wasPaused {
				a.composePausedStill(cell, s)
				cell.paused = true
				vp.Pause()
				a.clearSubtitleView(cell)
			}
			// Retire the old chain only now that the new one shows a picture.
			// VideoPlayer.Close must run on the main thread (see
			// releasePlayerCell): a seek that closes the old decoder off-thread
			// races with MyGo's timer map and kills the whole app. Interrupt the
			// blocking read first, then close the player here; only the audio
			// device and an orphan stream need a goroutine of their own.
			if oldVP != nil {
				if oldS != nil {
					oldS.Interrupt()
				}
				oldVP.Close()
			} else if oldS != nil {
				go func() {
					defer crash.Recover("gui.closeOldStream")
					_ = oldS.Close()
				}()
			}
			if oldSink != nil {
				go func() {
					defer crash.Recover("gui.closeOldSink")
					_ = oldSink.Close()
				}()
			}
			a.syncPlayerCellAudio(cell)
			if wasPaused && cell.sink != nil {
				cell.sink.SetMuted(true)
			}
			if a.minimizePaused {
				a.pauseCellForMinimize(cell)
			}
			a.ensurePlayWatch()
			a.playerChanged()
		})
	}()
}

// restartLocalCell plays a file again from its first frame, forgetting the place
// it had reached. It uses the same swap as a seek, so the picture never blanks.
func (a *App) restartLocalCell(i int) {
	cell := &a.playerPage.cells[i]
	if !cell.local || cell.video == nil || cell.stream == nil {
		return
	}
	if a.cellHoldsCapture(cell) {
		// There is no offset to reopen at, but starting over is just another
		// open: stop the old read and let the cell pull the capture again.
		a.stopPlayerCell(i)
		a.playPlayerCell(i)
		return
	}
	a.forgetPosition(cell.addr)
	cell.resume = 0
	cell.seekTo, cell.seekSet = 0, true
	a.cellLog(i, eventInfo, T("wall.playFromStart"))
	a.reopenLocalCell(i, 0)
}

// toggleLocalPause holds or resumes a local file. Pausing stops the reads that
// feed the device, so the sink is muted as well: the third of a second it still
// holds would otherwise play on after the picture stops.
func (a *App) toggleLocalPause(cell *playerCell) {
	if cell.video == nil {
		return
	}
	cell.resumeOnRestore = false
	if cell.video.Playing() {
		a.composePausedStill(cell, cell.stream)
		cell.video.Pause()
		cell.paused = true
		if cell.sink != nil {
			cell.sink.SetMuted(true)
		}
		a.storeLocalPosition(cell)
	} else {
		cell.video.Play()
		cell.paused = false
		if cell.sink != nil {
			cell.sink.SetMuted(false)
		}
	}
	a.playerChanged()
}

// localTransportCell is the window the transport controls: the selected one
// while it plays a local file, otherwise the first such window.
func (a *App) localTransportCell() int {
	st := &a.playerPage
	if cell := &st.cells[st.active]; cell.local && cell.video != nil && cell.stream != nil {
		return st.active
	}
	for i := 0; i < st.split; i++ {
		cell := &st.cells[i]
		if cell.local && cell.video != nil && cell.stream != nil {
			return i
		}
	}
	return -1
}

// setPlayerSplit resizes the grid. Shrinking stops the slots that fall outside
// the new layout so no stream keeps pulling unseen; they keep their address, so
// growing the grid again reopens them without the operator retyping anything.
func (a *App) setPlayerSplit(next int) {
	st := &a.playerPage
	old := st.split
	if next == old {
		return
	}
	// The caption picker belongs to a window index that may move or vanish with
	// the resize; closing it is the honest answer.
	a.closeSubtitleDialog()
	// The inspectors follow a slot that still exists after the resize.
	if a.streamInfo.cell >= next {
		a.streamInfo.cell = next - 1
	}
	if a.propsCell >= next {
		a.propsCell = next - 1
	}
	// 多分屏 → 1 分屏 keeps the window the operator had selected: it moves into
	// the single slot and starts there, instead of the grid falling back to the
	// first window's picture.
	if next == 1 && old > 1 && st.active > 0 {
		keep := st.active
		for i := 0; i < old; i++ {
			a.stopPlayerCell(i)
		}
		seq := st.cells[0].seq
		if k := st.cells[keep].seq; k > seq {
			seq = k
		}
		st.cells[0] = st.cells[keep]
		// The copied slot must not answer to either old slot's goroutines: a
		// seq past both drops the opens still in flight, and audioOpening
		// belongs to a device open the stop already discarded.
		st.cells[0].seq = seq + 1
		st.cells[0].audioOpening = false
		st.cells[keep] = playerCell{seq: seq + 1}
		st.split = 1
		// The kept window is the operator's selection, so it keeps the focus
		// and the sound. Focus is set before the play so the open builds its
		// audio chain, and set again after it because stopping the cell cleared
		// the focus on the way.
		st.active, st.audioFocus = 0, 0
		// The volume signals are keyed by cell address; the copy above changed
		// what cells[0] holds, so its cached level and the vacated slot's must
		// follow the new values.
		if sig := a.volSigs[&st.cells[0]]; sig != nil {
			sig.Set(a.cellVolume(&st.cells[0]))
		}
		if sig := a.volSigs[&st.cells[keep]]; sig != nil {
			sig.Set(a.cellVolume(&st.cells[keep]))
		}
		if strings.TrimSpace(st.cells[0].addr) != "" {
			a.playPlayerCell(0)
		}
		st.audioFocus = 0
		a.selectPlayerCell(0)
		a.syncVideoHeight()
		a.playerFocusAudio()
		a.savePrefs()
		a.refreshMenu()
		a.afterSplitChange()
		return
	}
	if next < old {
		for i := next; i < old; i++ {
			a.stopPlayerCell(i)
		}
	}
	st.split = next
	if next > old {
		for i := old; i < next; i++ {
			if strings.TrimSpace(st.cells[i].addr) != "" {
				a.playPlayerCell(i)
			}
		}
	}
	if st.active >= next {
		st.active = 0
	}
	if st.audioFocus >= next {
		// The sound outlet sat on a slot that no longer exists: hand it to the
		// surviving selection instead of leaving the wall silent.
		st.audioFocus = st.active
	}
	a.syncVideoHeight()
	a.playerFocusAudio()
	a.savePrefs()
	a.refreshMenu()
	a.afterSplitChange()
}

// afterSplitChange publishes a grid resize to the wall and restarts its
// entrance slide when the wall is in the normal view.
func (a *App) afterSplitChange() {
	if !a.bareMode && !a.gridFullScreen {
		a.startGridEnter()
	} else if a.enterProg != nil {
		a.enterProg.Set(1)
	}
	a.touchWall()
	a.playerChanged()
}

// ensurePlayWatch starts the playback watchdog if it is not already running and
// a context can schedule it.
func (a *App) ensurePlayWatch() {
	if a.watchArmed {
		return
	}
	c := currentCtx()
	if c == nil {
		c = a.mainCtx
	}
	if c == nil {
		return
	}
	a.armPlayWatch(c)
}
