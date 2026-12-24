// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"errors"
	"strings"

	"github.com/xukongzangpusa/cundi/pkg/audio"
	"github.com/xukongzangpusa/cundi/pkg/capture"
	"github.com/xukongzangpusa/cundi/pkg/gbsip"
	"github.com/xukongzangpusa/cundi/pkg/player"
	"github.com/xukongzangpusa/cundi/pkg/pull"
)

// message is the operator-facing sentence of a failure. The reusable pkg
// packages answer with English sentinel errors; this maps the ones an operator
// can actually hit back to localized UI wording so the interface stays Chinese
// or English according to the chosen language.
func message(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, errStreamEnded) {
		return T("msg.streamEnded")
	}
	var ce *capture.Error
	if errors.As(err, &ce) {
		if s := captureMessage(ce); s != "" {
			return s
		}
	}
	switch {
	case errors.Is(err, capture.ErrNotCapture),
		errors.Is(err, capture.ErrMalformed),
		errors.Is(err, capture.ErrUnreadable):
		return T("err.captureFailed") + strings.TrimPrefix(err.Error(), "capture: ")
	case errors.Is(err, audio.ErrLibraryMissing),
		errors.Is(err, audio.ErrDeviceOpen),
		errors.Is(err, audio.ErrDevicePrepare):
		return T("err.audioDeviceOpen") + strings.TrimPrefix(err.Error(), "audio: ")
	case errors.Is(err, audio.ErrClosed),
		errors.Is(err, audio.ErrCloseTimeout),
		errors.Is(err, audio.ErrWrite):
		return T("err.audioFailed") + strings.TrimPrefix(err.Error(), "audio: ")
	case errors.Is(err, gbsip.ErrInviteTimeout):
		return T("err.gbsipInviteTimeout")
	case errors.Is(err, gbsip.ErrBadConfig),
		errors.Is(err, gbsip.ErrBind),
		errors.Is(err, gbsip.ErrInvite),
		errors.Is(err, gbsip.ErrMedia):
		return T("err.gbsipFailed") + strings.TrimPrefix(err.Error(), "gbsip: ")
	case errors.Is(err, pull.ErrClosed):
		return T("err.pullClosed")
	case errors.Is(err, pull.ErrUnsupported):
		return T("err.pullUnsupported")
	case errors.Is(err, pull.ErrBadStream):
		return T("err.pullBadStream")
	case errors.Is(err, player.ErrNoMedia):
		return T("err.playerNoMedia")
	case errors.Is(err, player.ErrNoAudio):
		return T("err.playerNoAudio")
	case errors.Is(err, player.ErrNotSeekable):
		return T("err.playerNotSeekable")
	case errors.Is(err, player.ErrClosed):
		return T("err.playerClosed")
	}
	var se *pull.StatusError
	if errors.As(err, &se) {
		return S("err.pullStatus", se.Status)
	}
	return err.Error()
}

// captureMessage turns a capture failure into the same localized wording the
// event panel uses. The Info's error-level Problem codes are the single source
// of truth for both surfaces, so a toast and the event log agree.
func captureMessage(ce *capture.Error) string {
	fallback := T("err.captureFailed") + ce.Why
	if ce.Info == nil {
		return fallback
	}
	switch {
	case errors.Is(ce, capture.ErrTooLarge):
		if len(ce.Info.Problems) > 0 {
			p := ce.Info.Problems[0]
			return S(p.Code, p.Args...)
		}
	case errors.Is(ce, capture.ErrNoRTP):
		return S("capture.noRtp", ce.Info.Packets, ce.Info.UDPPackets, ce.Info.TCPPackets)
	case errors.Is(ce, capture.ErrNotPlayable):
		for _, p := range ce.Info.Problems {
			if p.Level == capture.LevelError {
				return S(p.Code, p.Args...)
			}
		}
		return T("capture.notPlayable")
	}
	return fallback
}
