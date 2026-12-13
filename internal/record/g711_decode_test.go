// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package record

import (
	"bytes"
	"os/exec"
	"testing"

	"github.com/asticode/go-astiav"

	"github.com/xukongzangpusa/cundi/internal/player"
)

// TestRecorderG711AudioDecodes records five seconds of G.711 A and makes
// ffprobe and ffmpeg read it back. Checking only for the FLAC sync bytes in
// the file let three encoder bugs through at once: a doubled sample size, no
// byte-order swap, and a sample number that wrapped into U+FFFD. Only a real
// decode catches all of them.
//
// TestRecorderG711AudioDecodes 录五秒 G.711 A，让 ffprobe 与 ffmpeg 真正读回。
// 只检查文件里有 FLAC 同步字节，曾同时放过三个编码 bug：样本尺寸翻倍、字节序
// 没交换、样本号溢出成 U+FFFD。只有实际解码才能把它们全挡住。
func TestRecorderG711AudioDecodes(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe unavailable")
	}
	dir := t.TempDir()
	r := NewRecorder(dir, "g711")
	// Audio-only: the synthetic H.264 NALUs used elsewhere in this package
	// are not decodable and would drown the audio check in decoder warnings.
	r.ParamsChanged(player.CodecParams{
		Audio:         astiav.CodecIDPcmAlaw,
		AudioTimeBase: astiav.NewRational(1, 8000),
		AudioChannels: 1,
		AudioRate:     8000,
	})
	for i := 0; i < 250; i++ {
		r.WriteAudio(audPacket(bytes.Repeat([]byte{byte(i)}, 160), int64(i)*160))
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	files := listMP4s(t, dir)
	if len(files) != 1 {
		t.Fatalf("files: %v", files)
	}
	cmd := exec.Command("ffprobe", "-v", "error", "-select_streams", "a:0", "-show_entries",
		"stream=codec_name,codec_type,duration,sample_rate,channels",
		"-of", "default=nw=1", files[0])
	out, err := cmd.CombinedOutput()
	t.Logf("ffprobe err=%v\n%s", err, out)
	if err != nil || !bytes.Contains(out, []byte("codec_name=flac")) ||
		!bytes.Contains(out, []byte("duration=5.000000")) {
		t.Errorf("audio stream not declared correctly")
	}
	// Decode the audio for real: a malformed FLAC frame (wrong sample count,
	// byte order, sample number or CRC) is only caught at decode time.
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	dec := exec.Command(ffmpeg, "-v", "error", "-i", files[0], "-map", "0:a:0", "-f", "null", "-")
	derr, err := dec.CombinedOutput()
	if err != nil || len(derr) > 0 {
		t.Errorf("audio did not decode: err=%v\n%s", err, derr)
	}
}
