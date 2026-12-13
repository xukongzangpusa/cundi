package record

import (
	"bytes"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/asticode/go-astiav"

	"github.com/xukongzangpusa/cundi/internal/player"
)

// probe runs ffprobe with stderr separated: a synthetic stream makes the
// decoder chatter (the NALUs are filler), and that chatter must not end up in
// the output the assertions read.
//
// probe 运行 ffprobe 并分离 stderr：合成流让解码器喋喋不休（NALU 是填充），
// 这些噪声不能进入断言读到的输出。
func probe(t *testing.T, ffprobe, file string, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	cmd := exec.Command(ffprobe, append([]string{"-v", "error"}, args...)...)
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("ffprobe %v failed: %v\n%s", args, err, out.String())
	}
	return strings.TrimSpace(out.String())
}

// TestRecorderFileProbesWell is the end-to-end check on the container against
// the real-world shape the GB camera's stream had: FLV milliseconds, a deep
// starting timestamp (the recording began 279 s into the stream), a variable
// frame rate, and P-frames before the first keyframe. The probe must report
// both tracks, a file that starts at zero, a duration near the media written,
// and a first packet that is a keyframe — the four symptoms the broken
// recording showed (a 279 s dead opening, a garbage first frame, a wrong
// speed, and no keyframe flag).
//
// TestRecorderFileProbesWell 按用户 GB 摄像机流的真实形态做封装端到端检查：FLV
// 毫秒时基、很深的起始时间戳（录像始于流开播 279 秒后）、可变帧率、首个关键帧
// 之前有 P 帧。探测必须报出双轨、文件从 0 开始、时长接近写入的媒体量、首包是
// 关键帧——正是坏录像显示的四个症状。
func TestRecorderFileProbesWell(t *testing.T) {
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe is not installed")
	}
	dir := t.TempDir()
	r := NewRecorder(dir, "probe")
	sps, pps := spsOf(0x28), ppsOf()
	r.ParamsChanged(player.CodecParams{
		Video:         astiav.CodecIDH264,
		VideoExtra:    avcCOf(sps, pps),
		VideoTimeBase: astiav.NewRational(1, 1000), // FLV milliseconds
		Audio:         astiav.CodecIDAac,
		AudioExtra:    []byte{0x12, 0x34},
		AudioTimeBase: astiav.NewRational(1, 1000),
		AudioChannels: 2,
		AudioRate:     44100,
	})

	// The stream the GB camera sends: the recording joins 279 s in, P-frames
	// arrive before the first keyframe, and the frame gaps are not constant
	// (30/25/45 ms — a camera that varies its rate).
	// GB 摄像机的流：录像在 279 秒中途加入，首个关键帧之前有 P 帧，帧间隔不
	// 恒定（30/25/45 毫秒——变速摄像机）。
	const start = 279_512
	pf := []int64{30, 25, 45}
	ts := int64(start)
	for i := 0; i < 12; i++ { // P-frames before any keyframe: dropped.
		r.WriteVideo(vidPacket(avcc(pOf(0x11, 64)), ts))
		ts += pf[i%3]
	}
	r.WriteVideo(vidPacket(avcc(sps, pps, idrOf(0xCC, 64)), ts))
	ts += pf[0]
	for i := 0; i < 96; i++ { // a little over four seconds.
		r.WriteVideo(vidPacket(avcc(pOf(0xDD, 64)), ts))
		ts += pf[(i+1)%3]
	}
	// Audio: 1024-sample AAC frames at 44.1 kHz ≈ 23.2 ms, offset from the
	// video so the two anchors differ, as real demuxers report them.
	for i := 0; i < 180; i++ {
		r.WriteAudio(audPacket([]byte{0x01, 0x02, 0x03, 0x04}, int64(start)+int64(i)*23))
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	files := listMP4s(t, dir)
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d: %v", len(files), files)
	}

	tracks := probe(t, ffprobe, files[0], "-show_entries", "stream=codec_name", "-of", "csv=p=0", files[0])
	if !strings.Contains(tracks, "h264") {
		t.Errorf("no h264 track in probe output:\n%s", tracks)
	}
	if !strings.Contains(tracks, "aac") {
		t.Errorf("no aac track in probe output:\n%s", tracks)
	}

	// The file must start at zero, not at the stream position the recording
	// joined: a player would otherwise show minutes of nothing first.
	// 文件必须从 0 开始，而不是录像加入时的流位置：否则播放器先放几分钟空白。
	st := probe(t, ffprobe, files[0], "-select_streams", "v:0",
		"-show_entries", "stream=start_time", "-of", "csv=p=0", files[0])
	if st != "0.000000" && st != "0" && st != "N/A" {
		t.Errorf("video track starts at %s, want 0", st)
	}

	// The duration must match the media written (~4 s), not the timestamp
	// difference between the joined stream's positions.
	// 时长必须匹配写入的媒体量（约 4 秒），不是加入时流位置的差。
	dur := probe(t, ffprobe, files[0], "-show_entries", "format=duration", "-of", "csv=p=0", files[0])
	seconds, err := strconv.ParseFloat(dur, 64)
	if err != nil {
		t.Fatalf("parse duration %q: %v", dur, err)
	}
	if seconds < 3.8 || seconds > 4.3 {
		t.Errorf("duration %.3f s, want ~4.0 s of recorded media", seconds)
	}

	// The first video packet must be the keyframe: a file that opens on a
	// P-frame decodes garbage until the next keyframe arrives.
	// 首个视频包必须是关键帧：文件以 P 帧开场会一直花屏到下一个关键帧。
	first := probe(t, ffprobe, files[0], "-select_streams", "v:0",
		"-read_intervals", "%+#1", "-show_packets", "-show_entries", "packet=flags", "-of", "csv=p=0", files[0])
	if !strings.Contains(first, "K") {
		t.Errorf("first video packet is not a keyframe: %q", first)
	}

	if _, err := os.Stat(files[0]); err != nil {
		t.Fatalf("stat: %v", err)
	}
}
