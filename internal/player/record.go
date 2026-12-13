// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package player

import (
	"bytes"

	"github.com/asticode/go-astiav"
)

// CodecParams is one report of a stream's codec parameters: what the recorder
// needs to declare its tracks — the codec ids, the extradata, and for audio
// the channel count and sample rate.
//
// CodecParams 是一次流编码参数报告：录像器声明轨道所需——codec id、extradata，
// 以及音频的声道数与采样率。
type CodecParams struct {
	Video         astiav.CodecID
	VideoExtra    []byte
	VideoTimeBase astiav.Rational
	Audio         astiav.CodecID
	AudioExtra    []byte
	AudioTimeBase astiav.Rational
	AudioChannels int
	AudioRate     int
}

// PacketSink is the recorder half of a stream. The demuxer hands it a clone of
// every video and audio packet it reads, so a recorder can save the stream
// while the decoder keeps playing it. A sink must be cheap to feed: the decode
// loop runs at frame rate and must never wait on the writer.
//
// 录像端：解复用器每读出一个视频/音频包就送它一份克隆，录像因此与播放并行。
// sink 必须廉价：解码循环按帧率运行，绝不能等录像写入。
type PacketSink interface {
	// WriteVideo is handed a clone of one video packet; the caller keeps the
	// original for the decoder and frees it afterwards.
	WriteVideo(pkt *astiav.Packet)
	// WriteAudio is handed a clone of one audio packet.
	WriteAudio(pkt *astiav.Packet)
	// ParamsChanged reports the stream's current codec parameters, called once
	// after the stream opens (or reopens) and again if they change mid-stream.
	// A recorder compares them with its own to decide whether the stream
	// switched and needs a fresh file.
	ParamsChanged(p CodecParams)
	// Close stops the sink and reports the first error met while flushing.
	// Packets arriving after it are dropped.
	Close() error
}

// recSink is the recorder attached to the stream, guarded by recMu because a
// recorder is attached off the decode loop (when a cell starts recording) while
// packets are fed on it. The sink itself owns its lifetime: the stream only
// holds a reference, and clearing it here does not stop the writer, which may
// still be draining its queue after the stream dies.
//
// recSink 是挂在流上的录像器，由 recMu 保护：录像在主线程开启（cell 开始录像），
// 而包在解码循环上喂。sink 的生命周期归录像器自己：这里只清引用，不停止写入器，
// 流关闭后它还可能排空队列。

// SetRecorder attaches a packet sink to the stream. Packets read after the call
// are cloned into the sink until ClearRecorder or Close. Attaching while the
// stream plays is safe: the demuxer feeds the sink on the decode loop and the
// sink is required not to block.
//
// SetRecorder 把录像器挂到流上：之后的每个包都会克隆一份送 sink，直到
// ClearRecorder 或 Close。播放中途挂载是安全的——解复用器在解码循环上喂 sink，
// 而 sink 不允许阻塞。
func (s *Stream) SetRecorder(sink PacketSink) {
	s.recMu.Lock()
	s.recSink = sink
	s.recMu.Unlock()
	// The attach runs on the main thread, but the codec parameters belong to
	// the decode loop: FFmpeg updates them in place inside ReadFrame when an
	// HLS playlist swaps the variant, so reading them here would race. Flag the
	// request instead; the decode loop re-reports on its next packet (the
	// readPacket path checks paramsPending before feeding the sink). The flag
	// also covers a video-less stream, whose first audio packet does the same.
	// 挂载在主线程，但编码参数归解码循环：HLS 换流时 FFmpeg 在 ReadFrame 内就地
	// 更新它们，这里读会竞态。改为置标志，解码循环在下一个包补交（readPacket
	// 在喂 sink 前检查 paramsPending）。纯音频流的首个音频包也走同一路径。
	s.paramsPending.Store(true)
}

// ClearRecorder detaches the recorder without stopping it. The stream keeps
// running; a recorder that must stop is Closed by its owner.
//
// ClearRecorder 摘掉录像器但不停止它：流继续播放，录像器由持有者 Close。
func (s *Stream) ClearRecorder() {
	s.recMu.Lock()
	s.recSink = nil
	s.recMu.Unlock()
}

// sink returns the attached recorder, or nil.
func (s *Stream) sink() PacketSink {
	s.recMu.Lock()
	r := s.recSink
	s.recMu.Unlock()
	return r
}

// feedRecorder hands a clone of one packet to the attached recorder. Both call
// sites clone first: the decoder frees its own copy once the packet is sent,
// and a sink that outlives the decode loop must own its data.
//
// feedRecorder 把一个包的克隆送给已挂载的录像器。调用点先克隆：解码器发完包就
// 释放自己的副本，而活得比解码循环久的录像器必须持有自己的数据。
func (s *Stream) feedRecorder(pkt *astiav.Packet) {
	if sink := s.sink(); sink != nil {
		cp := pkt.Clone()
		if cp != nil {
			sink.WriteVideo(cp)
		}
	}
}

// feedRecorderAudio is feedRecorder for an audio packet.
func (s *Stream) feedRecorderAudio(pkt *astiav.Packet) {
	if sink := s.sink(); sink != nil {
		cp := pkt.Clone()
		if cp != nil {
			sink.WriteAudio(cp)
		}
	}
}

// videoParamsChanged reports whether the video track's codec parameters differ
// from the ones last reported. The decode loop calls this on every video
// packet, so it compares the bytes directly: formatting a hex fingerprint with
// fmt.Sprintf here would allocate a string for every frame of every cell.
//
// videoParamsChanged 报告视频轨参数是否与上次报告的不同。解码循环每个视频包
// 都调用，因此直接比字节——在这里用 fmt.Sprintf 拼十六进制指纹，等于每格每帧
// 都分配一个字符串。
func videoParamsChanged(codecID astiav.CodecID, extra []byte, lastCodec astiav.CodecID, lastExtra []byte) bool {
	return codecID != lastCodec || !bytes.Equal(extra, lastExtra)
}

// notifyParams hands the stream's current codec parameters to the attached
// recorder. Called once after the stream opens and whenever the parameters
// change; the recorder decides whether the change is worth a new file.
//
// notifyParams 把流当前的编码参数交给已挂载的录像器。开流后调用一次，参数中途
// 变化再调用；是否值得开新文件由录像器决定。
func (s *Stream) notifyParams() {
	sink := s.sink()
	if sink == nil {
		return
	}
	var p CodecParams
	if s.video != nil {
		cp := s.video.CodecParameters()
		p.Video, p.VideoExtra, p.VideoTimeBase = cp.CodecID(), cp.ExtraData(), s.video.TimeBase()
	}
	if s.audioStream != nil {
		cp := s.audioStream.CodecParameters()
		p.Audio, p.AudioExtra, p.AudioTimeBase = cp.CodecID(), cp.ExtraData(), s.audioStream.TimeBase()
		p.AudioChannels = cp.ChannelLayout().Channels()
		p.AudioRate = cp.SampleRate()
	}
	sink.ParamsChanged(p)
}
