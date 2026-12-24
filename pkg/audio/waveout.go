// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

//go:build windows

package audio

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	waveMapper    = uintptr(0xFFFFFFFF)
	waveFormatPCM = 1
	whdrDone      = uint32(0x00000001)
	whdrPrepared  = uint32(0x00000002)
)

var (
	winmm                   = syscall.NewLazyDLL("winmm.dll")
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	procGetCurrentThread    = kernel32.NewProc("GetCurrentThread")
	procSetThreadPriority   = kernel32.NewProc("SetThreadPriority")
	procWaveOutOpen         = winmm.NewProc("waveOutOpen")
	procWaveOutClose        = winmm.NewProc("waveOutClose")
	procWaveOutPrepareHdr   = winmm.NewProc("waveOutPrepareHeader")
	procWaveOutUnprepareHdr = winmm.NewProc("waveOutUnprepareHeader")
	procWaveOutWrite        = winmm.NewProc("waveOutWrite")
	procWaveOutReset        = winmm.NewProc("waveOutReset")
)

// threadPriorityTimeCritical is THREAD_PRIORITY_TIME_CRITICAL. The pump only
// moves 40 ms of audio at a time; if it loses the race to a software decoder on
// a full CPU, the device runs dry and the gap is audible.
const threadPriorityTimeCritical = 15

type waveFormatEx struct {
	formatTag      uint16
	channels       uint16
	samplesPerSec  uint32
	avgBytesPerSec uint32
	blockAlign     uint16
	bitsPerSample  uint16
	cbSize         uint16
}

type waveHdr struct {
	data          uintptr
	bufferLength  uint32
	bytesRecorded uint32
	user          uintptr
	flags         uint32
	loops         uint32
	next          uintptr
	reserved      uintptr
}

// Device is a waveOut handle playing 48 kHz 16-bit stereo.
type Device struct {
	mu     sync.Mutex
	cond   *sync.Cond
	queue  []byte
	handle uintptr
	bufs   [][]byte
	hdrs   []waveHdr
	busy   []bool
	// bufBytes is one prepared buffer, maxQueue the most the decoder may keep
	// ahead of the device. Both follow the latency the device was opened with.
	bufBytes int
	maxQueue int
	// drop makes a full queue discard the incoming PCM instead of blocking the
	// decoder. Live low-latency turns it on so sound can never hold the picture
	// back; the queue then plays at the device's own pace and drops the surplus
	// of a burst.
	drop bool
	// volume is the output level in percent, applied to the samples the pump
	// hands to waveOut so it works whatever the driver does with its own mixer.
	volume int
	muted  bool
	closed bool
	done   chan struct{}
	// peak holds the loudest sample written since the last Peak call, as 0..1000
	// of full scale. The status bar's meter reads it; a muted device reports
	// silence because the pump plays silence.
	peak atomic.Int32
	// pin keeps the buffers and headers the driver writes to from being moved
	// by the GC: their addresses are handed to waveOut as raw pointers.
	pin runtime.Pinner
}

// Open opens the default output device with the live-stream latency. A machine
// without one gets an error and the caller keeps playing video without sound.
func Open() (*Device, error) { return OpenWithLatency(defaultLatency) }

// OpenWithLatency opens the default output device with about d of sound queued
// behind the playhead. A local file asks for more than a live stream: its
// packets interleave with the picture, so the decoder reads ahead in bursts and
// an 80 ms queue underruns on every burst, which is heard as stuttering.
func OpenWithLatency(d time.Duration) (*Device, error) {
	d, n := clampLatency(d)
	dv := &Device{
		bufs:     make([][]byte, n),
		hdrs:     make([]waveHdr, n),
		busy:     make([]bool, n),
		bufBytes: bufferBytes,
		maxQueue: n * bufferBytes,
		volume:   100,
		done:     make(chan struct{}),
	}
	dv.cond = sync.NewCond(&dv.mu)

	format := waveFormatEx{
		formatTag:      waveFormatPCM,
		channels:       channels,
		samplesPerSec:  sampleRate,
		avgBytesPerSec: sampleRate * bytesFrame,
		blockAlign:     bytesFrame,
		bitsPerSample:  16,
	}
	var handle uintptr
	if r, _, _ := procWaveOutOpen.Call(
		uintptr(unsafe.Pointer(&handle)), waveMapper,
		uintptr(unsafe.Pointer(&format)), 0, 0, 0,
	); r != 0 {
		return nil, fmt.Errorf("%w: waveOutOpen code %d", ErrDeviceOpen, r)
	}
	dv.handle = handle

	for i := range dv.bufs {
		dv.bufs[i] = make([]byte, bufferBytes)
		dv.hdrs[i] = waveHdr{
			data:         uintptr(unsafe.Pointer(&dv.bufs[i][0])),
			bufferLength: bufferBytes,
		}
		dv.pin.Pin(&dv.bufs[i][0])
		dv.pin.Pin(&dv.hdrs[i])
		if r, _, _ := procWaveOutPrepareHdr.Call(
			dv.handle, uintptr(unsafe.Pointer(&dv.hdrs[i])), unsafe.Sizeof(waveHdr{}),
		); r != 0 {
			dv.close()
			return nil, fmt.Errorf("%w: waveOutPrepareHeader code %d", ErrDevicePrepare, r)
		}
	}
	go dv.pump()
	return dv, nil
}

func (d *Device) SampleRate() int { return sampleRate }

func (d *Device) WritePCM(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for !d.closed && len(d.queue) >= d.maxQueue {
		if d.drop {
			// The device already holds all the sound it was asked to keep; this
			// burst is surplus. Dropping it keeps the queue at the configured
			// depth instead of blocking the decoder. The caller is told nothing
			// was accepted so its audio clock does not count the lost sound.
			return 0, nil
		}
		d.cond.Wait()
	}
	if d.closed {
		return 0, ErrClosed
	}
	d.queue = append(d.queue, p...)
	d.cond.Broadcast()
	return len(p), nil
}

// SetDropWhenFull makes a full queue drop incoming PCM instead of blocking the
// writer. It is what live low-latency uses: the demuxer keeps reading video
// packets at once, so the picture never waits for the sound device. Turning it
// back off resumes the blocking write that keeps audio and picture in step.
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
	defer d.mu.Unlock()
	// The pump sleeps while the queue is empty, so this is where finished
	// buffers get noticed too.
	d.recycle()
	n := len(d.queue)
	for _, b := range d.busy {
		if b {
			n += d.bufBytes
		}
	}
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

// Peak returns the loudest sample played since the previous call, 0..1. The
// value is measured on the PCM the pump hands to waveOut, so it follows the
// stream instead of a simulated level.
func (d *Device) Peak() float64 {
	return float64(d.peak.Swap(0)) / 1000
}

// SetVolume sets the output level in percent, 0..100. The level is applied to
// the PCM before it is handed to waveOut, so a driver that has no usable mixer
// still follows it, and a running stream changes at the next buffer. Silence
// still advances the clock: the device keeps consuming the queue.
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

// Flush drops the queued sound and resets the device, for a seek that must not
// keep playing the old position's audio after the picture moved. The pump keeps
// running; at most one in-flight buffer (40 ms) finishes on the driver's side.
func (d *Device) Flush() {
	d.mu.Lock()
	d.queue = nil
	if d.handle != 0 {
		procWaveOutReset.Call(d.handle)
	}
	d.recycle()
	d.cond.Broadcast()
	d.mu.Unlock()
}

// Close stops the device and releases its buffers. It is safe to call twice.
func (d *Device) Close() error {
	d.mu.Lock()
	closed := d.closed
	d.closed = true
	d.cond.Broadcast()
	d.mu.Unlock()
	if closed {
		return nil
	}
	<-d.done
	d.close()
	return nil
}

// close releases the waveOut handle and its prepared headers; the pump has
// stopped by then, so no header is in flight.
func (d *Device) close() {
	if d.handle == 0 {
		return
	}
	procWaveOutReset.Call(d.handle)
	for i := range d.hdrs {
		procWaveOutUnprepareHdr.Call(d.handle, uintptr(unsafe.Pointer(&d.hdrs[i])), unsafe.Sizeof(waveHdr{}))
	}
	procWaveOutClose.Call(d.handle)
	d.handle = 0
	d.pin.Unpin()
}

// pump keeps the device fed: it waits for a full buffer of PCM, hands it to
// waveOut, and recycles the buffers it finished, so the queue never grows past
// what the caller was allowed to write.
func (d *Device) pump() {
	// The pump is the one goroutine that must run on time: pin it to its thread
	// and raise that thread above the video decoders, which are the usual reason
	// a buffer is written late.
	runtime.LockOSThread()
	if t, _, _ := procGetCurrentThread.Call(); t != 0 {
		procSetThreadPriority.Call(t, threadPriorityTimeCritical)
	}
	defer close(d.done)
	for {
		d.mu.Lock()
		for !d.closed && len(d.queue) < d.bufBytes {
			d.cond.Wait()
		}
		if d.closed && len(d.queue) == 0 {
			d.mu.Unlock()
			return
		}
		if d.closed {
			// Drop what is left rather than play behind a closed sink.
			d.queue = nil
			d.mu.Unlock()
			return
		}
		d.recycle()
		idx := d.free()
		if idx < 0 {
			d.mu.Unlock()
			time.Sleep(2 * time.Millisecond)
			continue
		}
		buf := d.bufs[idx]
		if d.muted {
			// Muted must not stop the audio clock: consume at real time and
			// play silence, so unmuting needs no rebuilt decoder or resampler.
			clear(buf)
		} else {
			copy(buf, d.queue[:d.bufBytes])
			scalePCM(buf[:d.bufBytes], d.volume)
			raisePeak(&d.peak, buf[:d.bufBytes])
		}
		// Consume from the front by shifting the tail down instead of reslicing
		// forward. A forward reslice shrinks cap on every pass, so the next
		// append has to find a new block and copy the tail, roughly every 20 ms;
		// shifting keeps the block and its capacity for the life of the device.
		copy(d.queue, d.queue[d.bufBytes:])
		d.queue = d.queue[:len(d.queue)-d.bufBytes]
		d.busy[idx] = true
		atomic.StoreUint32(&d.hdrs[idx].flags, atomic.LoadUint32(&d.hdrs[idx].flags)&^whdrDone)
		// Room is free again: wake a WritePCM parked on a full queue.
		d.cond.Broadcast()
		d.mu.Unlock()

		if r, _, _ := procWaveOutWrite.Call(
			d.handle, uintptr(unsafe.Pointer(&d.hdrs[idx])), unsafe.Sizeof(waveHdr{}),
		); r != 0 {
			// A write that fails leaves the buffer free; the next pass retries.
			d.mu.Lock()
			d.busy[idx] = false
			d.cond.Broadcast()
			d.mu.Unlock()
			time.Sleep(5 * time.Millisecond)
		}
	}
}

// recycle marks the buffers the device finished so they can be filled again.
// The driver sets DONE from its own thread, so the flags are read atomically.
func (d *Device) recycle() {
	for i := range d.hdrs {
		if d.busy[i] && atomic.LoadUint32(&d.hdrs[i].flags)&whdrDone != 0 {
			d.busy[i] = false
		}
	}
}

// free returns a buffer the device is done with, or -1 while all are in flight.
func (d *Device) free() int {
	for i := range d.busy {
		if !d.busy[i] && atomic.LoadUint32(&d.hdrs[i].flags)&whdrPrepared != 0 {
			return i
		}
	}
	return -1
}
