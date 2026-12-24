//go:build linux && (amd64 || arm64)

package audio

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

const testPulseHandle uintptr = 0x1234

// Stub libpulse entry points to test the pump without a PulseAudio server.
func stubPulseCalls(t *testing.T) {
	t.Helper()
	oldWrite := paSimpleWrite
	oldGetLatency := paSimpleGetLatency
	oldFlush := paSimpleFlush
	oldFree := paSimpleFree
	oldStrerror := paStrerror
	t.Cleanup(func() {
		paSimpleWrite = oldWrite
		paSimpleGetLatency = oldGetLatency
		paSimpleFlush = oldFlush
		paSimpleFree = oldFree
		paStrerror = oldStrerror
	})

	paSimpleGetLatency = func(uintptr, *int32) uint64 { return 0 }
	paSimpleFlush = func(_ uintptr, code *int32) int32 {
		*code = 0
		return 0
	}
	paSimpleFree = func(uintptr) {}
	paStrerror = func(int32) string { return "stub error" }
}

func newPulseTestDevice(t *testing.T) *Device {
	t.Helper()
	d := &Device{
		buf:      make([]byte, bufferBytes),
		bufBytes: bufferBytes,
		maxQueue: 2 * bufferBytes,
		volume:   100,
		s:        testPulseHandle,
		done:     make(chan struct{}),
	}
	d.cond = sync.NewCond(&d.mu)
	d.pin.Pin(&d.buf[0])
	t.Cleanup(func() { _ = d.Close() })
	go d.pump()
	return d
}

func waitForPulsePump(t *testing.T, d *Device) {
	t.Helper()
	select {
	case <-d.done:
	case <-time.After(2 * time.Second):
		t.Fatal("pump did not stop")
	}
}

func TestPulseWriteFailureStopsAndWakesWriters(t *testing.T) {
	stubPulseCalls(t)

	writeEntered := make(chan struct{})
	releaseWrite := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseWrite) }) }
	var writes, strerrors atomic.Int32
	var enteredOnce sync.Once
	paSimpleWrite = func(_ uintptr, _ unsafe.Pointer, _ uintptr, code *int32) int32 {
		writes.Add(1)
		enteredOnce.Do(func() { close(writeEntered) })
		<-releaseWrite
		*code = -42
		return -1
	}
	paStrerror = func(code int32) string {
		strerrors.Add(1)
		if code != -42 {
			t.Errorf("pa_strerror code = %d, want -42", code)
		}
		return "test server disconnected"
	}
	var frees atomic.Int32
	paSimpleFree = func(uintptr) { frees.Add(1) }

	d := newPulseTestDevice(t)
	t.Cleanup(release)
	if n, err := d.WritePCM(make([]byte, d.bufBytes)); n != d.bufBytes || err != nil {
		t.Fatalf("first WritePCM = (%d, %v), want (%d, nil)", n, err, d.bufBytes)
	}
	select {
	case <-writeEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("pump did not enter pa_simple_write")
	}

	// Fill the queue, then park a writer that the terminal error must wake.
	if n, err := d.WritePCM(make([]byte, d.maxQueue)); n != d.maxQueue || err != nil {
		t.Fatalf("queue-fill WritePCM = (%d, %v), want (%d, nil)", n, err, d.maxQueue)
	}
	type writeResult struct {
		n   int
		err error
	}
	started := make(chan struct{})
	result := make(chan writeResult, 1)
	go func() {
		close(started)
		n, err := d.WritePCM(make([]byte, d.bufBytes))
		result <- writeResult{n: n, err: err}
	}()
	<-started
	select {
	case got := <-result:
		t.Fatalf("blocked WritePCM returned before the write failed: (%d, %v)", got.n, got.err)
	case <-time.After(20 * time.Millisecond):
	}

	release()
	waitForPulsePump(t, d)
	var blocked writeResult
	select {
	case blocked = <-result:
	case <-time.After(2 * time.Second):
		t.Fatal("write failure did not wake the blocked WritePCM")
	}

	d.mu.Lock()
	writeErr := d.writeErr
	closed := d.closed
	queued := len(d.queue)
	inflight := d.inflight
	handle := d.s
	d.mu.Unlock()
	if writeErr == nil {
		t.Fatal("write failure was not recorded")
	}
	if !strings.Contains(writeErr.Error(), "test server disconnected") {
		t.Fatalf("recorded error = %q, want PulseAudio failure detail", writeErr)
	}
	if !closed || queued != 0 || inflight != 0 || handle != 0 {
		t.Fatalf("device after failure: closed=%v queued=%d inflight=%d handle=%#x", closed, queued, inflight, handle)
	}
	if blocked.n != 0 || blocked.err != writeErr {
		t.Fatalf("blocked WritePCM = (%d, %v), want (0, recorded error)", blocked.n, blocked.err)
	}
	for _, pcm := range [][]byte{make([]byte, bytesFrame), nil} {
		if n, err := d.WritePCM(pcm); n != 0 || err != writeErr {
			t.Fatalf("later WritePCM = (%d, %v), want (0, same recorded error)", n, err)
		}
	}
	if err := d.Close(); err != writeErr {
		t.Fatalf("Close after write failure = %v, want recorded error", err)
	}
	if got := writes.Load(); got != 1 {
		t.Fatalf("pa_simple_write calls = %d, want 1 (no retry)", got)
	}
	if got := strerrors.Load(); got != 1 {
		t.Fatalf("pa_strerror calls = %d, want 1", got)
	}
	if got := frees.Load(); got != 1 {
		t.Fatalf("pa_simple_free calls = %d, want 1", got)
	}
}

func TestPulseCloseTimeoutDefersFreeUntilWriteReturns(t *testing.T) {
	stubPulseCalls(t)
	oldTimeout := pulseCloseTimeout
	pulseCloseTimeout = 20 * time.Millisecond
	t.Cleanup(func() { pulseCloseTimeout = oldTimeout })

	writeEntered := make(chan struct{})
	releaseWrite := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseWrite) }) }
	var writeReturned atomic.Bool
	var freeWhileWriting, frees, flushes atomic.Int32
	paSimpleWrite = func(_ uintptr, _ unsafe.Pointer, _ uintptr, code *int32) int32 {
		close(writeEntered)
		<-releaseWrite
		writeReturned.Store(true)
		*code = 0
		return 0
	}
	paSimpleFlush = func(_ uintptr, code *int32) int32 {
		flushes.Add(1)
		*code = 0
		return 0
	}
	paSimpleFree = func(uintptr) {
		if !writeReturned.Load() {
			freeWhileWriting.Add(1)
		}
		frees.Add(1)
	}

	d := newPulseTestDevice(t)
	t.Cleanup(release)
	if _, err := d.WritePCM(make([]byte, d.bufBytes)); err != nil {
		t.Fatalf("WritePCM: %v", err)
	}
	select {
	case <-writeEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("pump did not enter pa_simple_write")
	}

	closed := make(chan error, 1)
	go func() { closed <- d.Close() }()
	select {
	case err := <-closed:
		if err == nil || !strings.Contains(err.Error(), "timeout") || !strings.Contains(err.Error(), "pump") {
			t.Fatalf("Close during blocked write = %v, want explicit pump timeout", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close waited forever for a blocked pa_simple_write")
	}
	if got := frees.Load(); got != 0 {
		t.Fatalf("pa_simple_free calls while write was blocked = %d, want 0", got)
	}
	d.mu.Lock()
	handle := d.s
	d.mu.Unlock()
	if handle != testPulseHandle {
		t.Fatalf("handle after Close timeout = %#x, want %#x until pump returns", handle, testPulseHandle)
	}
	select {
	case <-d.done:
		t.Fatal("pump reported done while pa_simple_write was still blocked")
	default:
	}

	release()
	waitForPulsePump(t, d)
	if got := freeWhileWriting.Load(); got != 0 {
		t.Fatalf("pa_simple_free ran during pa_simple_write %d times", got)
	}
	if got := frees.Load(); got != 1 {
		t.Fatalf("pa_simple_free calls after pump exit = %d, want 1", got)
	}
	if got := flushes.Load(); got != 1 {
		t.Fatalf("pa_simple_flush calls after pump exit = %d, want 1", got)
	}
	d.mu.Lock()
	handle = d.s
	d.mu.Unlock()
	if handle != 0 {
		t.Fatalf("handle after pump exit = %#x, want 0", handle)
	}
	if err := d.Close(); err != nil {
		t.Fatalf("second Close after pump exit: %v", err)
	}
}
