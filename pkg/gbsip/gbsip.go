// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

// Package gbsip runs a GB28181 live session from the player's own network stack:
// it sends the INVITE over UDP, answers the device's 200 OK with an ACK, receives
// RTP on the port the operator chose, and hands the PS payloads to FFmpeg as one
// continuous MPEG-PS byte stream.
//
// Only the live (real-time) INVITE is implemented. The media socket is bound
// before the INVITE so its port is what the SDP offers; port 0 asks the OS for a
// free one. A TCP transport is the passive mode of GB/T 28181: the player listens
// and the device connects after the ACK.
package gbsip

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Media transports a device may be asked to send with.
const (
	TransportUDP = "udp"
	TransportTCP = "tcp"
)

var (
	// ErrBadConfig marks an invalid GB28181 address or session configuration.
	ErrBadConfig = errors.New("gbsip: invalid configuration")
	// ErrBind marks a failure to bind the local SIP or media socket.
	ErrBind = errors.New("gbsip: cannot bind local socket")
	// ErrInvite marks a failure to negotiate the INVITE with the device.
	ErrInvite = errors.New("gbsip: INVITE failed")
	// ErrMedia marks a failure on the received media path.
	ErrMedia = errors.New("gbsip: media receive failed")
	// ErrClosed is what Read answers once the session was closed.
	ErrClosed = errors.New("gbsip: session closed")
	// ErrInviteTimeout is a device that never answered the INVITE.
	ErrInviteTimeout = errors.New("gbsip: device did not answer INVITE")
)

// psPackStart is the MPEG-PS pack header a stream begins with. Payload bytes
// before the first one belong to a pack the device already started sending.
var psPackStart = []byte{0x00, 0x00, 0x01, 0xBA}

// Config is one live pull: who to invite, and where to receive.
type Config struct {
	DeviceIP   string
	DevicePort int
	DeviceID   string
	ChannelID  string
	// Transport is TransportUDP or TransportTCP.
	Transport string
	// RecvIP is the local address the SDP offers and both sockets bind to.
	RecvIP string
	// RecvPort is the media port; 0 lets the OS pick a free one.
	RecvPort int
}

// Normalize fills the defaults the dialog leaves optional.
func (c *Config) Normalize() {
	c.DeviceIP = strings.TrimSpace(c.DeviceIP)
	c.DeviceID = strings.TrimSpace(c.DeviceID)
	c.ChannelID = strings.TrimSpace(c.ChannelID)
	c.RecvIP = strings.TrimSpace(c.RecvIP)
	c.Transport = strings.ToLower(strings.TrimSpace(c.Transport))
	if c.DevicePort == 0 {
		c.DevicePort = 5060
	}
	if c.Transport == "" {
		c.Transport = TransportUDP
	}
}

// Validate rejects what cannot become a session.
func (c Config) Validate() error {
	ip := net.ParseIP(c.DeviceIP)
	if ip == nil || ip.To4() == nil {
		return fmt.Errorf("%w: device IP is not IPv4: %q", ErrBadConfig, c.DeviceIP)
	}
	if c.DevicePort < 1 || c.DevicePort > 65535 {
		return fmt.Errorf("%w: device port out of range: %d", ErrBadConfig, c.DevicePort)
	}
	if c.DeviceID == "" || c.ChannelID == "" {
		return fmt.Errorf("%w: device ID and channel ID must not be empty", ErrBadConfig)
	}
	recv := net.ParseIP(c.RecvIP)
	if recv == nil || recv.To4() == nil {
		return fmt.Errorf("%w: receive IP is not IPv4: %q", ErrBadConfig, c.RecvIP)
	}
	// A device reached through the loopback interface can only send back to it;
	// announcing a LAN address would invite the stream to somewhere it cannot go.
	if ip.IsLoopback() && !recv.IsLoopback() {
		return fmt.Errorf("%w: loopback device requires receive IP 127.0.0.1", ErrBadConfig)
	}
	if c.RecvPort < 0 || c.RecvPort > 65535 {
		return fmt.Errorf("%w: receive port out of range: %d", ErrBadConfig, c.RecvPort)
	}
	if c.Transport != TransportUDP && c.Transport != TransportTCP {
		return fmt.Errorf("%w: transport must be udp or tcp: %q", ErrBadConfig, c.Transport)
	}
	return nil
}

// URL is the address form a cell keeps and a library row can store:
// gb28181://<device>:<port>?device=…&channel=…&transport=udp&recvip=…&recvport=…
func (c Config) URL() string {
	c.Normalize()
	u := url.URL{
		Scheme: "gb28181",
		Host:   net.JoinHostPort(c.DeviceIP, strconv.Itoa(c.DevicePort)),
	}
	q := url.Values{}
	q.Set("device", c.DeviceID)
	q.Set("channel", c.ChannelID)
	q.Set("transport", c.Transport)
	q.Set("recvip", c.RecvIP)
	q.Set("recvport", strconv.Itoa(c.RecvPort))
	u.RawQuery = q.Encode()
	return u.String()
}

// ParseURL reads the address form back into a Config.
func ParseURL(raw string) (Config, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return Config{}, fmt.Errorf("%w: cannot parse address: %v", ErrBadConfig, err)
	}
	if !strings.EqualFold(u.Scheme, "gb28181") {
		return Config{}, fmt.Errorf("%w: not a GB28181 address: %s", ErrBadConfig, raw)
	}
	host := u.Hostname()
	port := 0
	if p := u.Port(); p != "" {
		port, err = strconv.Atoi(p)
		if err != nil {
			return Config{}, fmt.Errorf("%w: invalid device port: %q", ErrBadConfig, p)
		}
	}
	q := u.Query()
	recvPort := 0
	if p := q.Get("recvport"); p != "" {
		recvPort, err = strconv.Atoi(p)
		if err != nil {
			return Config{}, fmt.Errorf("%w: invalid receive port: %q", ErrBadConfig, p)
		}
	}
	cfg := Config{
		DeviceIP:   host,
		DevicePort: port,
		DeviceID:   q.Get("device"),
		ChannelID:  q.Get("channel"),
		Transport:  q.Get("transport"),
		RecvIP:     q.Get("recvip"),
		RecvPort:   recvPort,
	}
	cfg.Normalize()
	return cfg, cfg.Validate()
}

// LocalIPv4s lists the unicast IPv4 addresses a device could send to.
func LocalIPv4s() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []string
	seen := make(map[string]bool)
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			s := ip.String()
			if seen[s] {
				continue
			}
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// DefaultLocalIP answers the local address the OS would use to reach the device,
// which is the one the device can answer on in almost every network.
func DefaultLocalIP(deviceHost string) string {
	deviceHost = strings.TrimSpace(deviceHost)
	if deviceHost == "" {
		return ""
	}
	c, err := net.Dial("udp4", net.JoinHostPort(deviceHost, "5060"))
	if err != nil {
		return ""
	}
	defer c.Close()
	if ua, ok := c.LocalAddr().(*net.UDPAddr); ok {
		return ua.IP.String()
	}
	return ""
}

// Session is one live GB28181 pull.
type Session struct {
	cfg Config
	sip *net.UDPConn

	peer     *net.UDPAddr
	callID   string
	fromTag  string
	toHeader string
	ssrc     string
	cseq     int

	mediaPort int
	// media is the receive socket (UDP conn or TCP listener) the pump owns;
	// Close closes it too, so a stopped session releases the port at once
	// instead of holding it until the pump's read deadline expires.
	media io.Closer
	pr    *io.PipeReader
	pw    *io.PipeWriter

	once   sync.Once
	mu     sync.Mutex
	closed bool
}

// Open binds the receive ports, walks the INVITE dialogue and starts receiving.
// timeout bounds how long the device may take to answer; the session lives until
// Close.
func Open(ctx context.Context, cfg Config, timeout time.Duration) (*Session, error) {
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	recv := net.ParseIP(cfg.RecvIP)
	if recv == nil || recv.To4() == nil {
		return nil, fmt.Errorf("%w: invalid receive IP: %q", ErrBadConfig, cfg.RecvIP)
	}
	recv = recv.To4()

	sip, err := net.ListenUDP("udp4", &net.UDPAddr{IP: recv})
	if err != nil {
		return nil, fmt.Errorf("%w: cannot bind local SIP port (is receive IP %s local?): %v", ErrBind, cfg.RecvIP, err)
	}

	s := &Session{
		cfg:     cfg,
		sip:     sip,
		callID:  randomHex(12) + "@" + cfg.RecvIP,
		fromTag: randomHex(6),
		ssrc:    randomSSRC(),
		cseq:    1,
	}

	var (
		udpMedia *net.UDPConn
		tcpMedia *net.TCPListener
	)
	if cfg.Transport == TransportTCP {
		tcpMedia, err = net.ListenTCP("tcp4", &net.TCPAddr{IP: recv, Port: cfg.RecvPort})
		if err != nil {
			_ = sip.Close()
			return nil, fmt.Errorf("%w: cannot listen on media port %d: %v", ErrBind, cfg.RecvPort, err)
		}
		s.mediaPort = tcpMedia.Addr().(*net.TCPAddr).Port
	} else {
		udpMedia, err = net.ListenUDP("udp4", &net.UDPAddr{IP: recv, Port: cfg.RecvPort})
		if err != nil {
			_ = sip.Close()
			return nil, fmt.Errorf("%w: cannot bind media port %d: %v", ErrBind, cfg.RecvPort, err)
		}
		// A burst larger than the default receive buffer is dropped by the kernel
		// before any Go code sees it, and no reordering can repair a packet it
		// never received.
		_ = udpMedia.SetReadBuffer(4 << 20)
		s.mediaPort = udpMedia.LocalAddr().(*net.UDPAddr).Port
	}

	if err := s.invite(ctx, timeout); err != nil {
		_ = sip.Close()
		if udpMedia != nil {
			_ = udpMedia.Close()
		}
		if tcpMedia != nil {
			_ = tcpMedia.Close()
		}
		return nil, err
	}
	s.ack()

	pr, pw := io.Pipe()
	s.pr, s.pw = pr, pw
	if udpMedia != nil {
		s.media = udpMedia
		go s.pumpUDP(udpMedia)
	} else {
		s.media = tcpMedia
		go s.pumpTCP(tcpMedia, timeout)
	}
	go s.watchSIP()
	return s, nil
}

// Read hands the received PS bytes to FFmpeg.
func (s *Session) Read(p []byte) (int, error) { return s.pr.Read(p) }

// Format is the FFmpeg demuxer for the bytes Read yields.
func (s *Session) Format() string { return "mpeg" }

// MediaPort is the port the device was told to send to, after port 0 resolved.
func (s *Session) MediaPort() int { return s.mediaPort }

// Close ends the dialogue with a BYE and releases both sockets. It is safe to
// call twice and from inside a read callback.
func (s *Session) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()

	s.bye()
	if s.sip != nil {
		_ = s.sip.Close()
	}
	s.closeMedia()
	_ = s.pr.CloseWithError(ErrClosed)
	return nil
}

// closeMedia closes the receive socket so its pump unblocks and the port is
// free for a reconnect. Closing an already closed socket is harmless.
func (s *Session) closeMedia() {
	if s.media != nil {
		_ = s.media.Close()
	}
}

func (s *Session) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// finish closes the byte stream exactly once with why, so a broken media path
// reads as EOF/error to FFmpeg and the wall reconnects.
func (s *Session) finish(why error) {
	s.once.Do(func() {
		if why == nil {
			why = io.EOF
		}
		_ = s.pw.CloseWithError(why)
	})
}

// invite sends the INVITE and waits for the dialogue's answer, retransmitting on
// the SIP timer schedule until the timeout. A 1xx keeps the transaction alive; a
// 2xx ends it; anything above is the device's refusal.
func (s *Session) invite(ctx context.Context, timeout time.Duration) error {
	req := s.buildInvite()
	dst := &net.UDPAddr{IP: net.ParseIP(s.cfg.DeviceIP), Port: s.cfg.DevicePort}
	deadline := time.Now().Add(timeout)
	interval := 500 * time.Millisecond
	buf := make([]byte, 65536)

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := s.sip.WriteToUDP(req, dst); err != nil {
			return fmt.Errorf("%w: cannot send INVITE: %v", ErrInvite, err)
		}
		waitUntil := time.Now().Add(interval)
		if waitUntil.After(deadline) {
			waitUntil = deadline
		}
		for {
			_ = s.sip.SetReadDeadline(waitUntil)
			n, from, err := s.sip.ReadFromUDP(buf)
			if err != nil {
				var ne net.Error
				if errors.As(err, &ne) && ne.Timeout() {
					break
				}
				return fmt.Errorf("%w: cannot wait for INVITE response: %v", ErrInvite, err)
			}
			code, reason, to := parseResponse(buf[:n])
			switch {
			case code == 0:
				// Not a SIP response: a stray datagram on the port.
				continue
			case code < 200:
				continue
			case code < 300:
				s.peer = from
				s.toHeader = to
				return nil
			default:
				return fmt.Errorf("%w: device rejected INVITE: %d %s", ErrInvite, code, reason)
			}
		}
		if time.Now().After(deadline) {
			return ErrInviteTimeout
		}
		if interval < 4*time.Second {
			interval *= 2
		}
	}
}

// ack answers the 200 OK, which is what makes the device actually start sending.
func (s *Session) ack() {
	if s.toHeader == "" || s.peer == nil {
		return
	}
	msg := s.dialogRequest("ACK", s.cseq, nil)
	_, _ = s.sip.WriteToUDP(msg, s.peer)
}

// bye ends the dialogue; the device stops sending on its own after it.
func (s *Session) bye() {
	if s.toHeader == "" || s.peer == nil {
		return
	}
	msg := s.dialogRequest("BYE", s.cseq+1, nil)
	_, _ = s.sip.WriteToUDP(msg, s.peer)
}

// dialogRequest builds an in-dialog ACK/BYE sharing the INVITE's Call-ID, From
// and To, which is what the device matches it by.
func (s *Session) dialogRequest(method string, cseq int, extra map[string]string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s sip:%s@%s SIP/2.0\r\n", method, s.cfg.ChannelID, s.domain())
	fmt.Fprintf(&b, "Via: SIP/2.0/UDP %s:%d;rport;branch=z9hG4bK%s\r\n", s.cfg.RecvIP, s.sipPort(), randomHex(8))
	fmt.Fprintf(&b, "From: <sip:%s@%s>;tag=%s\r\n", s.platformID(), s.domain(), s.fromTag)
	fmt.Fprintf(&b, "To: %s\r\n", s.toHeader)
	fmt.Fprintf(&b, "Call-ID: %s\r\n", s.callID)
	fmt.Fprintf(&b, "CSeq: %d %s\r\n", cseq, method)
	b.WriteString("Max-Forwards: 70\r\n")
	b.WriteString("User-Agent: Cundi Player GB28181\r\n")
	for k, v := range extra {
		fmt.Fprintf(&b, "%s: %s\r\n", k, v)
	}
	b.WriteString("Content-Length: 0\r\n\r\n")
	return []byte(b.String())
}

// buildInvite is the live Play request: an SDP that offers the bound port and
// the PS payload, with the SSRC the device must send with.
func (s *Session) buildInvite() []byte {
	sdp := s.sdp()
	var b strings.Builder
	fmt.Fprintf(&b, "INVITE sip:%s@%s SIP/2.0\r\n", s.cfg.ChannelID, s.domain())
	fmt.Fprintf(&b, "Via: SIP/2.0/UDP %s:%d;rport;branch=z9hG4bK%s\r\n", s.cfg.RecvIP, s.sipPort(), randomHex(8))
	fmt.Fprintf(&b, "From: <sip:%s@%s>;tag=%s\r\n", s.platformID(), s.domain(), s.fromTag)
	fmt.Fprintf(&b, "To: <sip:%s@%s>\r\n", s.cfg.ChannelID, s.domain())
	fmt.Fprintf(&b, "Call-ID: %s\r\n", s.callID)
	fmt.Fprintf(&b, "CSeq: %d INVITE\r\n", s.cseq)
	fmt.Fprintf(&b, "Contact: <sip:%s@%s:%d>\r\n", s.platformID(), s.cfg.RecvIP, s.sipPort())
	b.WriteString("Max-Forwards: 70\r\n")
	b.WriteString("User-Agent: Cundi Player GB28181\r\n")
	fmt.Fprintf(&b, "Subject: %s:%s,%s:0\r\n", s.cfg.ChannelID, s.ssrc, s.platformID())
	b.WriteString("Content-Type: application/sdp\r\n")
	fmt.Fprintf(&b, "Content-Length: %d\r\n\r\n", len(sdp))
	b.WriteString(sdp)
	return []byte(b.String())
}

// sdp offers one receive-only PS video stream. TCP adds the passive attributes,
// which are what turn the media socket into a listener the device dials.
func (s *Session) sdp() string {
	proto := "RTP/AVP"
	tcpAttr := ""
	if s.cfg.Transport == TransportTCP {
		proto = "TCP/RTP/AVP"
		tcpAttr = "a=setup:passive\r\na=connection:new\r\n"
	}
	return fmt.Sprintf("v=0\r\n"+
		"o=%s 0 0 IN IP4 %s\r\n"+
		"s=Play\r\n"+
		"c=IN IP4 %s\r\n"+
		"t=0 0\r\n"+
		"m=video %d %s 96\r\n"+
		"a=recvonly\r\n"+
		"%s"+
		"a=rtpmap:96 PS/90000\r\n"+
		"y=%s\r\n",
		s.cfg.ChannelID, s.cfg.RecvIP, s.cfg.RecvIP, s.mediaPort, proto, tcpAttr, s.ssrc)
}

// sipPort is the local SIP port the Contact and Via advertise.
func (s *Session) sipPort() int {
	if a, ok := s.sip.LocalAddr().(*net.UDPAddr); ok {
		return a.Port
	}
	return 0
}

// domain is the SIP domain the request URIs use: the device ID's ten-digit
// administrative prefix, which is how GB28181 names a device's domain.
func (s *Session) domain() string {
	if len(s.cfg.DeviceID) >= 10 {
		return s.cfg.DeviceID[:10]
	}
	return s.cfg.DeviceIP
}

// platformID is the local SIP identity carried in From and Contact. It keeps the
// device's administrative prefix and uses the platform type digit, so a device
// with the usual 132… id is answered by a 2… platform id in the same domain.
func (s *Session) platformID() string {
	if len(s.cfg.DeviceID) >= 10 {
		return s.cfg.DeviceID[:10] + "2000000001"
	}
	return "34020000002000000001"
}

// watchSIP answers a BYE from the device and keeps the socket drained; the
// device may end the session at any time, and leaving its BYE unanswered makes
// it retransmit for thirty-two seconds.
func (s *Session) watchSIP() {
	buf := make([]byte, 65536)
	for {
		if s.isClosed() {
			return
		}
		_ = s.sip.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, from, err := s.sip.ReadFromUDP(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			return
		}
		msg := buf[:n]
		if method, ok := parseRequestMethod(msg); ok && method == "BYE" && from != nil {
			_, _ = s.sip.WriteToUDP(buildOK(msg), from)
			s.finish(io.EOF)
			s.closeMedia()
			return
		}
	}
}

// parseResponse reads a SIP response's status code, reason and To header value.
func parseResponse(b []byte) (code int, reason, to string) {
	head, _, _ := cutHeader(b)
	lines := strings.Split(head, "\r\n")
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "SIP/2.0 ") {
		return 0, "", ""
	}
	parts := strings.SplitN(lines[0], " ", 3)
	if len(parts) < 2 {
		return 0, "", ""
	}
	code, _ = strconv.Atoi(parts[1])
	if len(parts) == 3 {
		reason = parts[2]
	}
	for _, line := range lines[1:] {
		if k, v, ok := cutHeaderLine(line); ok && strings.EqualFold(k, "To") {
			to = strings.TrimSpace(v)
		}
	}
	return code, reason, to
}

// parseRequestMethod answers the method of a SIP request, or false for a
// response (which starts with SIP/2.0).
func parseRequestMethod(b []byte) (string, bool) {
	head, _, _ := cutHeader(b)
	line, _, _ := strings.Cut(head, "\r\n")
	if strings.HasPrefix(line, "SIP/2.0") {
		return "", false
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", false
	}
	return strings.ToUpper(fields[0]), true
}

// buildOK answers a request with 200 OK, echoing the headers the dialogue needs.
func buildOK(req []byte) []byte {
	head, _, _ := cutHeader(req)
	var b strings.Builder
	b.WriteString("SIP/2.0 200 OK\r\n")
	for _, line := range strings.Split(head, "\r\n")[1:] {
		k, _, ok := cutHeaderLine(line)
		if !ok {
			continue
		}
		switch {
		case strings.EqualFold(k, "Via"), strings.EqualFold(k, "From"),
			strings.EqualFold(k, "To"), strings.EqualFold(k, "Call-ID"),
			strings.EqualFold(k, "CSeq"):
			b.WriteString(line)
			b.WriteString("\r\n")
		}
	}
	b.WriteString("Content-Length: 0\r\n\r\n")
	return []byte(b.String())
}

// cutHeader splits a SIP message into its header block and body.
func cutHeader(b []byte) (head string, body []byte, ok bool) {
	at := strings.Index(string(b), "\r\n\r\n")
	if at < 0 {
		return string(b), nil, false
	}
	return string(b[:at]), b[at+4:], true
}

// cutHeaderLine splits one "Name: value" line.
func cutHeaderLine(line string) (name, value string, ok bool) {
	at := strings.Index(line, ":")
	if at <= 0 {
		return "", "", false
	}
	return strings.TrimSpace(line[:at]), strings.TrimSpace(line[at+1:]), true
}

// randomHex is the branch/tag suffix the dialogue's identifiers use.
func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return strings.Repeat("0", n*2)
	}
	return hex.EncodeToString(b)
}

// randomSSRC is a ten-digit decimal SSRC, the form GB28181 puts in the SDP.
func randomSSRC() string {
	b := make([]byte, 5)
	if _, err := rand.Read(b); err != nil {
		return "0100000001"
	}
	n := uint64(b[0])<<32 | uint64(b[1])<<24 | uint64(b[2])<<16 | uint64(b[3])<<8 | uint64(b[4])
	return fmt.Sprintf("0%09d", n%1000000000)
}
