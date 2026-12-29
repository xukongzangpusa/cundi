# CundiPlayer

<p align="center"><img src="doc/icon.png" width="128" alt="CundiPlayer icon"></p>

English | [简体中文](README.zh-CN.md)

[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/cundi)

A native desktop video-wall player for Windows and Linux: one window holds up
to 64 independent pictures, each pulling and decoding its own live stream or
local file. No web view, no login, no cluster — the address goes straight into
a window, and everything runs on your machine.

- Download: <https://github.com/xukongzangpusa/cundi/releases>
- Baidu Netdisk: <https://pan.baidu.com/s/1DvMbu9fOLu9nujduBvlCwA?pwd=99qx>

## Why this project?

- **Just for fun.** Building a player from the UI framework up — native
  pixels, honest stream information, sound that behaves — turned out to be a
  good way to spend my evenings. It is a personal project, built for the
  pleasure of building it.
- **Multi-view monitoring.** Watching many live sources at once is a real
  need: a wall of cameras or streams on one screen, each with its own picture
  and its own fate, instead of a browser tab per source.

## Screenshots

| Dark | Light |
| --- | --- |
| ![Dark appearance: a single idle split](doc/screenshots/wall-dark-en.png) | ![Light appearance: a single idle split](doc/screenshots/wall-light-en.png) |

A four-way wall holding film stills:

![Four-way wall with film stills](doc/screenshots/wall-4-film-en.png)

_Film stills © Warner Bros. Entertainment Inc. All rights reserved; shown here
only to illustrate playback._

Nine camera feeds with the play list open:

![Nine-way camera wall with the play list open](doc/screenshots/wall-9-cctv-en.png)

_Camera frames are real surveillance stills from public reports, shown here only
to illustrate playback._

**26 themes** ship across the default, dark and light groups. Open *Appearance →
More Themes…* to browse them — selecting a swatch previews the whole window
immediately, and *OK* saves it. Every panel, dialog and peer window repaints from
the same appearance tokens.

## Supported formats and protocols

Everything is decoded locally. FFmpeg never opens a network URL: live sources are
pulled by `pkg/pull` and repackaged as **FLV** (HTTP-FLV, WS-FLV, RTMP,
RTSP) or passed through as **MPEG-TS** (HLS) before the decoder sees a byte.

### Live streams

| Protocol | Address looks like | Codecs carried |
| --- | --- | --- |
| HTTP(S)-FLV | `http(s)://host/live.flv` | H.264/H.265 + AAC/MP3, in FLV |
| WS(S)-FLV | `ws(s)://host/live.flv` | The same FLV payload over WebSocket frames |
| HLS | `http(s)://host/index.m3u8` | H.264/H.265 + AAC/MP3, in MPEG-TS segments |
| RTMP(S) | `rtmp(s)://host/app/stream` | H.264/H.265 + AAC/MP3/G.711, repackaged as FLV |
| RTSP(S) | `rtsp(s)://host/stream` | H.264 preferred, then H.265; AAC → MP3 → G.711 (A-law/μ-law) |
| WebRTC/WHEP | `webrtc(s)://host/…/stream.whep`, `http(s)://host/…/stream.whep` | H.264/H.265 + G.711 (A-law/μ-law), repackaged as FLV; Opus is received but silent |

- **HLS is TS-only.** A playlist with `#EXT-X-MAP` (fMP4) is refused instead of
  played silently. Live playlists join at the last segment; a failed segment is
  skipped without ending the stream.
- **RTSP defaults to TCP.** Set `player.rtsp_transport: udp` in
  `configs/cundi.yaml` to switch the default to UDP; an explicit
  `?transport=udp` / `?transport=tcp` on an address overrides the config for that
  stream, and `rtsps://` is always TCP. Only the selected tracks are set up.
- **RTMP addresses:** the first path segment is the app, everything after it
  (query string included) is the stream name. Default ports 1935 / 1936.
- HTTP 4xx/5xx answers are surfaced as errors; an HTML error page is never fed
  to the decoder as if it were video.

### Local files

The file picker and drag-and-drop accept these 25 container extensions:

`.mp4` `.mkv` `.mov` `.avi` `.webm` `.m4v` `.wmv` `.asf` `.flv` `.ts`
`.m2ts` `.mts` `.mpg` `.mpeg` `.m2v` `.vob` `.3gp` `.3g2` `.ogv` `.rm`
`.rmvb` `.divx` `.f4v` `.mxf` `.wtv`

Packet captures open as local files too: `.pcap`, `.pcapng`, `.cap` and
`.rtp` (Wireshark's RTPDump export). They get a chapter of their own below —
[GB28181 captures](#gb28181-captures-the-file-is-the-proof) — because reading a
GB28181 recording back into playable video is something this desktop does that
general-purpose players do not.

### Codecs

| | Local files | Live pulls |
| --- | --- | --- |
| Video | Whatever the linked FFmpeg build decodes — H.264, H.265/HEVC, MPEG-2, MPEG-4 Part 2, VP8/VP9, ProRes, DNxHD and most other FFmpeg codecs | H.264/H.265 (RTSP, RTMP, HTTP-FLV, WS-FLV, WHEP); H.264/H.265 inside HLS TS |
| Audio | Whatever FFmpeg decodes — AAC, MP3, AC-3, FLAC, Opus, Vorbis, PCM and more | AAC, MP3, G.711 A-law/μ-law (RTSP/RTMP/FLV/WHEP); AAC/MP3 in HLS TS |
| Delivered to the screen | RGBA frames, 16-bit stereo PCM | The same |

Hardware decoding is tried first and falls back to software automatically:
D3D11VA → DXVA2 on Windows, VAAPI → VDPAU on Linux.

**Not supported yet:** SRT and HLS with fMP4 (both on the Roadmap), plus
DRM/encrypted streams.

## Opening a GB28181 stream: from INVITE to picture

A GB28181 camera sends nothing until a SIP dialogue has opened a media channel,
so the player performs that invitation itself instead of asking a platform to do
it. *Media → Open GB28181 Stream…* takes the device address, its 20-digit device
ID, the channel to watch, the transport the device must send with, and the local
address to receive on. The media port is bound before the offer goes out, so the
SDP announces a port that is already listening and the device never sends to
nobody. The INVITE offers `recvonly` media, MPEG-PS at payload type 96 and a `y=`
SSRC, and is retransmitted until the device answers; 200 OK is ACKed and the PS
stream arrives on the chosen port — over UDP, or over TCP when `a=setup:passive`
has the device connect in (RFC 4571 framed). Closing the window sends BYE.

![Open GB28181 Stream](doc/images/gb28181-open-en.png)

- **Receive port 0** lets the system pick a free port; the SDP always announces
  the port actually bound.
- **The form is remembered.** The device, its IDs and the receive address come
  back on the next start, whether or not Remember Layout & Appearance is on,
  so Play invites the same camera again without retyping.
- **Sessions join the library.** A played session becomes a `GB28181 <channel>`
  row — one double click away next time, no dialog needed.
- **The picture starts on a key frame.** The held bytes are released only after
  SPS, PPS and an IDR frame have arrived, from the pack header that carries them,
  so a stream joined mid-GOP does not open on P frames whose reference frame the
  decoder never saw.
- **Packets are reordered** by RTP sequence number with a 250 ms window (512
  packets at most), so a path that swaps packets does not scramble the PS bytes.
- **A loopback device** — a simulator on this machine — can only send back to
  `127.0.0.1`, and the form insists on it.

## GB28181 captures: the file is the proof

A GB28181 camera sends video only after a SIP exchange has opened a media
channel, and what it sends is MPEG-PS inside RTP — not a container any player
opens. So when a picture is missing, "is the camera sending anything playable?"
is normally a question you cannot answer without the platform, the signalling
and a working INVITE. Even with all three, a black window still does not say
whether the device, the network or the demuxer is at fault.

Cundi answers the question from the wire. Record the network once — tcpdump on
the server, Wireshark beside the camera, wherever the packets pass — and open
the capture in a window like any film. No SIP, no platform, no re-muxing: the
RTP payloads are the PS stream the camera produced, so the player reads them
back out and hands them to FFmpeg. If the packets hold a playable stream it
plays; if they do not, the event panel says why, in the same second.

That is the feature: **a capture is the evidence**. Whether a device really
encodes H.264 at 1080p, whether the stream survives the hop through the
signalling server, whether "no picture" is a camera fault or a platform one —
one file, opened here, answers it before anything is touched.

### What it accepts

| Format | Notes |
| --- | --- |
| `.pcap`, `.cap` | Classic libpcap. Ethernet (with VLAN), raw IP, Linux SLL/SLL2, loopback and the usual tunnel link types |
| `.pcapng` | Wireshark's default format, including captures merged from several interfaces |
| `.rtp` | Wireshark's RTPDump export (`#!rtpplay1.0`), the smallest possible recording |

Transport is not assumed: UDP media is read directly, and media carried over
TCP (RFC 4571 two-byte framing) is reassembled by sequence number first, so a
capture taken on the server side of a TCP proxy still plays. A file that holds
several SSRCs is separated by source: the media stream plays on its own, and the
stray packets a device interleaves with it do not disturb the picture.

### What it reports before you touch the platform

- **Codec** — H.264, H.265, MPEG-2 video and G.711 A-law/μ-law, AAC or MPEG
  audio, read from the Program Stream Map, or from the elementary stream itself
  when the map is absent.
- **Length** — the span of the RTP timestamps, known the moment the file opens,
  so the transport shows a clock and a real end instead of treating the capture
  as live.
- **Where the recording begins** — a capture started after the stream was
  already running is trimmed to its first pack header and marked as mid-stream.
- **What is missing** — sequence-number gaps (packet loss, which shows as
  smeared or frozen pictures), a missing Program Stream Map, an unknown audio
  codec, a truncated last record, a link type the reader cannot follow.

Every finding is written to the event panel with the window's name in front of
it and kept in that window's log, so a capture that cannot play explains itself
instead of leaving a silent black rectangle.

### Seeking

A PS stream cannot be entered at an arbitrary byte: a picture decoded from a
P-frame whose references were skipped is garbage until the next I-frame. A jump
therefore lands on the **key frame nearest before** the target — H.264 IDR,
H.265 IRAP, MPEG-2 sequence header — and then back to the pack header the
demuxer needs to lock on, so the picture is clean from the first frame. The
transport bar, the ±N s buttons and the arrow keys all work, the clock stays the
recording's own (`00:03 / 00:11`), and a jump falls back by up to one GOP —
1–2 s for a typical camera, longer for a device with a long I-frame interval.

A capture has no saved place: positions are not remembered between sessions, and
Play from Start reopens the file from its first pack.

### Recording one

```
# on the media server, one file per call
tcpdump -i any -s 0 -w gb28181.pcap 'udp portrange 30000-40000'
```

Or in Wireshark: capture with the filter `rtp`, then *File → Save As* as pcapng.
Either file drops straight onto a window.

### Limits

- Captures up to 1 GiB; the whole file is read and indexed before the first
  picture, so a multi-gigabyte capture is refused rather than half-played.
- The video must be a codec the linked FFmpeg build decodes, the same rule as
  every other local file.
- A capture is one-way evidence: it proves what the camera sent, not what the
  platform did with it afterwards.

## Features

- **Video wall, 1–64 splits.** Every window owns its address, decoder, picture
  and reconnect loop; stopping one never touches a neighbour.
- **GB28181 streams open live.** Fill in the device, its ID and the channel and
  the player sends the INVITE itself, receiving RTP/PS straight into a window;
  the form remembers the last entry and a played session joins the library. See
  [the chapter above](#opening-a-gb28181-stream-from-invite-to-picture).
- **GB28181 captures play as files.** A tcpdump or Wireshark capture of the
  RTP/PS a camera sends opens directly — no SIP, no platform, no re-muxing — and
  the event panel names what the capture holds and what is wrong with it. See
  [the chapter above](#gb28181-captures-the-file-is-the-proof).
- **Live and local sources.** HTTP(S)-FLV, WS(S)-FLV, HLS, RTMP(S), RTSP,
  WebRTC (WHEP) and local video files, all decoded locally with FFmpeg
  (hardware decoding
  optional).
- **Reconnect that never gives up.** A live window retries with a doubling
  backoff (1 s by default) up to a cap (30 s by default), then keeps retrying
  at the cap forever — whatever the server answers. The backoff resets only
  after a session played steadily, so a flapping source cannot pin the wall
  to the minimum delay.
- **One sound outlet.** The wall plays many pictures but sounds through one
  window at a time, with per-window volume and a global mute.
- **Media library.** Groups, search, drag-and-drop onto windows, a management
  window with paging and membership editing — stored in a local SQLite
  database, no account needed.
- **Local files behave like films.** Resume where you stopped, seek without a
  blank frame, loop, adjustable step, remembered positions across restarts.
- **Snapshots.** One click keeps a still; every stream accumulates its stills
  in its own folder, and a stopped window keeps its last picture.
- **Recording.** Each window records independently to fMP4 files, one per hour,
  and a recording survives reconnects. G.711 audio is stored as FLAC in the
  same file; a parameter change closes the current file and opens a fresh one,
  so an interrupted recording is always a set of complete files. Choose the
  folder in the menu, or accept the default `records` folder beside the player.
- **Crash evidence, not silent exits.** A daily log under `<exe dir>/logs`
  captures slog output and FFmpeg's own messages; goroutine panics leave a
  stack trace in the log instead of taking the window down silently, and on
  Windows a native fault writes a minidump next to it.
- **Layouts and carousel.** Save a wall arrangement and restore it later;
  rotate groups on a configurable interval.
- **Focus, full screen and playback mode.** One window over everything, a
  bare edge-to-edge film view, and a floating transport that fades like a
  reference player's.
- **Peer inspectors.** Video management, stream information and the event log
  open as independent non-modal windows beside the wall, so the pictures keep
  playing while you read.
- **Honest information.** Codec, resolution, frame rate and bitrate come from
  FFmpeg's real data; what the stream does not provide is shown as unavailable,
  never invented.
- **Two languages, 26 themes, interface scaling.** Simplified Chinese and
  English, 26 themes with live preview in the theme picker, a custom zoom level,
  and a layout that is remembered between starts.

## Roadmap

- **SRT pull** — play SRT caller/listener feeds with the same reconnect and
  per-window audio behaviour as the current transports.
- **fMP4 HLS** — accept `#EXT-X-MAP` playlists in addition to the current
  TS-only HLS path.
- More as the wall grows; the list is a direction, not a promise.

## Built with

- **[MyGo](https://github.com/egoist/mygo)** — the self-drawn native UI
  framework the whole interface is built on. Every menu, dialog and control
  is drawn by the app in the window's own appearance; there is no web page
  and no native widget set underneath.
- **FFmpeg, through [go-astiav](https://github.com/asticode/go-astiav)** — the
  cgo binding that does the demuxing, decoding and resampling. This is the
  only cgo dependency; everything else is pure Go.
- **[gortsplib](https://github.com/bluenviron/gortsplib) and
  [gortmplib](https://github.com/bluenviron/gortmplib)** — the RTSP and RTMP
  stacks mediamtx uses, depacketized and repackaged as FLV for FFmpeg.
- **[pion/webrtc](https://github.com/pion/webrtc)** — WebRTC/WHEP signalling
  and ICE/DTLS/SRTP receive; the RTP is depacketized and repackaged as FLV too.
- **[mediacommon](https://github.com/bluenviron/mediacommon)** — the fMP4
  muxer used by the recorder to write fragmented MP4 files.
- **[glebarez/sqlite](https://github.com/glebarez/sqlite) + GORM** — a pure-Go
  SQLite driver for the media library and preferences, so the database needs
  no C toolchain of its own.

## Building and running

The project requires Go 1.27 or newer and cgo (`CGO_ENABLED=0` cannot build).
FFmpeg must be a **shared** 9.0 or newer build because go-astiav v0.43 uses
`libavcodec` 63. Third-party components retain their own licenses.

Runtime requirement for the Linux package: 64-bit Linux with glibc 2.35 or
newer, that is Ubuntu 22.04 LTS, Debian 12, Linux Mint 21 and later. The player
only decodes, so the FFmpeg build omits x264; the earlier bundle failed on
Ubuntu 22.04 with `version 'GLIBC_2.38' not found` because the distribution's
`libx264.so.164` required GLIBC_2.38. Every bundled library now needs glibc
2.35 at most.

Wayland — the default session on Ubuntu 22.04 and newer — gives a window no
icon of its own: the shell groups it by the window's application id and takes
the dock and taskbar icon from the desktop entry with that id. Cundi therefore
writes a per-user entry, `~/.local/share/applications/<executable name>.desktop`,
together with its icon, before the window opens. No installation step is
needed, and an entry a package put there is left untouched.

The app reads `<exe dir>/configs/cundi.yaml`, creating it on first run;
`-conf <path>` points it at an existing file instead. Reconnect delays,
timeouts, decode limits and the first-run appearance all live there.

Runtime files sit beside the executable: daily logs in `logs/`, snapshots in
`snapshots/`, and recordings in `records/` (or the folder chosen in the menu).
Recordings are split into one file per hour under a per-stream folder;
long-running walls should prune these folders by hand.

## Project layout

| Path | Responsibility |
| --- | --- |
| `cmd/cundi` | entry point, config resolution, window shell |
| `internal/gui` | state and the native view: wall, play list, menus, dialogs, peer windows |
| `pkg/player` | FFmpeg demux/decode, audio clock, stream information, packet sink for recording |
| `pkg/gbsip` | GB28181 SIP INVITE / ACK / BYE and RTP media receive |
| `pkg/pull` | HTTP-FLV / WS-FLV / HLS / RTMP / RTSP / WHEP pulls, repackaged as FLV |
| `pkg/record` | fMP4 recording: one file per hour, FLAC audio, parameter-change rotation |
| `internal/data` | SQLite media library, groups, layouts, preferences |
| `pkg/crash` | daily log, panic capture, crash.log and Windows minidumps |
| `pkg/capture` | pcap / pcapng / rtpdump playback, PS and bare RTP H.264/H.265 reconstruction |
| `pkg/audio` | Windows waveOut and Linux PulseAudio output, no cgo |
| `pkg/conf` | configuration file and defaults |

## Testing

```sh
go test ./...                     # everything, including real FFmpeg decode tests
go test -race ./internal/gui/     # the wall's concurrency, under the race detector
go test ./pkg/record/        # fMP4/FLAC writers; decodes a recorded G.711 file
```

The GUI tests run headless: they drive the same view code with a simulated
clock and real sqlite, so a test can import a clip, play it, seek it and
snapshot it without a window. The recorder tests write real fMP4 files and
decode them back with FFmpeg, so a broken frame header or sample count fails
the suite instead of shipping as an unplayable recording.

## License

CundiPlayer source is licensed under the [MIT License](LICENSE). Third-party
components are not covered by that license; FFmpeg and x264 retain their
respective licenses. If you redistribute a binary built with GPL FFmpeg, meet
the FFmpeg/GPL conditions, including keeping the corresponding source
available. This repository does not include an FFmpeg build script.

## Contact

- Author: **xukongzangpusa**
- Email: **459685578@qq.com**
- WeChat: **xukongzangpusa141319**

Bug reports, ideas and screenshots of your own wall are all welcome.