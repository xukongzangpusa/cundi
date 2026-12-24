// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package player

import (
	"github.com/asticode/go-astiav"
)

// Info is what FFmpeg reported for an open stream. Every field comes from the
// demuxer or decoder the stream is actually running; a value the container does
// not carry stays zero (or empty), so the dialog can show 未提供 instead of an
// invented number.
type Info struct {
	Container string
	Video     TrackInfo
	Audio     TrackInfo
	HasAudio  bool
	// Decoded counts the pictures handed to the video player since Open.
	Decoded uint64
}

// TrackInfo is one elementary stream's parameters.
type TrackInfo struct {
	Codec       string
	Profile     string
	Width       int
	Height      int
	FrameRate   float64
	PixelFormat string
	SampleRate  int
	Channels    int
	Layout      string
	BitRate     int64
}

// Info reads the stream's real parameters. The call is cheap and safe while
// Next decodes: it reads the demuxer's tables and an atomic counter, never the
// frame being converted. frameMu keeps a concurrent Close from freeing the
// contexts under it.
func (s *Stream) Info() Info {
	s.frameMu.Lock()
	defer s.frameMu.Unlock()
	var out Info
	if s.fc != nil {
		if f := s.fc.InputFormat(); f != nil {
			out.Container = f.Name()
		}
	}
	if s.video != nil {
		cp := s.video.CodecParameters()
		out.Video = TrackInfo{
			Width:     cp.Width(),
			Height:    cp.Height(),
			BitRate:   cp.BitRate(),
			Profile:   cp.ProfileName(),
			FrameRate: s.video.AvgFrameRate().Float64(),
		}
		if pf := cp.PixelFormat(); pf != astiav.PixelFormatNone {
			out.Video.PixelFormat = pf.Name()
		}
		if s.codec != nil {
			out.Video.Codec = s.codec.Name()
		} else {
			out.Video.Codec = decoderName(cp.CodecID())
		}
	}
	if s.audioStream != nil {
		cp := s.audioStream.CodecParameters()
		layout := cp.ChannelLayout()
		out.Audio = TrackInfo{
			Codec:      decoderName(cp.CodecID()),
			SampleRate: cp.SampleRate(),
			Channels:   layout.Channels(),
			Layout:     layout.String(),
			BitRate:    cp.BitRate(),
		}
		out.HasAudio = true
	}
	out.Decoded = s.decoded.Load()
	return out
}

// decoderName is FFmpeg's own short name for a codec id, e.g. "h264" or "aac".
func decoderName(id astiav.CodecID) string {
	if d := astiav.FindDecoder(id); d != nil {
		return d.Name()
	}
	return ""
}
