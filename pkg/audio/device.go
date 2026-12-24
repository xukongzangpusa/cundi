// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package audio

import (
	"sync/atomic"
	"time"
)

const (
	sampleRate = 48000
	channels   = 2
	bytesFrame = channels * 2 // 16-bit stereo
	// bufferBytes is one device buffer: 40 ms of audio. Bigger buffers cut the
	// wake-ups the pump needs per second in half, so a scheduler hiccup while the
	// software video decoder saturates the CPU no longer opens a hole in the
	// sound. The number of buffers queued behind the playhead is what decides how
	// far the device runs behind the decoder: two at the low-latency live
	// setting, twenty for a local file.
	bufferMillis = 40
	bufferBytes  = sampleRate * bufferMillis / 1000 * bytesFrame
	// defaultLatency is what Open gives a live stream: enough to hide a decode
	// hiccup, small enough that audio stays in step with the picture.
	defaultLatency = 80 * time.Millisecond
	// minLatency is the shortest queue a caller may ask for: two buffers. The
	// low-latency live mode uses it, and does not let a full queue stall the
	// decoder (SetDropWhenFull), so 40 ms of slack is enough.
	minLatency = 40 * time.Millisecond
	// maxLatency caps the queue a caller may ask for. A stalled output that is
	// allowed to wait minutes would turn a closed window into a long stall.
	maxLatency = time.Second
	minBuffers = 2
)

// clampLatency bounds a requested queue depth and answers how many buffers it
// holds. Every platform's OpenWithLatency starts here so the live, low-latency
// and local-file settings mean the same depth everywhere.
func clampLatency(d time.Duration) (time.Duration, int) {
	if d <= 0 {
		d = defaultLatency
	}
	if d < minLatency {
		d = minLatency
	}
	if d > maxLatency {
		d = maxLatency
	}
	n := int(d / (bufferMillis * time.Millisecond))
	if n < minBuffers {
		n = minBuffers
	}
	return d, n
}

// scalePCM attenuates 16-bit little-endian samples in place by percent.
func scalePCM(p []byte, percent int) {
	if percent >= 100 {
		return
	}
	if percent <= 0 {
		clear(p)
		return
	}
	for i := 0; i+1 < len(p); i += 2 {
		v := int32(int16(uint16(p[i]) | uint16(p[i+1])<<8))
		v = v * int32(percent) / 100
		p[i] = byte(v)
		p[i+1] = byte(uint16(int16(v)) >> 8)
	}
}

// raisePeak raises the stored peak to the loudest sample in buf, as 0..1000 of
// full scale. A 16-bit stereo frame is four bytes; only the magnitude matters,
// so the sign bit is dropped.
func raisePeak(peak *atomic.Int32, buf []byte) {
	top := int32(0)
	for i := 0; i+1 < len(buf); i += 2 {
		v := int32(int16(uint16(buf[i]) | uint16(buf[i+1])<<8))
		if v < 0 {
			v = -v
		}
		if v > top {
			top = v
		}
	}
	level := top * 1000 / 32768
	for {
		cur := peak.Load()
		if level <= cur || peak.CompareAndSwap(cur, level) {
			return
		}
	}
}
