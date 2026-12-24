// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package record

import "github.com/asticode/go-astiav"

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
