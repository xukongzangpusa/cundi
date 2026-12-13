# CundiPlayer

<p align="center"><img src="doc/icon.png" width="128" alt="CundiPlayer icon"></p>

English | [简体中文](README.zh-CN.md)

A native desktop video-wall player for Windows and Linux: one window holds up
to 64 independent pictures, each pulling and decoding its own live stream or
local file. No web view, no login, no cluster — the address goes straight into
a window, and everything runs on your machine.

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

Eight appearances ship — follow-the-system, dark, light, cinnabar, black gold,
turquoise, lacquer and paper. Every panel, dialog and peer window repaints from
the same appearance tokens.

## Supported formats and protocols

Everything is decoded locally. FFmpeg never opens a network URL: live sources are
pulled by `internal/pull` and repackaged as **FLV** (HTTP-FLV, WS-FLV, RTMP,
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
- **RTSP defaults to TCP.** Only an explicit `?transport=udp` switches to UDP;
  `rtsps://` is always TCP. Only the selected tracks are set up.
- **RTMP addresses:** the first path segment is the app, everything after it
  (query string included) is the stream name. Default ports 1935 / 1936.
- HTTP 4xx/5xx answers are surfaced as errors; an HTML error page is never fed
  to the decoder as if it were video.

### Local files

The file picker and drag-and-drop accept these 25 container extensions:

`.mp4` `.mkv` `.mov` `.avi` `.webm` `.m4v` `.wmv` `.asf` `.flv` `.ts`
`.m2ts` `.mts` `.mpg` `.mpeg` `.m2v` `.vob` `.3gp` `.3g2` `.ogv` `.rm`
`.rmvb` `.divx` `.f4v` `.mxf` `.wtv`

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

## Features

- **Video wall, 1–64 splits.** Every window owns its address, decoder, picture
  and reconnect loop; stopping one never touches a neighbour.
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
- **Two languages, eight appearances, interface scaling.** Simplified Chinese
  and English, a custom zoom level, and a layout that is remembered between
  starts.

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
| `internal/player` | FFmpeg demux/decode, audio clock, stream information, packet sink for recording |
| `internal/pull` | HTTP-FLV / WS-FLV / HLS / RTMP / RTSP / WHEP pulls, repackaged as FLV |
| `internal/record` | fMP4 recording: one file per hour, FLAC audio, parameter-change rotation |
| `internal/crash` | daily log, panic capture and Windows minidumps |
| `internal/audio` | Windows waveOut and Linux PulseAudio output, no cgo |
| `internal/data` | SQLite media library, groups, layouts, preferences |
| `internal/conf` | configuration file and defaults |

## Testing

```sh
go test ./...                     # everything, including real FFmpeg decode tests
go test -race ./internal/gui/     # the wall's concurrency, under the race detector
go test ./internal/record/        # fMP4/FLAC writers; decodes a recorded G.711 file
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