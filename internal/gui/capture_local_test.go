// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"os"
	"path/filepath"
	"testing"
)

// A capture the media server wrote without an extension must still count as a
// playable local file: otherwise the wall treats it as a network address or hands
// its raw bytes to FFmpeg, and it neither plays nor reports findings. Content,
// not the file name, is what decides.
func TestExtensionlessCaptureCountsAsPlayableLocal(t *testing.T) {
	dir := t.TempDir()
	// A minimal pcap global header, no frames: enough for the content sniff.
	pcap := make([]byte, 24)
	copy(pcap[0:4], []byte{0xD4, 0xC3, 0xB2, 0xA1})
	pcap[4] = 2
	noext := filepath.Join(dir, "rtp_dump-1215")
	if err := os.WriteFile(noext, pcap, 0o600); err != nil {
		t.Fatal(err)
	}
	if !isVideoFile(noext) {
		t.Error("isVideoFile(extensionless capture) = false, want true")
	}
	if !isCaptureAddress(noext) {
		t.Error("isCaptureAddress(extensionless capture) = false, want true")
	}

	txt := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(txt, []byte("plain text, not a capture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if isVideoFile(txt) {
		t.Error("isVideoFile(text) = true, want false")
	}
}
