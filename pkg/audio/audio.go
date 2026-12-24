// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
// Package audio plays PCM on the desktop's default output device.
//
// MyGo's ui package decodes and shows video but has no audio output at all
// (no Audio element, no device wrapper in ui/video.go), so the player page
// carries its own sink. winmm's waveOut needs no cgo, and because it opens one
// handle per stream the Windows audio engine mixes several players together,
// which is what a multi-cell grid wants.
package audio

import (
	"errors"
	"time"
)

// Sink is one output device handle, playing interleaved 16-bit stereo PCM at
// SampleRate. Several sinks play at once; the OS mixer combines them.
type Sink interface {
	// SampleRate is the rate WritePCM must resample to.
	SampleRate() int
	// WritePCM queues PCM, blocking while the device is full so a decoder
	// cannot run away ahead of real time, and reports how many bytes it
	// accepted. A drop-when-full device accepts less than it is handed
	// (possibly zero) instead of blocking. A muted sink still consumes and
	// drops the PCM: silence keeps the audio clock running.
	WritePCM(p []byte) (int, error)
	// Buffered is how much audio the device still holds, which the player
	// subtracts from its audio clock.
	Buffered() time.Duration
	SetMuted(m bool)
	Muted() bool
	Close() error
}

// Errors this package answers. Callers can match them with errors.Is and map
// them to localized UI text without parsing English prose.
var (
	ErrClosed         = errClosed{}
	ErrDeviceOpen     = errors.New("audio: device open failed")
	ErrDevicePrepare  = errors.New("audio: device buffer prepare failed")
	ErrLibraryMissing = errors.New("audio: output library missing")
	ErrCloseTimeout   = errors.New("audio: close timeout")
	ErrWrite          = errors.New("audio: device write failed")
)

type errClosed struct{}

func (errClosed) Error() string { return "audio: output closed" }
