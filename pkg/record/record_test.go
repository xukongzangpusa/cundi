// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package record

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/asticode/go-astiav"

	"github.com/bluenviron/mediacommon/v2/pkg/formats/fmp4"
)

// annexb wraps NALUs into one Annex B access unit.
//
// annexb 把 NALU 打成 Annex B 访问单元。
func annexb(nalus ...[]byte) []byte {
	var out []byte
	for _, n := range nalus {
		out = append(out, 0, 0, 0, 1)
		out = append(out, n...)
	}
	return out
}

// spsOf returns a parseable baseline SPS — the byte pattern an ITU spec
// baseline stream carries, which the recorder's track declaration parses for
// its width and height. level 仅测试区分用：改低 3 位不影响解析。
// \n
// spsOf 返回可解析的 baseline SPS——ITU 规范基线流的字节样式，录像器声明轨道时
// 要解析它得到宽高。
func spsOf(level byte) []byte {
	return []byte{
		0x67, 0x42, 0xc0, level, 0xd9, 0x00, 0x78, 0x02,
		0x27, 0xe5, 0x84, 0x00, 0x00, 0x03, 0x00, 0x04,
		0x00, 0x00, 0x03, 0x00, 0xf0, 0x3c, 0x60, 0xc9, 0x20,
	}
}

// ppsOf returns the matching baseline PPS.
func ppsOf() []byte {
	return []byte{0x08, 0x06, 0x07, 0x08}
}

// avcc wraps NALUs into one length-prefixed access unit — the form FLV and MP4
// deliver, which is what the WHEP, RTSP, RTMP, HTTP-FLV and WS-FLV pullers
// feed the player.
//
// avcc 把 NALU 打成长度前缀访问单元——FLV 与 MP4 的交付形式，也是 WHEP、
// RTSP、RTMP、HTTP-FLV、WS-FLV 拉流器喂给播放器的样子。
func avcc(nalus ...[]byte) []byte {
	var out []byte
	for _, n := range nalus {
		out = binary.BigEndian.AppendUint32(out, uint32(len(n)))
		out = append(out, n...)
	}
	return out
}

// avcCOf builds the AVCDecoderConfigurationRecord those containers carry as
// extradata: the SPS/PPS ride with two-byte lengths.
//
// avcCOf 构造这些容器作为 extradata 携带的 avcC 记录：SPS/PPS 带 2 字节长度。
func avcCOf(sps, pps []byte) []byte {
	out := []byte{1, sps[1], sps[2], sps[3], 0xFF, 0xE1}
	out = binary.BigEndian.AppendUint16(out, uint16(len(sps)))
	out = append(out, sps...)
	out = append(out, 1)
	out = binary.BigEndian.AppendUint16(out, uint16(len(pps)))
	return append(out, pps...)
}

// idrOf/pOf build a slice-header-only IDR and a P-frame NALU of a payload length.
func idrOf(payload byte, n int) []byte {
	return append([]byte{0x65}, bytes.Repeat([]byte{payload}, n)...)
}
func pOf(payload byte, n int) []byte {
	return append([]byte{0x41}, bytes.Repeat([]byte{payload}, n)...)
}

// vidPacket builds one video packet with data and a DTS.
//
// vidPacket 构造带数据与 DTS 的视频包。
func vidPacket(data []byte, dts int64) *astiav.Packet {
	p := astiav.AllocPacket()
	_ = p.FromData(data)
	p.SetPts(dts)
	p.SetDts(dts)
	p.SetStreamIndex(0)
	return p
}

// audPacket builds one audio packet the same way.
func audPacket(data []byte, dts int64) *astiav.Packet {
	p := astiav.AllocPacket()
	_ = p.FromData(data)
	p.SetPts(dts)
	p.SetDts(dts)
	p.SetStreamIndex(1)
	return p
}

// testH264Params reports the parameters of one H.264 test stream.
func testH264Params(extra []byte) CodecParams {
	return CodecParams{
		Video:         astiav.CodecIDH264,
		VideoExtra:    extra,
		VideoTimeBase: astiav.NewRational(1, 90000),
	}
}

// TestRecorderWritesPlayableFile records a synthetic H.264 + AAC stream and
// checks the file holds the boxes a player needs: ftyp, moov, and at least one
// moof/mdat pair. The synthetic NALUs need not decode — the container is what
// is under test.
//
// TestRecorderWritesPlayableFile 录合成 H.264+AAC 流并检查文件含播放器所需的
// box：ftyp、moov、至少一对 moof/mdat。合成 NALU 无需可解——被测的是封装。
func TestRecorderWritesPlayableFile(t *testing.T) {
	dir := t.TempDir()
	r := NewRecorder(dir, "stream")

	extra := annexb(spsOf(0x28), ppsOf())
	r.ParamsChanged(CodecParams{
		Video:         astiav.CodecIDH264,
		VideoExtra:    extra,
		VideoTimeBase: astiav.NewRational(1, 90000),
		Audio:         astiav.CodecIDAac,
		AudioExtra:    []byte{0x12, 0x34},
		AudioTimeBase: astiav.NewRational(1, 44100),
		AudioChannels: 2,
		AudioRate:     44100,
	})

	r.WriteVideo(vidPacket(annexb(spsOf(0x28), ppsOf(), idrOf(0xCC, 32)), 0))
	for i := 1; i <= 30; i++ {
		r.WriteVideo(vidPacket(annexb(pOf(0xDD, 32)), int64(i)*3600))
	}
	for i := 0; i < 40; i++ {
		r.WriteAudio(audPacket([]byte{0x01, 0x02, 0x03, 0x04}, int64(i)*1024))
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	files := listMP4s(t, dir)
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d: %v", len(files), files)
	}
	boxes := scanBoxes(t, files[0])
	for _, w := range []string{"ftyp", "moov", "moof", "mdat"} {
		if !boxes.has(w) {
			t.Errorf("file is missing the %v box; got %v", w, boxes.all())
		}
	}
	if boxes.count("moof") < 1 {
		t.Errorf("expected at least one fragment, got %d", boxes.count("moof"))
	}
}

// TestSegmentWriterAcrossFlushes drives the writer through several flushes with
// a real gap between samples. The periodic ticker empties held while seen stays
// set; the next addSample used to index held[-1] and panic. Live recordings run
// for minutes, so any of them crossed this boundary — the old tests finished
// inside one partInterval and never did. The file must end with complete
// fragments and a plausible duration.
//
// TestSegmentWriterAcrossFlushes 让写入器经历多次分片、样本之间留真实间隔。
// 定时 flushPart 会清空 held 但保留 seen，下一个 addSample 曾访问 held[-1] 而
// panic。直播录像长达数分钟，必然跨过这个边界——旧测试都在一个 partInterval
// 内结束，从未覆盖。文件最终要有完整分片和合理时长。
func TestSegmentWriterAcrossFlushes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "parts.mp4")
	sps, pps := spsOf(0x28), ppsOf()
	vt, err := videoParams(astiav.CodecIDH264, annexb(sps, pps)).initTrack(1, nil)
	if err != nil {
		t.Fatalf("initTrack: %v", err)
	}
	sw, err := openSegment(path, vt, nil)
	if err != nil {
		t.Fatalf("openSegment: %v", err)
	}

	// 3 flushes, each holding ~20 frames at 25 fps. 90 kHz time base: 3600
	// ticks per frame. Nothing sleeps: the flushes are driven directly, which
	// is what the ticker does every partInterval.
	// 3 次分片，每次约 20 帧（25fps）。90kHz 时基：每帧 3600 tick。不 sleep：
	// 直接驱动 flush，与 ticker 每 partInterval 做的事相同。
	for part := 0; part < 3; part++ {
		for i := 0; i < 20; i++ {
			dts := int64(part*20+i) * 3600
			s := &fmp4.Sample{Payload: avcc(idrOf(byte(part), 16))}
			if !sw.addSample(trackVideo, s, dts) {
				t.Fatalf("addSample part=%d frame=%d rejected", part, i)
			}
		}
		if err := sw.flushPart(); err != nil {
			t.Fatalf("flushPart %d: %v", part, err)
		}
	}
	if err := sw.close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	boxes := scanBoxes(t, path)
	if got := boxes.count("moof"); got < 3 {
		t.Errorf("expected at least 3 fragments after 3 flushes, got %d", got)
	}
	if !boxes.has("mdat") {
		t.Errorf("file carries no media data")
	}
	dur := probe(t, mustFFprobe(t), path, "-show_entries", "format=duration", "-of", "csv=p=0", path)
	seconds, err := strconv.ParseFloat(dur, 64)
	if err != nil {
		t.Fatalf("parse duration %q: %v", dur, err)
	}
	// 60 frames at 25 fps = 2.4 s. The last frame's duration comes from the
	// last real gap, so allow a frame either way.
	// 60 帧 / 25fps = 2.4 秒。末帧时长取最后的真实间隔，允许一帧误差。
	if seconds < 2.2 || seconds > 2.7 {
		t.Errorf("duration %.3f s, want ~2.4 s", seconds)
	}
}

func mustFFprobe(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe is not installed")
	}
	return p
}

// TestRecorderRotatesOnParamsChange records a stream whose parameters change
// mid-way (a publisher switching resolution) and checks both files are written:
// the old one closed complete, the new one opened with the new tracks.
//
// TestRecorderRotatesOnParamsChange 录一个中途换参数的流（推流端换分辨率），检查
// 两个文件都写出：旧文件完整关闭，新文件用新轨道打开。
func TestRecorderRotatesOnParamsChange(t *testing.T) {
	dir := t.TempDir()
	r := NewRecorder(dir, "stream")

	oldExtra := annexb(spsOf(0x28), ppsOf())
	newExtra := annexb(spsOf(0x29), ppsOf()) // level 40 → 41：解析后是不同的流参数
	r.ParamsChanged(testH264Params(oldExtra))
	r.WriteVideo(vidPacket(annexb(spsOf(0x28), ppsOf(), idrOf(0x01, 16)), 0))
	for i := 1; i <= 10; i++ {
		r.WriteVideo(vidPacket(annexb(pOf(0x02, 16)), int64(i)*3600))
	}

	// The switch: new parameter sets, same stream.
	r.ParamsChanged(testH264Params(newExtra))
	for i := 11; i <= 30; i++ {
		r.WriteVideo(vidPacket(annexb(spsOf(0x29), ppsOf(), idrOf(0x03, 16)), int64(i)*3600))
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	files := listMP4s(t, dir)
	if len(files) != 2 {
		t.Fatalf("expected 2 files after the parameter change, got %d: %v", len(files), files)
	}
	for _, f := range files {
		boxes := scanBoxes(t, f)
		for _, w := range []string{"ftyp", "moov", "moof"} {
			if !boxes.has(w) {
				t.Errorf("%s is missing %v; got %v", filepath.Base(f), w, boxes.all())
			}
		}
	}
}

// TestRecorderRecordsG711 records a G.711 A stream and checks its audio track
// is declared as FLAC, so the file carries fLaC rather than a raw track.
//
// TestRecorderRecordsG711 录 G.711 A 流并检查其音频轨道声明为 FLAC，文件携带
// fLaC 而不是裸轨道。
func TestRecorderRecordsG711(t *testing.T) {
	dir := t.TempDir()
	r := NewRecorder(dir, "g711")
	r.ParamsChanged(CodecParams{
		Video:         astiav.CodecIDH264,
		VideoExtra:    annexb(spsOf(0x28), ppsOf()),
		VideoTimeBase: astiav.NewRational(1, 90000),
		Audio:         astiav.CodecIDPcmAlaw,
		AudioTimeBase: astiav.NewRational(1, 8000),
		AudioChannels: 1,
		AudioRate:     8000,
	})
	r.WriteVideo(vidPacket(annexb(spsOf(0x28), ppsOf(), idrOf(0x99, 16)), 0))
	for i := 1; i <= 10; i++ {
		r.WriteVideo(vidPacket(annexb(pOf(0x99, 16)), int64(i)*3600))
	}
	for i := 0; i < 50; i++ {
		r.WriteAudio(audPacket(bytes.Repeat([]byte{byte(i)}, 160), int64(i)*160))
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	files := listMP4s(t, dir)
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}
	if !scanBoxes(t, files[0]).has("mdat") {
		t.Errorf("recorded file carries no media data")
	}
	// The FLAC track's samples are frames starting with the sync code; a
	// recorded frame proves the G.711 path produced FLAC, not raw G.711.
	if !bytes.Contains(fileBytes(t, files[0]), []byte{0xFF, 0xF9}) {
		t.Errorf("no FLAC frame found in the recording")
	}
}

// TestRecorderWritesAVCCStream records a stream delivered the way the FLV
// pullers (WHEP, RTSP, RTMP, HTTP-FLV, WS-FLV) feed the player: length-prefixed
// packets with an avcC record as extradata. The Annex B assumption once failed
// here with 视频包没有 NALU; this test pins the fix.
//
// TestRecorderWritesAVCCStream 录按 FLV 拉流器（WHEP、RTSP、RTMP、HTTP-FLV、
// WS-FLV）喂播放器的方式交付的流：长度前缀包 + avcC 记录 extradata。原先按
// Annex B 处理在此报"视频包没有 NALU"；本测试钉住修复。
func TestRecorderWritesAVCCStream(t *testing.T) {
	dir := t.TempDir()
	r := NewRecorder(dir, "flv")
	sps, pps := spsOf(0x28), ppsOf()
	r.ParamsChanged(CodecParams{
		Video:         astiav.CodecIDH264,
		VideoExtra:    avcCOf(sps, pps),
		VideoTimeBase: astiav.NewRational(1, 1000), // FLV demuxer reports milliseconds
	})

	r.WriteVideo(vidPacket(avcc(sps, pps, idrOf(0xCC, 64)), 0))
	for i := 1; i <= 50; i++ {
		r.WriteVideo(vidPacket(avcc(pOf(0xDD, 64)), int64(i)*40))
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	files := listMP4s(t, dir)
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d: %v", len(files), files)
	}
	boxes := scanBoxes(t, files[0])
	for _, w := range []string{"ftyp", "moov", "moof", "mdat"} {
		if !boxes.has(w) {
			t.Errorf("file is missing the %v box; got %v", w, boxes.all())
		}
	}
}

// TestRecorderRotatesOnInBandParams records a GB-camera stream: the extradata
// (the avcC the FLV puller wrote once) never changes, and the camera's switch
// arrives only as fresh SPS/PPS inside the keyframe. The recorder must close
// the first file and open a second one declared with the new sets.
//
// TestRecorderRotatesOnInBandParams 录 GB 摄像机流：extradata（FLV 拉流器一次
// 写就的 avcC）从不变化，摄像机切换只以关键帧里的新 SPS/PPS 到达。录像器必须
// 关掉第一个文件，开一个用新参数集声明的第二个文件。
func TestRecorderRotatesOnInBandParams(t *testing.T) {
	dir := t.TempDir()
	r := NewRecorder(dir, "gbs")
	sps, pps := spsOf(0x28), ppsOf()
	newSPS := spsOf(0x29) // level 40 → 41: a different stream the sets describe
	r.ParamsChanged(CodecParams{
		Video:         astiav.CodecIDH264,
		VideoExtra:    avcCOf(sps, pps),
		VideoTimeBase: astiav.NewRational(1, 1000),
	})

	r.WriteVideo(vidPacket(avcc(sps, pps, idrOf(0x01, 64)), 0))
	for i := 1; i <= 20; i++ {
		r.WriteVideo(vidPacket(avcc(pOf(0x02, 64)), int64(i)*40))
	}
	// The camera switches: the keyframe carries the new sets in-band; the
	// extradata above stays as it was. Every keyframe repeats the same new
	// sets, so the rotation must happen once, not once per keyframe.
	// 摄像机切换：关键帧带新参数集；上面的 extradata 原地不动。每个关键帧
	// 重复同一套新参数，轮换应只发生一次，而不是每个关键帧一次。
	for k := 0; k < 3; k++ {
		r.WriteVideo(vidPacket(avcc(newSPS, pps, idrOf(0x03, 64)), int64(20+k*5)*40))
		for i := 1; i <= 10; i++ {
			r.WriteVideo(vidPacket(avcc(pOf(0x04, 64)), int64(20+k*5+i)*40))
		}
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	files := listMP4s(t, dir)
	if len(files) != 2 {
		t.Fatalf("expected 2 files after the in-band switch, got %d: %v", len(files), files)
	}
	// The first file was declared with the old sets, the second with the new:
	// each moov carries its own avcC, so each file holds the SPS it declared.
	// 第一个文件用旧参数集声明，第二个用新的：各 moov 各带 avcC，各持其
	// 声明的 SPS。
	if !bytes.Contains(fileBytes(t, files[0]), sps) {
		t.Errorf("first file does not declare the old SPS")
	}
	if !bytes.Contains(fileBytes(t, files[1]), newSPS) {
		t.Errorf("second file does not declare the new SPS")
	}
	if bytes.Contains(fileBytes(t, files[0]), newSPS) && !bytes.Equal(sps, newSPS) {
		t.Errorf("first file already carries the new SPS; rotated too late")
	}
	for _, f := range files {
		boxes := scanBoxes(t, f)
		for _, w := range []string{"ftyp", "moov", "moof"} {
			if !boxes.has(w) {
				t.Errorf("%s is missing %v; got %v", filepath.Base(f), w, boxes.all())
			}
		}
	}
}

// TestParseCodecConfigRecords exercises the two decoder-configuration parsers
// on crafted records: the avcC record FLV carries and the hvcC record its
// enhanced-FLV H.265 path uses.
//
// TestParseCodecConfigRecords 在手工构造的记录上验证两个解码器配置解析器：FLV
// 携带的 avcC 记录与增强 FLV H.265 路径用的 hvcC 记录。
func TestParseCodecConfigRecords(t *testing.T) {
	sps, pps := spsOf(0x28), ppsOf()
	gotSps, gotPps, ok := parseAvcC(avcCOf(sps, pps))
	if !ok {
		t.Fatal("avcC record did not parse")
	}
	if !bytes.Equal(gotSps, sps) || !bytes.Equal(gotPps, pps) {
		t.Errorf("avcC round-trip mismatch: sps %v/%v pps %v/%v", len(gotSps), len(sps), len(gotPps), len(pps))
	}
	if _, _, ok := parseAvcC([]byte{1, 2, 3, 4, 5}); ok {
		t.Errorf("truncated avcC accepted")
	}

	// An hvcC record: 23-byte header, then one array per parameter set, each
	// with a two-byte NALU length.
	vps, hSps, hPps := []byte{0x40, 1, 2, 3}, []byte{0x42, 1, 2}, []byte{0x44, 1}
	hvcC := make([]byte, 22)
	hvcC[0] = 1
	hvcC = append(hvcC, 3) // three arrays
	append := func(naluType byte, nalu []byte) {
		hvcC = append(hvcC, naluType)
		hvcC = binary.BigEndian.AppendUint16(hvcC, 1)
		hvcC = binary.BigEndian.AppendUint16(hvcC, uint16(len(nalu)))
		hvcC = append(hvcC, nalu...)
	}
	append(32, vps)
	append(33, hSps)
	append(34, hPps)
	gv, gs, gp, ok := parseHvcC(hvcC)
	if !ok {
		t.Fatal("hvcC record did not parse")
	}
	if !bytes.Equal(gv, vps) || !bytes.Equal(gs, hSps) || !bytes.Equal(gp, hPps) {
		t.Errorf("hvcC round-trip mismatch")
	}
	if _, _, _, ok := parseHvcC([]byte{1, 2, 3}); ok {
		t.Errorf("truncated hvcC accepted")
	}
}

// listMP4s lists the recorded files under dir.
func listMP4s(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && filepath.Ext(p) == ".mp4" {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	return out
}

// boxScan counts the top-level boxes of one file.
type boxScan struct {
	counts map[string]int
}

func (b boxScan) has(typ string) bool  { return b.counts[typ] > 0 }
func (b boxScan) count(typ string) int { return b.counts[typ] }
func (b boxScan) all() []string {
	var out []string
	for k, v := range b.counts {
		if v > 0 {
			out = append(out, k)
		}
	}
	return out
}

// scanBoxes walks a file's top-level boxes by their 4-byte type.
func scanBoxes(t *testing.T, path string) boxScan {
	t.Helper()
	data := fileBytes(t, path)
	b := boxScan{counts: map[string]int{}}
	for pos := 0; pos+8 <= len(data); {
		size := int(data[pos])<<24 | int(data[pos+1])<<16 | int(data[pos+2])<<8 | int(data[pos+3])
		typ := string(data[pos+4 : pos+8])
		if size < 8 || pos+size > len(data) {
			break
		}
		b.counts[typ]++
		pos += size
	}
	return b
}

func fileBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func TestRecorderCallsFileHook(t *testing.T) {
	dir := t.TempDir()
	r := NewRecorder(dir, "stream")
	var hooked []string
	r.SetFileHook(func(path string) { hooked = append(hooked, path) })
	extra := annexb(spsOf(0x28), ppsOf())
	r.ParamsChanged(CodecParams{
		Video:         astiav.CodecIDH264,
		VideoExtra:    extra,
		VideoTimeBase: astiav.NewRational(1, 90000),
	})
	r.WriteVideo(vidPacket(annexb(spsOf(0x28), ppsOf(), idrOf(0xCC, 32)), 0))
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if len(hooked) != 1 || filepath.Ext(hooked[0]) != ".mp4" {
		t.Fatalf("file hook paths = %v, want one .mp4", hooked)
	}
	if hooked[0] != r.LastFile() {
		t.Fatalf("hook path = %q, LastFile = %q", hooked[0], r.LastFile())
	}
}
