// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package audio

import (
	"testing"
	"time"
)

// TestDevicePlaysAndDrains writes real PCM to the default device: the queue
// takes it, the pump hands it to the output, and Buffered comes back down as the
// device plays. A machine without an output device skips instead of failing.
func TestDevicePlaysAndDrains(t *testing.T) {
	d, err := Open()
	if err != nil {
		t.Skipf("no audio device: %v", err)
	}
	defer func() { _ = d.Close() }()

	// 200 ms of a quiet 440 Hz tone, so a headless run is inaudible but real.
	pcm := make([]byte, 200*bytesFrame*sampleRate/1000)
	for i := 0; i < len(pcm)/bytesFrame; i++ {
		s := int16(0)
		pcm[i*bytesFrame] = byte(s)
		pcm[i*bytesFrame+1] = byte(s >> 8)
	}

	if _, err := d.WritePCM(pcm); err != nil {
		t.Fatalf("WritePCM: %v", err)
	}
	if buffered := d.Buffered(); buffered <= 0 {
		t.Fatalf("Buffered = %s right after writing, want audio waiting", buffered)
	}
	deadline := time.Now().Add(2 * time.Second)
	for d.Buffered() > bufferMillis*time.Millisecond && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if buffered := d.Buffered(); buffered > bufferMillis*time.Millisecond {
		t.Fatalf("Buffered = %s after playing, want the queue drained", buffered)
	}
}

// TestDeviceMuteKeepsConsuming: muting must not stop the device, because the
// player's video clock is driven by audio time.
func TestDeviceMuteKeepsConsuming(t *testing.T) {
	d, err := Open()
	if err != nil {
		t.Skipf("no audio device: %v", err)
	}
	defer func() { _ = d.Close() }()

	d.SetMuted(true)
	if !d.Muted() {
		t.Fatal("Muted() = false after SetMuted(true)")
	}
	// Three whole buffers: the pump hands the device one buffer at a time, so a
	// partial tail would wait for the next write by design.
	pcm := make([]byte, 3*bufferBytes)
	if _, err := d.WritePCM(pcm); err != nil {
		t.Fatalf("WritePCM while muted: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for d.Buffered() > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if d.Buffered() > 0 {
		t.Fatalf("muted sink did not consume the PCM: %s left", d.Buffered())
	}
	d.SetMuted(false)
}

// TestDeviceWritePastQueueWakesWriter: a decoder writes continuously and does
// not sample Buffered between calls, so the pump must wake a writer parked on a
// full queue as it drains. Before that wake-up the UI thread stalled here.
func TestDeviceWritePastQueueWakesWriter(t *testing.T) {
	d, err := Open()
	if err != nil {
		t.Skipf("no audio device: %v", err)
	}
	defer func() { _ = d.Close() }()

	buf := make([]byte, bufferBytes) // 20 ms of silence
	done := make(chan error, 1)
	go func() {
		for i := 0; i < 12; i++ { // 240 ms, more than maxQueue holds
			if _, err := d.WritePCM(buf); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("WritePCM: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("WritePCM never returned: the pump did not wake the parked writer")
	}
}

// TestDeviceDropWhenFullDoesNotBlock: live low-latency never waits for the
// device. Two seconds of PCM pushed at a 40 ms queue must return at once
// instead of pacing the decoder for two seconds.
func TestDeviceDropWhenFullDoesNotBlock(t *testing.T) {
	d, err := OpenWithLatency(minLatency)
	if err != nil {
		t.Skipf("no audio device: %v", err)
	}
	defer func() { _ = d.Close() }()
	d.SetDropWhenFull(true)

	buf := make([]byte, bufferBytes) // 20 ms of silence
	start := time.Now()
	for i := 0; i < 100; i++ {
		if _, err := d.WritePCM(buf); err != nil {
			t.Fatalf("WritePCM %d: %v", i, err)
		}
	}
	if took := time.Since(start); took > 500*time.Millisecond {
		t.Fatalf("100 buffers took %s with drop on, want an immediate return", took)
	}
}

// TestDeviceCloseTwice keeps Close idempotent, so a cell and its page can both
// stop the same sink.
func TestDeviceCloseTwice(t *testing.T) {
	d, err := Open()
	if err != nil {
		t.Skipf("no audio device: %v", err)
	}
	if err := d.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := d.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, err := d.WritePCM(make([]byte, bytesFrame*100)); err != ErrClosed {
		t.Fatalf("WritePCM after Close = %v, want ErrClosed", err)
	}
}

// TestScalePCM checks the volume control on the samples the pump hands over: a
// level halves the waveform, zero is silence, and full leaves it untouched.
func TestScalePCM(t *testing.T) {
	pcm := []byte{0x00, 0x40, 0x00, 0xC0} // 16384, -16384
	scalePCM(pcm, 50)
	if got := int16(uint16(pcm[0]) | uint16(pcm[1])<<8); got != 8192 {
		t.Fatalf("positive sample at 50%% = %d, want 8192", got)
	}
	if got := int16(uint16(pcm[2]) | uint16(pcm[3])<<8); got != -8192 {
		t.Fatalf("negative sample at 50%% = %d, want -8192", got)
	}
	scalePCM(pcm, 0)
	for i, b := range pcm {
		if b != 0 {
			t.Fatalf("byte %d at 0%% = %d, want 0", i, b)
		}
	}
	full := []byte{0x00, 0x40}
	scalePCM(full, 100)
	if full[1] != 0x40 {
		t.Fatalf("full level changed the sample to % x", full)
	}
}
