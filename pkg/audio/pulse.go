// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

//go:build linux && (amd64 || arm64)

package audio

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The Linux output is PulseAudio's simple API, loaded at run time with purego
// (no cgo of its own). PipeWire's pulse server speaks the same protocol, so a
// stock Ubuntu desktop works without libpulse-dev installed. One handle per
// stream, like waveOut: the server mixes several players together.

const (
	paStreamPlayback = 1
	paSampleS16LE    = 3
)

// Bound Close; the pump releases the handle if an in-flight write returns late.
var pulseCloseTimeout = 2 * time.Second

type paSampleSpec struct {
	format   int32
	rate     uint32
	channels uint8
}

type paBufferAttr struct {
	maxLength, tLength, preBuf, minReq, fragSize uint32
}

var (
	pulseLoad sync.Once
	pulseErr  error

	paSimpleNew        func(server, name *byte, dir int32, dev, stream *byte, spec *paSampleSpec, chmap, attr unsafe.Pointer, err *int32) uintptr
	paSimpleWrite      func(s uintptr, data unsafe.Pointer, bytes uintptr, err *int32) int32
	paSimpleGetLatency func(s uintptr, err *int32) uint64
	paSimpleFlush      func(s uintptr, err *int32) int32
	paSimpleFree       func(s uintptr)
	paStrerror         func(err int32) string
)

func loadPulse() error {
	pulseLoad.Do(func() {
		lib, err := purego.Dlopen("libpulse-simple.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			pulseErr = fmt.Errorf("%w: libpulse-simple.so.0: %v", ErrLibraryMissing, err)
			return
		}
		purego.RegisterLibFunc(&paSimpleNew, lib, "pa_simple_new")
		purego.RegisterLibFunc(&paSimpleWrite, lib, "pa_simple_write")
		purego.RegisterLibFunc(&paSimpleGetLatency, lib, "pa_simple_get_latency")
		purego.RegisterLibFunc(&paSimpleFlush, lib, "pa_simple_flush")
		purego.RegisterLibFunc(&paSimpleFree, lib, "pa_simple_free")
		purego.RegisterLibFunc(&paStrerror, lib, "pa_strerror")
	})
	return pulseErr
}

func cstr(s string) *byte {
	b := append([]byte(s), 0)
	return &b[0]
}

// Device is a PulseAudio simple handle playing 48 kHz 16-bit stereo.
type Device struct {
	mu   sync.Mutex
	cond *sync.Cond
	// sMu guards the PulseAudio handle's lifetime only: Buffered reads the
	// handle under its read lock while releasePulse frees it under the write
	// lock. It is separate from mu so a latency query that blocks behind the
	// pump's write never holds mu and stalls WritePCM, Close or a volume change.
	sMu   sync.RWMutex
	queue []byte
	s     uintptr
	// buf is the one write chunk the pump hands to the server, pinned because
	// its address is passed to C. inflight counts it from the moment it leaves
	// the queue until the write returns, so Buffered never dips while a write
	// is in progress.
	buf      []byte
	inflight int
	pin      runtime.Pinner
	// bufBytes is one write chunk, maxQueue the most the decoder may keep ahead
	// of the device. Both follow the latency the device was opened with.
	bufBytes int
	maxQueue int
	// drop makes a full queue discard the incoming PCM instead of blocking the
	// decoder. Live low-latency turns it on so sound can never hold the picture
	// back.
	drop bool
	// volume is the output level in percent, applied to the samples the pump
	// hands over so it works whatever the server does with its own mixer.
	volume int
	muted  bool
	closed bool
	// First terminal PulseAudio write failure, returned to later writers.
	writeErr error
	done     chan struct{}
	// peak holds the loudest sample written since the last Peak call, as 0..1000
	// of full scale. A muted device reports silence because the pump plays
	// silence.
	peak atomic.Int32
}

// Open opens the default output device with the live-stream latency. A machine
// without one gets an error and the caller keeps playing video without sound.
func Open() (*Device, error) { return OpenWithLatency(defaultLatency) }

// OpenWithLatency opens the default output device with about d of sound queued
// behind the playhead, split between the Go queue and the server's buffer the
// same way waveOut splits it between the queue and its prepared buffers.
func OpenWithLatency(d time.Duration) (*Device, error) {
	d, n := clampLatency(d)
	if err := loadPulse(); err != nil {
		return nil, err
	}
	dv := &Device{
		buf:      make([]byte, bufferBytes),
		bufBytes: bufferBytes,
		maxQueue: n * bufferBytes,
		volume:   100,
		done:     make(chan struct{}),
	}
	dv.cond = sync.NewCond(&dv.mu)
	dv.pin.Pin(&dv.buf[0])

	spec := paSampleSpec{format: paSampleS16LE, rate: sampleRate, channels: channels}
	attr := paBufferAttr{
		maxLength: ^uint32(0),
		tLength:   uint32(int64(d) * sampleRate * bytesFrame / int64(time.Second)),
		preBuf:    bufferBytes,
		minReq:    ^uint32(0),
		fragSize:  ^uint32(0),
	}
	var code int32
	s := paSimpleNew(nil, cstr("Cundi"), paStreamPlayback, nil, cstr("playback"), &spec, nil, unsafe.Pointer(&attr), &code)
	if s == 0 {
		dv.pin.Unpin()
		return nil, fmt.Errorf("%w: PulseAudio: %s", ErrDeviceOpen, paStrerror(code))
	}
	dv.s = s
	go dv.pump()
	return dv, nil
}

func (d *Device) SampleRate() int { return sampleRate }

func (d *Device) WritePCM(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.writeErr != nil {
		return 0, d.writeErr
	}
	if len(p) == 0 {
		return 0, nil
	}
	for !d.closed && len(d.queue) >= d.maxQueue {
		if d.drop {
			// The device already holds all the sound it was asked to keep; this
			// burst is surplus. The caller is told nothing was accepted so its
			// audio clock does not count the lost sound.
			return 0, nil
		}
		d.cond.Wait()
	}
	if d.writeErr != nil {
		return 0, d.writeErr
	}
	if d.closed {
		return 0, ErrClosed
	}
	d.queue = append(d.queue, p...)
	d.cond.Broadcast()
	return len(p), nil
}

// SetDropWhenFull makes a full queue drop incoming PCM instead of blocking the
// writer. It is what live low-latency uses so the picture never waits for the
// sound device.
func (d *Device) SetDropWhenFull(drop bool) {
	d.mu.Lock()
	changed := d.drop != drop
	d.drop = drop
	d.mu.Unlock()
	if changed && drop {
		// A writer parked in WritePCM must wake to notice the new mode.
		d.cond.Broadcast()
	}
}

func (d *Device) Buffered() time.Duration {
	d.mu.Lock()
	n := len(d.queue) + d.inflight
	d.mu.Unlock()
	// The simple API serialises its calls internally, so this latency query can
	// wait for the pump's in-flight write to return. It runs outside mu for
	// that reason; sMu only keeps the handle from being freed underneath it
	// (releasePulse frees the handle after the pump stops).
	d.sMu.RLock()
	s := d.s
	var code int32
	if s != 0 {
		if us := paSimpleGetLatency(s, &code); code == 0 {
			n += int(us) * sampleRate * bytesFrame / 1_000_000
		}
	}
	d.sMu.RUnlock()
	return time.Duration(n/bytesFrame) * time.Second / sampleRate
}

func (d *Device) SetMuted(m bool) {
	d.mu.Lock()
	d.muted = m
	d.mu.Unlock()
	if m {
		d.peak.Store(0)
	}
}

func (d *Device) Muted() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.muted
}

// Peak returns the loudest sample played since the previous call, 0..1.
func (d *Device) Peak() float64 {
	return float64(d.peak.Swap(0)) / 1000
}

// SetVolume sets the output level in percent, 0..100, applied to the PCM before
// it is handed to the server. Silence still advances the clock.
func (d *Device) SetVolume(percent int) {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	d.mu.Lock()
	d.volume = percent
	d.mu.Unlock()
	if percent == 0 {
		d.peak.Store(0)
	}
}

// Volume is the current output level in percent.
func (d *Device) Volume() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.volume
}

// Flush drops the queued sound and flushes the server, for a seek that must not
// keep playing the old position's audio. At most one in-flight write (40 ms)
// finishes on the server's side, as on Windows.
func (d *Device) Flush() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.queue = nil
	d.cond.Broadcast()
	d.sMu.RLock()
	if d.s != 0 {
		var code int32
		paSimpleFlush(d.s, &code)
	}
	d.sMu.RUnlock()
}

// Close waits for the pump, which alone releases the PulseAudio handle.
func (d *Device) Close() error {
	d.mu.Lock()
	d.closed = true
	d.cond.Broadcast()
	d.mu.Unlock()

	timeout := pulseCloseTimeout
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-d.done:
		d.mu.Lock()
		err := d.writeErr
		d.mu.Unlock()
		return err
	case <-timer.C:
		return fmt.Errorf("%w: waiting for pump to exit after %s", ErrCloseTimeout, timeout)
	}
}

// pump keeps the device fed: it waits for a full buffer of PCM and writes it to
// the server. pa_simple_write blocks while the server holds tlength of sound,
// which paces the pump at real time; the queue behind it is what WritePCM
// blocks or drops on.
func (d *Device) pump() {
	runtime.LockOSThread()
	defer close(d.done)
	// Only the pump frees the handle, after any in-flight write returns.
	defer d.releasePulse()
	for {
		d.mu.Lock()
		for !d.closed && len(d.queue) < d.bufBytes {
			d.cond.Wait()
		}
		if d.closed {
			// Drop what is left rather than play behind a closed sink.
			d.queue = nil
			d.mu.Unlock()
			return
		}
		if d.muted {
			// Muted must not stop the audio clock: consume at real time and
			// play silence, so unmuting needs no rebuilt decoder or resampler.
			clear(d.buf)
		} else {
			copy(d.buf, d.queue[:d.bufBytes])
			scalePCM(d.buf, d.volume)
			raisePeak(&d.peak, d.buf)
		}
		// Consume from the front by shifting the tail down, keeping the block
		// and its capacity for the life of the device.
		copy(d.queue, d.queue[d.bufBytes:])
		d.queue = d.queue[:len(d.queue)-d.bufBytes]
		d.inflight = d.bufBytes
		// Room is free again: wake a WritePCM parked on a full queue.
		d.cond.Broadcast()
		d.mu.Unlock()

		var code int32
		r := paSimpleWrite(d.s, unsafe.Pointer(&d.buf[0]), uintptr(d.bufBytes), &code)
		d.mu.Lock()
		d.inflight = 0
		if r < 0 {
			// Stop on write failure and wake writers with the recorded error.
			if d.writeErr == nil {
				d.writeErr = fmt.Errorf("%w: PulseAudio: %s", ErrWrite, paStrerror(code))
			}
			d.closed = true
			d.queue = nil
		}
		d.cond.Broadcast()
		d.mu.Unlock()
		if r < 0 {
			return
		}
	}
}

// The pump releases the handle after writes stop.
func (d *Device) releasePulse() {
	d.sMu.Lock()
	s := d.s
	d.s = 0
	d.sMu.Unlock()
	if s == 0 {
		return
	}
	defer d.pin.Unpin()
	var code int32
	paSimpleFlush(s, &code)
	paSimpleFree(s)
}
