// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
package player

import (
	"errors"
	"fmt"
	"sync"

	"github.com/asticode/go-astiav"
)

var (
	hardwareOnce sync.Once
	// The device outlives every stream on purpose. It is a refcounted buffer that
	// every decoder references, and the last player to close cannot know the next
	// one is not already opening on it, so there is no safe moment to free it.
	hardwareDevice     *astiav.HardwareDeviceContext
	hardwareDeviceType astiav.HardwareDeviceType
)

// sharedHardwareDevice creates the decoding device once for the whole process.
// Creating a device talks to the driver, which is too slow to repeat per stream
// and, on a machine without one, fails the same way every time.
func sharedHardwareDevice() (*astiav.HardwareDeviceContext, astiav.HardwareDeviceType) {
	hardwareOnce.Do(func() {
		for _, t := range hardwareDeviceTypes {
			dev, err := astiav.CreateHardwareDeviceContext(t, "", nil, 0)
			if err == nil && dev != nil {
				hardwareDevice, hardwareDeviceType = dev, t
				return
			}
		}
	})
	return hardwareDevice, hardwareDeviceType
}

// hardwareConfig returns the shared device and the pixel format this decoder
// should decode in on it. A codec exposes one config per device/method pair, and
// only a config accepting a device context can use the one set below; a codec
// with no such config for the selected device stays on software.
func (s *Stream) hardwareConfig() (*astiav.HardwareDeviceContext, astiav.PixelFormat, bool) {
	if s.hwFailed || s.noHardware.Load() {
		return nil, astiav.PixelFormatNone, false
	}
	dev, kind := sharedHardwareDevice()
	if dev == nil {
		return nil, astiav.PixelFormatNone, false
	}
	for _, c := range s.codec.HardwareConfigs() {
		if c.HardwareDeviceType() != kind {
			continue
		}
		if !c.MethodFlags().Has(astiav.CodecHardwareConfigMethodFlagHwDeviceCtx) {
			continue
		}
		if pf := c.PixelFormat(); pf != astiav.PixelFormatNone {
			return dev, pf, true
		}
	}
	return nil, astiav.PixelFormatNone, false
}

// pickPixelFormat answers FFmpeg's get_format call. The hardware format the
// decoder was opened for is preferred; a bitstream the device cannot take does
// not offer it, and the first software format then keeps the stream playing
// instead of failing the decoder open. Hardware formats are skipped on that
// fallback: handing FFmpeg another device format only repeats the failed setup
// for a device this context does not own.
func (s *Stream) pickPixelFormat(pfs []astiav.PixelFormat) astiav.PixelFormat {
	for _, pf := range pfs {
		if pf == s.hwPixelFormat {
			return pf
		}
	}
	s.hwPixelFormat = astiav.PixelFormatNone
	for _, pf := range pfs {
		if d := pf.Descriptor(); d == nil || !d.Flags().Has(astiav.PixelFormatDescriptorFlagHwAccel) {
			return pf
		}
	}
	if len(pfs) > 0 {
		return pfs[0]
	}
	return astiav.PixelFormatNone
}

// downloadFrame copies a hardware picture into the software frame the scaler
// reads. FFmpeg picks the software format (NV12, P010) from the device. The PTS
// is carried over because the frame duration and the seek skip both read it.
//
// The buffer is kept between pictures, and a transfer into an existing buffer
// keeps that buffer's size: after a mid-stream resolution change the smaller
// picture would be copied into the old, larger frame and keep being reported at
// the old size. Dropping the buffer when the size differs makes FFmpeg allocate
// one matching the new picture; a failed transfer (a format change the buffer's
// one cannot represent) is retried the same way.
func (s *Stream) downloadFrame(hw *astiav.Frame) error {
	if s.sw == nil {
		s.sw = astiav.AllocFrame()
		if s.sw == nil {
			return errors.New("player: cannot allocate software frame")
		}
	} else if s.sw.Width() != hw.Width() || s.sw.Height() != hw.Height() {
		s.sw.Unref()
	}
	err := hw.TransferHardwareData(s.sw)
	if err != nil {
		s.sw.Unref()
		if err = hw.TransferHardwareData(s.sw); err != nil {
			return fmt.Errorf("player: read hardware frame failed: %w", err)
		}
	}
	s.sw.SetPts(hw.Pts())
	return nil
}
