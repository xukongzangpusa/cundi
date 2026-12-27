// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package record

import (
	"encoding/binary"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/flac"
)

// flacBlockSize is what the STREAMINFO declares for a verbatim track. QuickTime
// reads fLaC-in-MP4 tracks best when both block sizes are the maximum value;
// the frames themselves carry their own size, so this is metadata only.
//
// flacBlockSize 是 verbatim 轨道在 STREAMINFO 里声明的块大小。QuickTime 读取
// MP4 里的 fLaC 轨道时最好两个块大小都取最大值；帧自带尺寸，这只是元数据。
const flacBlockSize = 32768

// flacStreamInfo describes a verbatim FLAC track: the rate and layout the
// audio actually has, a bit depth the samples hold, and no MD5 (a live stream
// has no total digest to compute; readers tolerate its absence).
//
// flacStreamInfo 描述 verbatim FLAC 轨道：音频实际的采样率与布局、样本实际的
// 位深；MD5 留空——直播流没有总摘要可算，读取器容忍缺失。
func flacStreamInfo(rate uint32, channels, depth uint8) *flac.StreamInfo {
	return &flac.StreamInfo{
		MinBlockSize: flacBlockSize,
		MaxBlockSize: flacBlockSize,
		SampleRate:   rate,
		ChannelCount: channels,
		BitDepth:     depth,
	}
}

// flacMaxBlockSize is the most samples one FLAC frame may declare: the header
// stores blocksize-1 in 16 bits.
//
// flacMaxBlockSize 是单个 FLAC 帧能声明的最大样本数：帧头用 16 位存块大小减一。
const flacMaxBlockSize = 65536

// flacEncodeFrame packs one packet's interleaved PCM samples into a FLAC
// frame holding a single verbatim subframe: the samples are copied byte for
// byte, so what is recorded is bit-identical to what the stream carried. The
// frame is self-contained — header, subframe and both CRCs — and becomes one
// fMP4 sample. It returns nil for an empty packet: a FLAC frame cannot declare
// zero samples, so the caller drops the sample instead of writing a bogus one.
//
// flacEncodeFrame 把一个包的交错 PCM 样本打包成一个 FLAC 帧：单一 verbatim
// 子帧，样本逐字节复制，录下来的与流里带的位级一致。帧自包含——头、子帧、两个
// CRC——成为一个 fMP4 样本。空包返回 nil：FLAC 帧不能声明零样本，调用者丢弃该
// 样本而不是写一个非法帧。头部声明的块大小按每声道计，样本数要除掉声道数。
func flacEncodeFrame(pcm []byte, rate uint32, channels, depth uint8, sampleNum uint64) []byte {
	if channels == 0 {
		channels = 1
	}
	bps := bytesPerSample(depth)
	samples := len(pcm) / bps / int(channels)
	if samples == 0 {
		return nil
	}
	if samples > flacMaxBlockSize {
		// The header stores blocksize-1 in 16 bits, so a longer packet must be
		// cut at the maximum: writing the low 16 bits would declare a shorter
		// block than the subframe carries and corrupt every following byte of
		// the frame. A single RTP/PCM packet is nowhere near this long (65536
		// samples is over eight seconds at 8 kHz).
		samples = flacMaxBlockSize
		pcm = pcm[:samples*bps*int(channels)]
	}
	buf := make([]byte, 0, len(pcm)+64)

	rateCode := flacRateCode(rate)
	buf = append(buf, 0xFF, 0xF9) // sync + variable blocking strategy
	buf = append(buf, flacBlocksizeCode(samples)<<4|rateCode)
	buf = append(buf, uint8(channels-1)<<4|flacDepthCode(depth)<<1|0)

	// A variable-blocksize frame carries its sample number, FLAC's own UTF-8
	// coding, so a player can place the frame even without the previous one.
	// Go's utf8.EncodeRune tops out at 21 bits (and turns larger values into
	// RuneError); FLAC allows 36, which a one-hour 48 kHz track needs.
	buf = append(buf, flacUTF8(sampleNum)...)

	// Blocksize follows the header when its code says so: one byte for up to
	// 256 samples, two beyond.
	var num [2]byte
	switch flacBlocksizeCode(samples) {
	case 0x6:
		buf = append(buf, byte(samples-1))
	case 0x7:
		binary.BigEndian.PutUint16(num[:], uint16(samples-1))
		buf = append(buf, num[:]...)
	}

	// The rate field is a table lookup for common rates; 0xC/0xD/0xE mean the
	// real value follows the blocksize. Without it the frame header is malformed
	// and the CRC-8 covers the wrong bytes.
	if rateCode == 0xD {
		r := rate
		if r > 0xFFFF {
			r = 0xFFFF
		}
		binary.BigEndian.PutUint16(num[:], uint16(r))
		buf = append(buf, num[:]...)
	}

	buf = append(buf, crc8(buf))

	// Verbatim subframe: the 8-bit header says "copy the samples as they are".
	buf = append(buf, 0x02)
	buf = append(buf, pcm...)

	var crc [2]byte
	binary.BigEndian.PutUint16(crc[:], crc16(buf))
	return append(buf, crc[:]...)
}

// bytesPerSample is how many bytes one sample takes at a given depth.
func bytesPerSample(depth uint8) int {
	if depth < 8 {
		return 1
	}
	return int(depth / 8)
}

// flacBlocksizeCode picks the header's blocksize field: an 8-bit value for up
// to 256 samples, a 16-bit one beyond.
//
// flacBlocksizeCode 选头部块大小字段：256 样本以内用 8 位值，再多用 16 位。
func flacBlocksizeCode(samples int) byte {
	if samples <= 256 {
		return 0x6
	}
	return 0x7
}

// flacRateCode maps a rate to its 4-bit header code, or 0xD, the escape that
// hands a 16-bit rate in Hz to the frame. 0xC would mean an integral kHz value
// and cannot express rates like 11025.
//
// flacRateCode 把采样率映射到 4 位头部码，或者用逃逸码把 16 位采样率交给帧。
func flacRateCode(rate uint32) byte {
	switch rate {
	case 8000:
		return 0x4
	case 16000:
		return 0x5
	case 22050:
		return 0x6
	case 24000:
		return 0x7
	case 32000:
		return 0x8
	case 44100:
		return 0x9
	case 48000:
		return 0xA
	case 96000:
		return 0xB
	default:
		return 0xD
	}
}

// flacUTF8 encodes a sample number the way FLAC's frame header requires: up
// to 36 bits over seven bytes. Go's utf8.EncodeRune is Unicode's 21-bit coding
// and turns any larger number into U+FFFD, which silently resets the sample
// counter a little over 43 seconds into a 48 kHz recording.
//
// flacUTF8 按 FLAC 帧头要求编码样本号：最多 36 位、七字节。Go 的
// utf8.EncodeRune 是 Unicode 的 21 位编码，更大的数会变成 U+FFFD，
// 48kHz 录像约 43 秒后样本号就被悄悄重置。
func flacUTF8(n uint64) []byte {
	// The lead byte holds 7 bits for a one-byte value, then 5, 4, 3, 2, 1 and
	// finally none; every continuation byte holds six. Pick the count by the
	// value's width, not by peeling six bits at a time — 127 is one byte, not two.
	count, leadBits := 1, 7
	switch {
	case n < 1<<7:
	case n < 1<<11:
		count, leadBits = 2, 5
	case n < 1<<16:
		count, leadBits = 3, 4
	case n < 1<<21:
		count, leadBits = 4, 3
	case n < 1<<26:
		count, leadBits = 5, 2
	case n < 1<<31:
		count, leadBits = 6, 1
	default:
		count, leadBits = 7, 0
	}
	var out [7]byte
	i := count - 1
	for ; i > 0; i-- {
		out[i] = 0x80 | byte(n&0x3F)
		n >>= 6
	}
	out[0] = byte(n) & (0xFF >> uint(8-leadBits))
	if count > 1 {
		// 0xFF<<(8-count) gives 0xC0/0xE0/.../0xFE for 2..7 bytes.
		out[0] |= 0xFF << uint(8-count)
	}
	return out[:count]
}

// flacDepthCode maps a bit depth to its 3-bit header code.
//
// flacDepthCode 把位深映射到 3 位头部码。
func flacDepthCode(depth uint8) byte {
	switch depth {
	case 8:
		return 0x1
	case 16:
		return 0x4
	case 24:
		return 0x6
	default:
		return 0x7
	}
}

// crc8Table and crc16Table are the FLAC checksums' lookup tables, built once.
// CRC-8: polynomial 0x07. CRC-16: polynomial 0x8005. Neither is reflected,
// which is what the FLAC specification asks for.
//
// crc8Table 与 crc16Table 是 FLAC 校验和的查找表，只建一次。CRC-8 多项式
// 0x07；CRC-16 多项式 0x8005。都不反射——FLAC 规范要求如此。
var (
	crc8Table  [256]byte
	crc16Table [256]uint16
)

func init() {
	for i := 0; i < 256; i++ {
		c := byte(i)
		for j := 0; j < 8; j++ {
			if c&0x80 != 0 {
				c = (c << 1) ^ 0x07
			} else {
				c <<= 1
			}
		}
		crc8Table[i] = c
	}
	for i := 0; i < 256; i++ {
		c := uint16(i)
		for j := 0; j < 8; j++ {
			if c&0x8000 != 0 {
				c = (c << 1) ^ 0x8005
			} else {
				c <<= 1
			}
		}
		crc16Table[i] = c
	}
}

// crc8 checksums one frame header.
func crc8(buf []byte) byte {
	c := byte(0)
	for _, b := range buf {
		c = crc8Table[c^b]
	}
	return c
}

// crc16 checksums a whole frame: header, subframe and samples.
func crc16(buf []byte) uint16 {
	c := uint16(0)
	for _, b := range buf {
		c = (c << 8) ^ crc16Table[byte(c>>8)^b]
	}
	return c
}

// alawToPCM decodes one G.711 A-law byte to 16-bit PCM, per ITU-T G.711.
//
// alawToPCM 按 ITU-T G.711 把一个 G.711 A-law 字节解码成 16 位 PCM。
func alawToPCM(a byte) int16 {
	a ^= 0xD5
	data := int16(((a & 0x0F) << 4) + 8)
	exponent := (a & 0x70) >> 4
	if exponent != 0 {
		data |= 0x100
	}
	if exponent > 1 {
		data <<= exponent - 1
	}
	if a&0x80 == 0 {
		return data
	}
	return -data
}

// ulawToPCM decodes one G.711 µ-law byte the same way.
//
// ulawToPCM 以同样方式把一个 G.711 µ-law 字节解码成 16 位 PCM。
func ulawToPCM(u byte) int16 {
	u = ^u
	exponent := (u & 0x70) >> 4
	data := (int16(((u&0x0F)|0x10)<<1) + 1) << (exponent + 2)
	data -= 0x84
	if u&0x80 == 0 {
		return data
	}
	return -data
}

// g711ToPCM16 converts a whole G.711 packet to interleaved 16-bit PCM, ready
// for the FLAC encoder. The conversion is one table lookup per byte.
//
// g711ToPCM16 把整个 G.711 包转成交错 16 位 PCM，交给 FLAC 编码器。转换每
// 字节一次查表。
func g711ToPCM16(payload []byte, alaw bool) []byte {
	out := make([]byte, len(payload)*2)
	for i, b := range payload {
		var s int16
		if alaw {
			s = alawToPCM(b)
		} else {
			s = ulawToPCM(b)
		}
		out[i*2] = byte(s >> 8)
		out[i*2+1] = byte(s)
	}
	return out
}

// pcmNormalize hands raw PCM to the FLAC encoder in the byte order FLAC
// expects: samples are big-endian. Little-endian sources are swapped; deeper
// samples are padded the same way. Eight-bit samples need no swapping.
//
// pcmNormalize 把原始 PCM 按 FLAC 期望字节序交给编码器：样本大端。小端来源
// 交换字节；更深样本同样处理；8 位样本无需交换。
func pcmNormalize(payload []byte, depth uint8, littleEndian bool) []byte {
	if depth == 8 || !littleEndian {
		return payload
	}
	out := make([]byte, len(payload))
	n := bytesPerSample(depth)
	for base := 0; base+n <= len(payload); base += n {
		for j := 0; j < n; j++ {
			out[base+j] = payload[base+n-1-j]
		}
	}
	return out
}
