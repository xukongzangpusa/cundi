// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/xukongzangpusa/cundi/pkg/audio"
	"github.com/xukongzangpusa/cundi/pkg/capture"
	"github.com/xukongzangpusa/cundi/pkg/gbsip"
	"github.com/xukongzangpusa/cundi/pkg/player"
	"github.com/xukongzangpusa/cundi/pkg/pull"
)

// The reusable pkg packages answer in English; these tests pin that the GUI
// translates their sentinel errors back into both UI languages.
func TestMessageLocalizesPkgErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		zh   string
		en   string
	}{
		{
			name: "capture unreadable",
			err:  fmt.Errorf("%w: open failed", capture.ErrUnreadable),
			zh:   "抓包无法播放：",
			en:   "Cannot play capture: ",
		},
		{
			name: "capture no rtp",
			err: &capture.Error{
				Info: &capture.Info{Packets: 12, UDPPackets: 10, TCPPackets: 2},
				Err:  capture.ErrNoRTP,
				Why:  capture.ErrNoRTP.Error(),
			},
			zh: "抓包里没有 RTP 媒体流",
			en: "No RTP media in the capture",
		},
		{
			name: "capture not playable",
			err: &capture.Error{
				Info: &capture.Info{Problems: []capture.Problem{{
					Level: capture.LevelError, Code: capture.CodeNotPS,
					Args: []any{uint32(0x1234), uint8(108)},
				}}},
				Err: capture.ErrNotPlayable,
				Why: capture.ErrNotPlayable.Error(),
			},
			zh: "RTP 载荷不是可播放的 PS 或 H.264/H.265 码流",
			en: "RTP payload is not playable PS or H.264/H.265",
		},
		{
			name: "audio device open",
			err:  fmt.Errorf("%w: waveOutOpen code 5", audio.ErrDeviceOpen),
			zh:   "打开音频设备失败：",
			en:   "Failed to open the audio device: ",
		},
		{
			name: "audio closed",
			err:  audio.ErrClosed,
			zh:   "音频输出错误：",
			en:   "Audio output error: ",
		},
		{
			name: "gbsip invite timeout",
			err:  gbsip.ErrInviteTimeout,
			zh:   "GB28181 设备未响应 INVITE",
			en:   "GB28181 device did not answer INVITE",
		},
		{
			name: "gbsip bind",
			err:  fmt.Errorf("%w: cannot bind media port 9000", gbsip.ErrBind),
			zh:   "GB28181 会话失败：",
			en:   "GB28181 session failed: ",
		},
		{
			name: "pull unsupported",
			err:  fmt.Errorf("%w: cannot detect protocol", pull.ErrUnsupported),
			zh:   "暂不支持这个协议",
			en:   "Protocol not supported",
		},
		{
			name: "pull bad stream",
			err:  fmt.Errorf("%w (HTTP-FLV address returned \"<!d\")", pull.ErrBadStream),
			zh:   "服务端返回的不是可播放的流",
			en:   "Server did not return a playable stream",
		},
		{
			name: "pull status error",
			err:  &pull.StatusError{Code: 401, Status: "401 Unauthorized"},
			zh:   "服务端返回 401 Unauthorized",
			en:   "Server returned 401 Unauthorized",
		},
		{
			name: "player no media",
			err:  fmt.Errorf("%w: invalid data", player.ErrNoMedia),
			zh:   "流里没有可解码的视频或音频轨",
			en:   "Stream has no decodable video or audio track",
		},
		{
			name: "player no audio",
			err:  player.ErrNoAudio,
			zh:   "这个流没有音频轨",
			en:   "Stream has no audio track",
		},
		{
			name: "player not seekable",
			err:  fmt.Errorf("%w: seek denied", player.ErrNotSeekable),
			zh:   "这个流不能回绕",
			en:   "Stream cannot rewind",
		},
		{
			name: "player closed",
			err:  player.ErrClosed,
			zh:   "播放流已关闭",
			en:   "Playback stream closed",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setTestLang(t, langZh)
			if got := message(tc.err); !strings.Contains(got, tc.zh) {
				t.Errorf("zh message = %q, want substring %q", got, tc.zh)
			}
			setTestLang(t, langEn)
			if got := message(tc.err); !strings.Contains(got, tc.en) {
				t.Errorf("en message = %q, want substring %q", got, tc.en)
			}
		})
	}
	if got := message(nil); got != "" {
		t.Fatalf("message(nil) = %q, want empty", got)
	}
}
