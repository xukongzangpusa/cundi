// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package record

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/asticode/go-astiav"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
	"github.com/bluenviron/mediacommon/v2/pkg/formats/fmp4"
	mcodecs "github.com/bluenviron/mediacommon/v2/pkg/formats/mp4/codecs"
)

// trackKind says which of the two fMP4 tracks a sample belongs to.
type trackKind int

const (
	trackVideo trackKind = iota
	trackAudio
)

// trackParams is what the recorder learns about one track from the stream's
// codec parameters: enough to declare the fMP4 track and to interpret the
// packets that follow.
//
// trackParams 是录像器从流参数里学到的单轨描述：声明 fMP4 轨道、解读后续包
// 所需的全部信息。
type trackParams struct {
	kind       trackKind
	codecID    astiav.CodecID
	extra      []byte // codec extradata, may be empty
	channels   int
	sampleRate int
}

// videoParams builds the video track's parameters from a stream.
func videoParams(codecID astiav.CodecID, extra []byte) trackParams {
	return trackParams{kind: trackVideo, codecID: codecID, extra: extra}
}

// audioParams builds the audio track's parameters from a stream.
func audioParams(codecID astiav.CodecID, extra []byte, channels, rate int) trackParams {
	return trackParams{kind: trackAudio, codecID: codecID, extra: extra, channels: channels, sampleRate: rate}
}

// fmp4InitTrack is one declared track of an fMP4 initialization block: a mirror
// of the library's InitTrack so the recorder can build the init lazily, once
// the parameters (or the first keyframe) are known.
type fmp4InitTrack = fmp4.InitTrack

// initTrack declares one fMP4 track from the parameters. It reports whether
// the codec is one the recorder can write: video needs its parameter sets
// (extradata, or the first keyframe's NALUs as a fallback), audio needs a
// known container mapping.
//
// initTrack 按参数声明一条 fMP4 轨道，并报告该 codec 是否可录：视频需要参数集
// （extradata，缺省时用首个关键帧的 NALU 兜底），音频需要已知的封装映射。
func (p trackParams) initTrack(id int, fallback func() ([]byte, error)) (*fmp4InitTrack, error) {
	if p.kind == trackVideo {
		return p.videoInitTrack(id, fallback)
	}
	return p.audioInitTrack(id)
}

// videoInitTrack builds the video track. H.264 and H.265 carry their parameter
// sets in extradata; a stream that leaves them out is still recordable once
// its first keyframe arrives, which is what the fallback extracts.
//
// videoInitTrack 建视频轨道。H.264/H.265 的参数集在 extradata；extradata 缺失
// 的流，等首个关键帧到达后可录——兜底即从那里提取。
func (p trackParams) videoInitTrack(id int, fallback func() ([]byte, error)) (*fmp4InitTrack, error) {
	var codec mcodecs.Codec
	switch p.codecID {
	case astiav.CodecIDH264:
		sps, pps, err := h264Params(p.extra, fallback)
		if err != nil {
			return nil, err
		}
		codec = &mcodecs.H264{SPS: sps, PPS: pps}
	case astiav.CodecIDH265:
		vps, sps, pps, err := h265Params(p.extra, fallback)
		if err != nil {
			return nil, err
		}
		codec = &mcodecs.H265{VPS: vps, SPS: sps, PPS: pps}
	default:
		return nil, fmt.Errorf("record: unsupported video codec %s", p.codecID)
	}
	return &fmp4InitTrack{ID: id, TimeScale: 90000, Codec: codec}, nil
}

// audioInitTrack builds the audio track. AAC carries its AudioSpecificConfig
// in extradata; Opus only needs its channel count; G.711 and PCM are stored
// as FLAC verbatim frames, whose stream info needs the rate and channels.
//
// audioInitTrack 建音频轨道。AAC 的 AudioSpecificConfig 在 extradata；Opus 只
// 需要声道数；G.711 与 PCM 以 FLAC verbatim 帧存储，stream info 需要采样率与
// 声道数。
func (p trackParams) audioInitTrack(id int) (*fmp4InitTrack, error) {
	var (
		codec mcodecs.Codec
		scale uint32
	)
	switch p.codecID {
	case astiav.CodecIDAac:
		asc := mpeg4audio.AudioSpecificConfig{}
		if len(p.extra) > 0 {
			if err := asc.Unmarshal(p.extra); err != nil {
				return nil, fmt.Errorf("record: parse AAC config failed: %w", err)
			}
		}
		codec = &mcodecs.MPEG4Audio{Config: asc}
		scale = audioScale(p.sampleRate)
	case astiav.CodecIDOpus:
		codec = &mcodecs.Opus{ChannelCount: p.channels}
		scale = 48000
	case astiav.CodecIDPcmAlaw, astiav.CodecIDPcmMulaw,
		astiav.CodecIDPcmS16Le, astiav.CodecIDPcmS16Be,
		astiav.CodecIDPcmS24Le, astiav.CodecIDPcmS24Be,
		astiav.CodecIDPcmS32Le, astiav.CodecIDPcmS32Be,
		astiav.CodecIDPcmU8:
		codec, scale = p.flacTrack()
	default:
		return nil, fmt.Errorf("record: unsupported audio codec %s", p.codecID)
	}
	return &fmp4InitTrack{ID: id, TimeScale: scale, Codec: codec}, nil
}

// flacTrack declares a FLAC verbatim track for G.711 or PCM audio. The stream
// info carries the real rate and channels; the bit depth is what the samples
// hold (G.711 is converted to 16-bit PCM, raw PCM keeps its own).
//
// flacTrack 为 G.711 或 PCM 音频声明 FLAC verbatim 轨道。stream info 携带真实
// 采样率与声道数；位深即样本内容（G.711 转成 16 位 PCM，原始 PCM 保持自身）。
func (p trackParams) flacTrack() (mcodecs.Codec, uint32) {
	depth := uint8(16)
	if p.codecID != astiav.CodecIDPcmAlaw && p.codecID != astiav.CodecIDPcmMulaw {
		depth = pcmBitDepth(p.codecID)
	}
	rate := p.sampleRate
	if rate <= 0 {
		rate = 8000
	}
	ch := p.channels
	if ch <= 0 {
		ch = 1
	}
	return &mcodecs.FLAC{StreamInfo: flacStreamInfo(uint32(rate), uint8(ch), depth)}, uint32(rate)
}

// audioScale defaults a missing sample rate so the track still declares a
// timescale; AAC without a rate is the only case that reaches it.
func audioScale(rate int) uint32 {
	if rate > 0 {
		return uint32(rate)
	}
	return 44100
}

// h264Params extracts SPS and PPS from extradata, in whichever form the
// container carries it: Annex B for TS streams, an AVCDecoderConfiguration
// record for FLV and MP4. A stream that carries neither falls back to the
// first keyframe's NALUs.
//
// h264Params 从 extradata 提取 SPS/PPS，容器给什么格式就解什么：TS 流是
// Annex B，FLV 与 MP4 是 avcC 记录。都没有的流用首个关键帧的 NALU 兑底。
func h264Params(extra []byte, fallback func() ([]byte, error)) (sps, pps []byte, err error) {
	if len(extra) > 0 {
		if isAnnexB(extra) {
			var au h264.AnnexB
			if err = au.Unmarshal(extra); err == nil {
				for _, nalu := range au {
					if len(nalu) == 0 {
						continue
					}
					switch nalu[0] & 0x1F {
					case 7:
						sps = nalu
					case 8:
						pps = nalu
					}
				}
			}
		} else if s, p, ok := parseAvcC(extra); ok {
			sps, pps = s, p
		}
	}
	if (len(sps) > 0 && len(pps) > 0) || fallback == nil {
		return sps, pps, nil
	}
	au, err := fallback()
	if err != nil {
		return nil, nil, err
	}
	for _, nalu := range splitNALUs(au) {
		if len(nalu) == 0 {
			continue
		}
		switch nalu[0] & 0x1F {
		case 7:
			sps = nalu
		case 8:
			pps = nalu
		}
	}
	if len(sps) == 0 || len(pps) == 0 {
		return nil, nil, errors.New("record: no H.264 parameter sets in stream")
	}
	return sps, pps, nil
}

// h265Params extracts VPS, SPS and PPS. Extradata of an H.265 stream is Annex
// B for TS or an HEVCDecoderConfiguration record for FLV and MP4; the fallback
// splits the first keyframe's NALUs whichever way they arrive.
//
// h265Params 提取 VPS/SPS/PPS。H.265 流的 extradata：TS 是 Annex B，FLV 与
// MP4 是 hvcC 记录；兑底按到达格式分割首个关键帧的 NALU。
func h265Params(extra []byte, fallback func() ([]byte, error)) (vps, sps, pps []byte, err error) {
	if len(extra) > 0 {
		if isAnnexB(extra) {
			for _, nalu := range splitAnnexB(extra) {
				if len(nalu) == 0 {
					continue
				}
				switch (nalu[0] >> 1) & 0x3F {
				case 32:
					vps = nalu
				case 33:
					sps = nalu
				case 34:
					pps = nalu
				}
			}
		} else if v, s, p, ok := parseHvcC(extra); ok {
			vps, sps, pps = v, s, p
		}
	}
	if (len(vps) > 0 && len(sps) > 0 && len(pps) > 0) || fallback == nil {
		return vps, sps, pps, nil
	}
	au, err := fallback()
	if err != nil {
		return nil, nil, nil, err
	}
	for _, nalu := range splitNALUs(au) {
		if len(nalu) == 0 {
			continue
		}
		switch (nalu[0] >> 1) & 0x3F {
		case 32:
			vps = nalu
		case 33:
			sps = nalu
		case 34:
			pps = nalu
		}
	}
	if len(vps) == 0 || len(sps) == 0 || len(pps) == 0 {
		return nil, nil, nil, errors.New("record: no H.265 parameter sets in stream")
	}
	return vps, sps, pps, nil
}

// splitAnnexB cuts one Annex B access unit into its NALUs, on 3- or 4-byte
// start codes. mediacommon ships a splitter for H.264; H.265 has none, so the
// recorder carries this small one for both.
//
// splitAnnexB 把一个 Annex B 访问单元按 3/4 字节起始码切成 NALU。mediacommon
// 自带 H.264 分割器；H.265 没有，录像器自带这个小工具，两者通用。
func splitAnnexB(buf []byte) [][]byte {
	var out [][]byte
	// findStartCode reports where the next start code begins and how many
	// bytes it takes. Leading zeros belong to the code, so the scan never
	// steps past the 01 that ends it.
	// findStartCode 报告下一个起始码的起点与长度。前导零属于码本身，扫描
	// 绝不会跨过结尾的 01。
	findStartCode := func(from int) (int, int) {
		for i := from; i+3 <= len(buf); i++ {
			if buf[i] == 0 && buf[i+1] == 0 && buf[i+2] == 1 {
				return i, 3
			}
			if i+4 <= len(buf) && buf[i] == 0 && buf[i+1] == 0 && buf[i+2] == 0 && buf[i+3] == 1 {
				return i, 4
			}
		}
		return -1, 0
	}
	start, size := findStartCode(0)
	if start < 0 {
		return nil
	}
	pos := start + size
	for pos < len(buf) {
		next, _ := findStartCode(pos)
		if next < 0 {
			out = append(out, buf[pos:])
			break
		}
		out = append(out, buf[pos:next])
		_, size = findStartCode(next)
		pos = next + size
	}
	return out
}

// splitLengthPrefixed cuts an hvcC-style record into its NALUs: a 4-byte
// big-endian length before each one.
//
// splitLengthPrefixed 把 hvcC 记录按 4 字节大端长度前缀切成 NALU。
func splitLengthPrefixed(buf []byte) [][]byte {
	var out [][]byte
	for pos := 0; pos+4 <= len(buf); {
		n := int(buf[pos])<<24 | int(buf[pos+1])<<16 | int(buf[pos+2])<<8 | int(buf[pos+3])
		pos += 4
		if n <= 0 || pos+n > len(buf) {
			break
		}
		out = append(out, buf[pos:pos+n])
		pos += n
	}
	return out
}

// pcmBitDepth maps a PCM codec id to the FLAC bit depth its samples hold.
//
// pcmBitDepth 把 PCM codec id 映射到样本实际的 FLAC 位深。
func pcmBitDepth(id astiav.CodecID) uint8 {
	switch id {
	case astiav.CodecIDPcmU8:
		return 8
	case astiav.CodecIDPcmS16Le, astiav.CodecIDPcmS16Be:
		return 16
	case astiav.CodecIDPcmS24Le, astiav.CodecIDPcmS24Be:
		return 24
	default:
		return 32
	}
}

// isAnnexB reports whether buf begins with an Annex B start code (00 00 01 or
// 00 00 00 01). That is the whole difference between the two wire formats the
// recorder meets: TS streams (HLS, local .ts) carry Annex B, while FLV and MP4
// carry length-prefixed NALUs — an AVCC length of one million would need a
// leading zero triple that no real NALU has, so the prefix check separates them
// reliably.
//
// isAnnexB 报告 buf 是否以 Annex B 起始码（00 00 01 / 00 00 00 01）开头。这是
// 录像器遇到的两种线上格式的全部区别：TS 流（HLS、本地 .ts）是 Annex B，FLV
// 与 MP4 是长度前缀 NALU——AVCC 长度要凑出前导三零需要一个不存在的百万级
// NALU，前缀检查因此可靠区分。
func isAnnexB(buf []byte) bool {
	if len(buf) >= 4 && buf[0] == 0 && buf[1] == 0 && buf[2] == 0 && buf[3] == 1 {
		return true
	}
	return len(buf) >= 3 && buf[0] == 0 && buf[1] == 0 && buf[2] == 1
}

// splitNALUs cuts one packet into its NALUs in whichever format the demuxer
// delivered it: start codes mean Annex B, anything else is the 4-byte
// length-prefixed form FLV and MP4 use.
//
// splitNALUs 把一个包按解复用器送来的格式切成 NALU：起始码即 Annex B，其余
// 是 FLV 与 MP4 用的 4 字节长度前缀形式。
func splitNALUs(data []byte) [][]byte {
	if isAnnexB(data) {
		return splitAnnexB(data)
	}
	return splitLengthPrefixed(data)
}

// parseAvcC extracts SPS and PPS from an AVCDecoderConfigurationRecord — the
// extradata FLV and MP4 carry for H.264. The record's parameter sets ride with
// two-byte lengths, unlike the packets they describe.
//
// parseAvcC 从 avcC 记录（FLV 与 MP4 的 H.264 extradata）提取 SPS/PPS。记录里
// 参数集带 2 字节长度，与它们所描述的包不同。
func parseAvcC(extra []byte) (sps, pps []byte, ok bool) {
	if len(extra) < 7 || extra[0] != 1 {
		return nil, nil, false
	}
	pos := 5
	nSps := int(extra[pos]) & 0x1F
	pos++
	for i := 0; i < nSps && pos+2 <= len(extra); i++ {
		n := int(extra[pos])<<8 | int(extra[pos+1])
		pos += 2
		if n <= 0 || pos+n > len(extra) {
			return nil, nil, false
		}
		if i == 0 {
			sps = extra[pos : pos+n]
		}
		pos += n
	}
	if pos >= len(extra) {
		return nil, nil, false
	}
	nPps := int(extra[pos])
	pos++
	for i := 0; i < nPps && pos+2 <= len(extra); i++ {
		n := int(extra[pos])<<8 | int(extra[pos+1])
		pos += 2
		if n <= 0 || pos+n > len(extra) {
			return nil, nil, false
		}
		if i == 0 {
			pps = extra[pos : pos+n]
		}
		pos += n
	}
	return sps, pps, len(sps) > 0 && len(pps) > 0
}

// parseHvcC extracts VPS, SPS and PPS from an HEVCDecoderConfigurationRecord —
// the extradata FLV and MP4 carry for H.265. A 23-byte fixed header precedes the
// NALU arrays, and each array holds a one-byte type, a two-byte count and
// two-byte-length NALUs.
//
// parseHvcC 从 hvcC 记录（FLV 与 MP4 的 H.265 extradata）提取 VPS/SPS/PPS。固定
// 头 23 字节，其后是 NALU 数组：1 字节类型、2 字节数量、逐个 2 字节长度。
func parseHvcC(extra []byte) (vps, sps, pps []byte, ok bool) {
	if len(extra) < 24 || extra[0] != 1 {
		return nil, nil, nil, false
	}
	pos := 23
	arrays := int(extra[22])
	for a := 0; a < arrays && pos+3 <= len(extra); a++ {
		naluType := extra[pos] & 0x3F
		pos++
		count := int(extra[pos])<<8 | int(extra[pos+1])
		pos += 2
		for i := 0; i < count && pos+2 <= len(extra); i++ {
			n := int(extra[pos])<<8 | int(extra[pos+1])
			pos += 2
			if n <= 0 || pos+n > len(extra) {
				return nil, nil, nil, false
			}
			switch naluType {
			case 32:
				vps = extra[pos : pos+n]
			case 33:
				sps = extra[pos : pos+n]
			case 34:
				pps = extra[pos : pos+n]
			}
			pos += n
		}
	}
	return vps, sps, pps, len(vps) > 0 && len(sps) > 0 && len(pps) > 0
}

// inBandParams scans one video access unit for parameter sets: SPS and PPS for
// H.264, VPS, SPS and PPS for H.265. A GB camera — or the FLV puller that
// repackages it — sends fresh parameter sets with keyframes, in the same NALU
// list the slice headers ride in, whatever the wire format is.
//
// inBandParams 扫描一个视频访问单元里的参数集：H.264 的 SPS/PPS，H.265 的
// VPS/SPS/PPS。GB 摄像机（或重封装它的 FLV 拉流器）随关键帧送新参数集，与
// 切片头同一批 NALU，线上格式无关。
func inBandParams(codecID astiav.CodecID, au [][]byte) (vps, sps, pps []byte) {
	switch codecID {
	case astiav.CodecIDH264:
		for _, nalu := range au {
			if len(nalu) == 0 {
				continue
			}
			switch nalu[0] & 0x1F {
			case 7:
				sps = nalu
			case 8:
				pps = nalu
			}
		}
	case astiav.CodecIDH265:
		for _, nalu := range au {
			if len(nalu) == 0 {
				continue
			}
			switch (nalu[0] >> 1) & 0x3F {
			case 32:
				vps = nalu
			case 33:
				sps = nalu
			case 34:
				pps = nalu
			}
		}
	}
	return vps, sps, pps
}

// inBandChanged reports whether the parameter sets a packet carries differ
// from the ones the current file's video track was declared with. The packet
// must carry a complete set (both SPS and PPS for H.264, all three for H.265)
// before a switch is declared — a lone SPS with an unchanged PPS is not a
// resolution change, and redeclaring the track on partial data would write a
// declaration that decodes nothing.
//
// inBandChanged 报告包携带的参数集是否与当前文件视频轨声明的不同。只有包带
// 全套参数（H.264 的 SPS+PPS，H.265 的三件）才算切换——只有 SPS 而 PPS 未变
// 不是换分辨率，拿残缺数据重建声明只会写出一个解不出来的轨道。
func inBandChanged(codecID astiav.CodecID, it *fmp4.InitTrack, vps, sps, pps []byte) bool {
	if it == nil || it.Codec == nil {
		return false
	}
	switch c := it.Codec.(type) {
	case *mcodecs.H264:
		return sps != nil && pps != nil &&
			(!bytes.Equal(c.SPS, sps) || !bytes.Equal(c.PPS, pps))
	case *mcodecs.H265:
		return vps != nil && sps != nil && pps != nil &&
			(!bytes.Equal(c.VPS, vps) || !bytes.Equal(c.SPS, sps) || !bytes.Equal(c.PPS, pps))
	}
	return false
}

// annexBJoin wraps NALUs back into one Annex B access unit — the form the
// parameter extraction in this file reads — from pieces picked out of a
// length-prefixed packet.
//
// annexBJoin 把 NALU 重新包回 Annex B 访问单元——本文件参数提取读的形式——
// 材料取自长度前缀包。
func annexBJoin(nalus ...[]byte) []byte {
	var out []byte
	for _, n := range nalus {
		if len(n) == 0 {
			continue
		}
		out = append(out, 0, 0, 0, 1)
		out = append(out, n...)
	}
	return out
}
