// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package capture

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// A GB28181 capture usually holds the SIP signalling beside the media: the
// INVITE carries the SDP that names the media port, transport, payload type and
// SSRC. Parsing those messages lets the event panel say what was negotiated and
// whether the RTP packets in the capture agree with it, instead of leaving the
// operator to open Wireshark for the call flow.

// SIPEvent is one SIP message found in the capture. When its body is SDP, SDP
// carries the stream description that was negotiated.
type SIPEvent struct {
	Index      int
	TimeMS     int64 // relative to the capture's first timestamp
	HasTime    bool
	Src, Dst   string
	SrcPort    int
	DstPort    int
	IsRequest  bool
	Method     string
	RequestURI string
	StatusCode int
	StatusText string

	CallID, CSeq, From, To, UserAgent, Subject, ContentType string
	SDP                                                     *SDPInfo
}

// SDPInfo is the part of an SDP body that describes a GB28181 media stream.
type SDPInfo struct {
	Owner, SessionName, URI, Connection, SSRC string
	Media                                     []SDPMedia
}

// SDPMedia is one m= section and the attributes attached to it.
type SDPMedia struct {
	Type, Proto string
	Port        int
	Formats     []string
	Rtpmap      map[string]string // "96" -> "PS/90000"
	Fmtp        map[string]string
	Control     string
	Setup       string
	ConnMode    string // a=connection:new
	Connection  string // media-level c=
	Mode        string // recvonly/sendonly/sendrecv
	SSRC        string // y=
}

// sipMethods are the request names that can open a SIP message.
var sipMethods = []string{
	"INVITE", "ACK", "BYE", "CANCEL", "REGISTER", "OPTIONS", "INFO",
	"MESSAGE", "NOTIFY", "SUBSCRIBE", "PRACK", "UPDATE", "REFER",
}

// isSIP reports whether a UDP payload opens like a SIP request or response.
func isSIP(p []byte) bool {
	if len(p) < 8 {
		return false
	}
	line := p
	if i := bytes.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	line = bytes.TrimRight(line, "\r")
	if bytes.HasPrefix(line, []byte("SIP/2.0 ")) {
		return true
	}
	for _, m := range sipMethods {
		if bytes.HasPrefix(line, []byte(m+" ")) && bytes.Contains(line, []byte("SIP/2.0")) {
			return true
		}
	}
	return false
}

// parseSIP reads one SIP message and, when its body is SDP, the media it
// describes. A payload that does not start with a SIP start line answers nil.
func parseSIP(p []byte, timeMS int64, src, dst string, srcPort, dstPort int) *SIPEvent {
	headerBytes, body := splitSIPBody(p)
	text := strings.ReplaceAll(string(headerBytes), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) == "" {
		return nil
	}

	ev := &SIPEvent{
		TimeMS:  timeMS,
		Src:     src,
		Dst:     dst,
		SrcPort: srcPort,
		DstPort: dstPort,
	}

	startLine := strings.TrimSpace(lines[0])
	if strings.HasPrefix(startLine, "SIP/2.0 ") {
		ev.IsRequest = false
		rest := strings.TrimSpace(strings.TrimPrefix(startLine, "SIP/2.0 "))
		if sp := strings.IndexByte(rest, ' '); sp >= 0 {
			ev.StatusCode, _ = strconv.Atoi(rest[:sp])
			ev.StatusText = strings.TrimSpace(rest[sp+1:])
		} else {
			ev.StatusCode, _ = strconv.Atoi(rest)
		}
	} else {
		ev.IsRequest = true
		if sp := strings.IndexByte(startLine, ' '); sp >= 0 {
			ev.Method = startLine[:sp]
			ev.RequestURI = strings.TrimSpace(startLine[sp+1:])
		} else {
			ev.Method = startLine
		}
	}

	// Header fields, with continuation lines (leading space/tab) folded back
	// onto the field they belong to.
	headers := map[string]string{}
	lastKey := ""
	for _, ln := range lines[1:] {
		ln = strings.TrimRight(ln, "\r")
		if ln == "" {
			continue
		}
		if (ln[0] == ' ' || ln[0] == '\t') && lastKey != "" {
			headers[lastKey] += " " + strings.TrimSpace(ln)
			continue
		}
		colon := strings.IndexByte(ln, ':')
		if colon <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(ln[:colon]))
		val := strings.TrimSpace(ln[colon+1:])
		headers[key] = val
		lastKey = key
	}

	ev.CallID = headers["call-id"]
	ev.CSeq = headers["cseq"]
	ev.From = headers["from"]
	ev.To = headers["to"]
	ev.UserAgent = headers["user-agent"]
	ev.Subject = headers["subject"]
	ev.ContentType = headers["content-type"]

	if len(body) > 0 {
		ct := strings.ToLower(ev.ContentType)
		if strings.Contains(ct, "sdp") || bytes.Contains(body, []byte("v=0")) {
			ev.SDP = parseSDP(body)
		}
	}
	return ev
}

// splitSIPBody splits a SIP message at the blank line between headers and body.
func splitSIPBody(p []byte) (header, body []byte) {
	if i := bytes.Index(p, []byte("\r\n\r\n")); i >= 0 {
		return p[:i], bytes.TrimSpace(p[i+4:])
	}
	if i := bytes.Index(p, []byte("\n\n")); i >= 0 {
		return p[:i], bytes.TrimSpace(p[i+2:])
	}
	return p, nil
}

// parseSDP reads an SDP body, keeping the media descriptions and the attributes
// that matter for a GB28181 stream.
func parseSDP(body []byte) *SDPInfo {
	sdp := &SDPInfo{}
	text := strings.ReplaceAll(string(body), "\r\n", "\n")
	var cur *SDPMedia

	for _, raw := range strings.Split(text, "\n") {
		ln := strings.TrimSpace(raw)
		if len(ln) < 2 || ln[1] != '=' {
			continue
		}
		key := ln[0]
		val := ln[2:]
		switch key {
		case 'o':
			sdp.Owner = val
		case 's':
			sdp.SessionName = val
		case 'u':
			sdp.URI = val
		case 'c':
			addr := sdpConnAddr(val)
			if cur == nil {
				sdp.Connection = addr
			} else {
				cur.Connection = addr
			}
		case 'y':
			sdp.SSRC = val
			if cur != nil {
				cur.SSRC = val
			}
		case 'm':
			sdp.Media = append(sdp.Media, parseSDPMedia(val))
			cur = &sdp.Media[len(sdp.Media)-1]
		case 'a':
			if cur != nil {
				parseSDPAttr(cur, val)
			}
		}
	}
	// A media section without its own c= uses the session-level address.
	for i := range sdp.Media {
		if sdp.Media[i].Connection == "" {
			sdp.Media[i].Connection = sdp.Connection
		}
	}
	return sdp
}

func parseSDPMedia(val string) SDPMedia {
	m := SDPMedia{Rtpmap: map[string]string{}, Fmtp: map[string]string{}}
	fields := strings.Fields(val)
	if len(fields) == 0 {
		return m
	}
	m.Type = fields[0]
	if len(fields) >= 2 {
		portStr := fields[1]
		if slash := strings.IndexByte(portStr, '/'); slash >= 0 {
			portStr = portStr[:slash]
		}
		m.Port, _ = strconv.Atoi(portStr)
	}
	if len(fields) >= 3 {
		m.Proto = fields[2]
	}
	if len(fields) > 3 {
		m.Formats = fields[3:]
	}
	return m
}

func parseSDPAttr(m *SDPMedia, val string) {
	switch {
	case strings.HasPrefix(val, "rtpmap:"):
		rest := strings.TrimSpace(strings.TrimPrefix(val, "rtpmap:"))
		if sp := strings.IndexByte(rest, ' '); sp > 0 {
			m.Rtpmap[rest[:sp]] = strings.TrimSpace(rest[sp+1:])
		}
	case strings.HasPrefix(val, "fmtp:"):
		rest := strings.TrimSpace(strings.TrimPrefix(val, "fmtp:"))
		if sp := strings.IndexByte(rest, ' '); sp > 0 {
			m.Fmtp[rest[:sp]] = strings.TrimSpace(rest[sp+1:])
		}
	case strings.HasPrefix(val, "control:"):
		m.Control = strings.TrimSpace(strings.TrimPrefix(val, "control:"))
	case strings.HasPrefix(val, "setup:"):
		m.Setup = strings.TrimSpace(strings.TrimPrefix(val, "setup:"))
	case strings.HasPrefix(val, "connection:"):
		m.ConnMode = strings.TrimSpace(strings.TrimPrefix(val, "connection:"))
	case val == "recvonly" || val == "sendonly" || val == "sendrecv":
		m.Mode = val
	}
}

// sdpConnAddr takes the address out of "IN IP4 192.168.1.127".
func sdpConnAddr(val string) string {
	fields := strings.Fields(val)
	if len(fields) == 0 {
		return ""
	}
	return fields[len(fields)-1]
}

// PayloadDesc renders the payload types and their encoding, e.g.
// "96=PS/90000".
func (m SDPMedia) PayloadDesc() string {
	if len(m.Formats) == 0 {
		return ""
	}
	parts := make([]string, 0, len(m.Formats))
	for _, f := range m.Formats {
		if rm, ok := m.Rtpmap[f]; ok {
			parts = append(parts, fmt.Sprintf("%s=%s", f, rm))
		} else {
			parts = append(parts, f)
		}
	}
	return strings.Join(parts, ", ")
}

// parseSDPSSRC reads the y= SSRC field. GB28181 writes it in decimal, which can
// look like hex (e.g. 0425000018), so decimal is tried first and a 0x prefix or
// pure hex fallback comes second.
func parseSDPSSRC(s string) (uint32, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if v, err := strconv.ParseUint(s, 10, 32); err == nil {
		return uint32(v), true
	}
	h := strings.TrimPrefix(strings.ToLower(s), "0x")
	if v, err := strconv.ParseUint(h, 16, 32); err == nil {
		return uint32(v), true
	}
	return 0, false
}

// correlateSDP compares what SIP/SDP negotiated with the RTP packets the
// capture actually holds: an SSRC the stream does not use points at a relay
// rewriting it, and a negotiated media stream with no RTP packets explains why
// a capture that has a full INVITE/200/ACK still cannot play.
func correlateSDP(info *Info, probs *[]Problem) {
	if info == nil || len(info.SIPEvents) == 0 {
		return
	}
	var medias []SDPMedia
	var sessionSSRC string
	seen := map[string]bool{}
	for _, ev := range info.SIPEvents {
		if ev.SDP == nil {
			continue
		}
		if ev.SDP.SSRC != "" && sessionSSRC == "" {
			sessionSSRC = ev.SDP.SSRC
		}
		for _, m := range ev.SDP.Media {
			if !strings.Contains(strings.ToUpper(m.Proto), "RTP") {
				continue
			}
			key := fmt.Sprintf("%s|%s|%d|%s|%s", m.Type, m.Proto, m.Port, m.SSRC, m.Setup)
			if seen[key] {
				continue
			}
			seen[key] = true
			medias = append(medias, m)
		}
	}
	if len(medias) == 0 {
		return
	}
	if info.RTPPackets == 0 {
		m := medias[0]
		setup := m.Setup
		if setup == "" {
			setup = "-"
		}
		*probs = append(*probs, Problem{
			Level: LevelWarn, Code: CodeSIPNoMedia, Args: []any{m.Proto, m.Port, setup},
		})
		return
	}
	actual := uint32(0)
	for _, st := range info.Streams {
		if st.Primary {
			actual = st.SSRC
			break
		}
	}
	if actual == 0 && len(info.Streams) > 0 {
		actual = info.Streams[0].SSRC
	}
	for _, m := range medias {
		sdpSSRC := m.SSRC
		if sdpSSRC == "" {
			sdpSSRC = sessionSSRC
		}
		v, ok := parseSDPSSRC(sdpSSRC)
		if !ok || v == 0 {
			continue
		}
		found := false
		for _, st := range info.Streams {
			if st.SSRC == v {
				found = true
				break
			}
		}
		if !found && actual != 0 {
			*probs = append(*probs, Problem{
				Level: LevelWarn, Code: CodeSDPSSRCMismatch, Args: []any{v, actual},
			})
			break
		}
	}
}
