# Cundi 播放器（CundiPlayer）

<p align="center"><img src="doc/icon.png" width="128" alt="CundiPlayer 图标"></p>

[English](README.md) | 简体中文

[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/cundi)

一个 Windows 与 Linux 原生桌面多画面播放器：一个窗口最多容纳 64 路独立
画面，每路自行拉流、自行解码，直播流与本地文件皆可。无网页视图、无登录、
无集群——地址直接填进窗口，一切都在本机运行。

- 下载：<https://github.com/xukongzangpusa/cundi/releases>
- 百度网盘：<https://pan.baidu.com/s/1DvMbu9fOLu9nujduBvlCwA?pwd=99qx>

## 为什么做这个项目？

- **Just for fun。** 从 UI 框架开始一路搭上去，做一台像真正播放器的监控墙：
  原生像素、真实的流信息、听话的声音——是一件做起来很开心的事。这是个人
  项目，为乐趣而做。
- **多画面监控。** 一屏同时看多路直播是真实需求：一面墙容纳多路摄像头或
  流，每路有自己的画面与自己的重连命运，而不是一个源开一个浏览器标签。

## 产品截图

| 深色                                              | 浅色                                               |
| ----------------------------------------------- | ------------------------------------------------ |
| ![深色外观：单分屏待机](doc/screenshots/wall-dark-zh.png) | ![浅色外观：单分屏待机](doc/screenshots/wall-light-zh.png) |

四分屏播放影片剧照：

![四分屏画面墙](doc/screenshots/wall-4-film-zh.png)

_影片剧照版权归 Warner Bros. Entertainment Inc. 所有，此处仅用于演示播放效果。_

九分屏摄像头画面，右侧展开播放列表：

![九分屏监控墙与播放列表](doc/screenshots/wall-9-cctv-zh.png)

_摄像头画面为公开报道中的真实监控截图，此处仅用于演示播放效果。_

内置 **26 套主题**，分为默认主题、深色主题与浅色主题三组。打开「外观 →
更多主题…」即可慢慢挑；点击主题卡片可即时预览整个窗口，确认后保存。所有面板、
对话框与独立窗口都从同一套外观令牌取色，整窗一致。

## 支持的格式与协议

全部本地解码。FFmpeg 从不自己打开网络地址：直播源由 `pkg/pull` 拉取后
重封装为 **FLV**（HTTP-FLV、WS-FLV、RTMP、RTSP），或原样直通 **MPEG-TS**
（HLS），解码器只看到这两种字节流。

### 直播流协议

| 协议 | 地址示例 | 携带的编码 |
| --- | --- | --- |
| HTTP(S)-FLV | `http(s)://host/live.flv` | FLV 内的 H.264/H.265 + AAC/MP3 |
| WS(S)-FLV | `ws(s)://host/live.flv` | 同样的 FLV 负载，走 WebSocket 帧 |
| HLS | `http(s)://host/index.m3u8` | MPEG-TS 分片内的 H.264/H.265 + AAC/MP3 |
| RTMP(S) | `rtmp(s)://host/app/stream` | H.264/H.265 + AAC/MP3/G.711，重封装为 FLV |
| RTSP(S) | `rtsp(s)://host/stream` | 优先 H.264，其次 H.265；音频 AAC → MP3 → G.711（A-law/μ-law） |
| WebRTC/WHEP | `webrtc(s)://host/…/stream.whep`、`http(s)://host/…/stream.whep` | H.264/H.265 + G.711（A-law/μ-law），重封装为 FLV；Opus 只接收不出声 |

- **HLS 只支持 TS 分片。** 出现 `#EXT-X-MAP`（fMP4）直接拒绝，不会静默当作
  可播；直播从最后一个分片接入，单个分片失败跳过而不终止整路。
- **RTSP 默认 TCP。** 在 `configs/cundi.yaml` 设置 `player.rtsp_transport: udp`
  可把默认改为 UDP；单个地址上的 `?transport=udp` / `?transport=tcp` 优先级
  更高，`rtsps://` 始终 TCP；只 Setup 实际选中的音视频轨道。
- **RTMP 地址：** 路径首段是 app，其余（含查询串）是流名；默认端口
  1935 / 1936。
- HTTP 4xx/5xx 一律作为错误上报，错误页不会被当成视频喂给解码器。

### 本地文件

文件选择器与拖拽接受以下 25 种容器扩展名：

`.mp4` `.mkv` `.mov` `.avi` `.webm` `.m4v` `.wmv` `.asf` `.flv` `.ts`
`.m2ts` `.mts` `.mpg` `.mpeg` `.m2v` `.vob` `.3gp` `.3g2` `.ogv` `.rm`
`.rmvb` `.divx` `.f4v` `.mxf` `.wtv`

抓包文件也按本地文件直接播放：`.pcap`、`.pcapng`、`.cap` 与 `.rtp`
（Wireshark 的 RTPDump 导出）。这条能力单独成章，见下面的
[GB28181 抓包直接播放](#gb28181-抓包直接播放抓包就是证据)。

### 编码格式

| | 本地文件 | 直播拉流 |
| --- | --- | --- |
| 视频 | 取决于所链接的 FFmpeg 构建——H.264、H.265/HEVC、MPEG-2、MPEG-4 Part 2、VP8/VP9、ProRes、DNxHD 等绝大多数 FFmpeg 编码 | RTSP / RTMP / HTTP-FLV / WS-FLV 内的 H.264、H.265；HLS TS 内的 H.264、H.265 |
| 音频 | FFmpeg 能解的 AAC、MP3、AC-3、FLAC、Opus、Vorbis、PCM 等 | RTSP / RTMP / FLV 内的 AAC、MP3、G.711 A-law/μ-law；HLS TS 内的 AAC/MP3 |
| 输出给界面与声卡 | RGBA 帧、16 位立体声 PCM | 同上 |

优先尝试硬件解码，失败自动回退软解：Windows 为 D3D11VA → DXVA2，Linux 为
VAAPI → VDPAU。

**暂不支持：** SRT、fMP4 封装的 HLS（均在未来计划中），以及 DRM/加密流。

## 打开 GB28181 流：从 INVITE 到画面

GB28181 摄像头要等 SIP 把媒体通道打开才发流，所以这次邀请由播放器自己完成，
不必绕到平台。「媒体 → 打开 GB28181 流…」里填设备 IP 与端口、20 位设备 ID、
要看的通道、设备该用的收流协议，以及本机的收流地址。收流端口在发出 INVITE
之前就绑好，SDP 里宣告的永远是真正在监听的那个端口，设备不会把流发到没人接的
地方。INVITE 声明 `recvonly`、载荷类型 96 的 MPEG-PS 和一个 `y=` SSRC，没有
回应就重传；200 OK 之后回 ACK，媒体端口上收 RTP 里的 PS——UDP 直收，或按
`a=setup:passive` 由设备连进来的 TCP（RFC 4571 长度前缀帧）。关窗口即发 BYE。

![打开 GB28181 流](doc/images/gb28181-open-zh.png)

- **收流端口填 0** 由系统分配空闲端口，SDP 里宣告的始终是实际绑定的端口。
- **表单会记住。** 设备、ID 与收流地址在下次启动时回填，与「记住布局与外观」
  是否开启无关；重启后点「播放」就直接重发 INVITE，不用再填一遍。
- **会话进媒体库。** 播放一次即多一行 `GB28181 <通道 ID>`，下次双击就能重新
  邀请，连对话框都不用开。
- **从关键帧起播。** 缓冲到 SPS、PPS 与 IDR 都齐了，才从承载参数集的 PS 包
  边界开始送解码器，从 GOP 中间接入也不会先送没有参考帧的 P 帧。
- **乱序包按 seq 重排**，窗口 250 ms、上限 512 包；只有真的出现缺口才等，
  连续包随即输出，所以正常路径不增加延迟。
- **本机回环设备**（例如测试模拟器）只能回送到 `127.0.0.1`，表单会校验这一点。

## GB28181 抓包直接播放：抓包就是证据

GB28181 摄像头要等 SIP 信令把媒体通道打开之后才发视频，而且发出来的是装在
RTP 里的 MPEG-PS——不是任何播放器认识的容器。所以一旦画面出不来，"摄像头
到底有没有发出能播的流？"这个问题，平时离了平台、离了信令、离了一次成功的
INVITE 就没法回答；就算三样都在，黑窗口也仍然说不清是设备、网络还是解封装
的问题。

Cundi 直接从线上回答这个问题。在网络上抓一次包——服务端 tcpdump、摄像头旁
Wireshark，包从哪过就在哪抓——然后把抓包当普通影片拖进窗口。不需要 SIP，
不需要平台，不做转封装：RTP 的载荷本来就是摄像头产出的 PS 流，播放器把它们
按序拼回来交给 FFmpeg。包里是可播的流，它就播；不是，事件面板当场说明原因。

这就是这个功能的意义：**抓包就是证据**。设备是不是真的在编 H.264 1080p、
流过信令服务器这一跳之后还完好不、用户报的"没画面"是摄像头的问题还是平台
的问题——一个文件，在这里打开，碰平台之前就有答案。

### 认哪些文件

| 格式 | 说明 |
| --- | --- |
| `.pcap` / `.cap` | 经典 libpcap。支持以太网（含 VLAN）、裸 IP、Linux SLL/SLL2、回环，以及常见的隧道链路层 |
| `.pcapng` | Wireshark 默认格式，多网卡合并导出的也能读 |
| `.rtp` | Wireshark 的 RTPDump 导出（`#!rtpplay1.0`），体积最小的一种记录 |

不假设承载方式：UDP 媒体直接读；TCP 承载（RFC 4571 两字节分帧）先按序号
重组再读，所以在 TCP 代理服务端抓的包同样能播。一个文件里混了多个 SSRC 时
按来源拆开：媒体流单独播，设备夹在中间的那些杂散包不会干扰画面。

### 碰平台之前就能看清什么

- **编码**——H.264、H.265、MPEG-2 视频，G.711 A-law/μ-law、AAC、MPEG 音频，
  从节目流映射（PSM）里读；没有 PSM 时从基本流本身识别。
- **时长**——RTP 时间戳的跨度，文件一打开就知道，所以控制条有真实的总长和
  终点，而不是把抓包当直播。
- **录像从哪开始**——流已经跑起来之后才开始抓的包，会裁到第一个 pack 头，
  并标记为"从流中途开始"。
- **缺了什么**——序号缺口（丢包，画面上表现为拖影或定格）、缺少节目流映射、
  音频编码未知、文件末条记录不完整、读不了的链路层。

每一条发现都带窗口名写进事件面板，也留在该窗口自己的日志里。播不起来的抓包
会自己解释自己，而不是留下一块沉默的黑。

### 定位

PS 流不能从任意字节切进去：从 P 帧开始解、参考帧又没读到，画面会一直花到
下一个 I 帧。所以跳转落在**目标之前最近的关键帧**——H.264 的 IDR、H.265 的
IRAP、MPEG-2 的序列头——再回退到解封装器需要的 pack 头，保证第一帧就是干净
的。进度条、±N 秒按钮、方向键都能用，时钟始终是整段录像的时间
（`00:03 / 00:11`）；落点最多后退一个 GOP，普通摄像头 1–2 秒，I 帧间隔大的
设备会更长。

抓包不记位置：播放位置不做跨会话记忆，「从头播放」从第一个 pack 重新读。

### 怎么抓

```
# 在媒体服务器上，一次呼叫一个文件
tcpdump -i any -s 0 -w gb28181.pcap 'udp portrange 30000-40000'
```

Wireshark 里则是：用 `rtp` 过滤抓包，*文件 → 另存为* 选 pcapng。两种文件都能
直接拖进窗口。

### 边界

- 抓包上限 1 GiB：整个文件要先读完、建好索引才出第一帧，所以几个 G 的抓包
  会被直接拒绝，而不是半播。
- 视频必须是所链接的 FFmpeg 构建能解的编码，这条和其他本地文件一样。
- 抓包是单向证据：它证明的是摄像头发出了什么，不是平台之后拿它做了什么。

## 功能

- **1–64 分屏画面墙。** 每窗独立持有地址、解码器、画面与重连循环，停一路
  不影响邻窗。
- **打开 GB28181 流。** 填设备地址、设备 ID 与通道，播放器自己发 INVITE、
  收 RTP/PS 直接出画面；表单记住上次填写，播放过的会话进媒体库。详见
  [上面的章节](#打开-gb28181-流从-invite-到画面)。
- **GB28181 抓包直接播放。** 摄像头发出的 RTP/PS，用 tcpdump 或 Wireshark 抓下来
  就能直接打开——不需要 SIP、不需要平台、不做转封装；事件面板会说清包里有什么、
  哪里有问题。详见[上面的章节](#gb28181-抓包直接播放抓包就是证据)。
- **直播与本地源。** HTTP(S)-FLV、WS(S)-FLV、HLS、RTMP(S)、RTSP、
  WebRTC(WHEP) 与本地视频文件，全部由 FFmpeg 本地解码（可选硬件解码）。
- **永不放弃的重连。** 直播窗以倍增退避重试（默认 1 s 起），封顶默认 30 s，
  之后永远按封顶间隔重试——无论服务端返回什么。只有稳定播放过一段才会
  重置退避，连上就断的源不会把墙钉在最小间隔上。
- **声音只有一个出口。** 多路画面同时播放，但同一时刻只有一窗发声，
  每窗独立音量，全局静音。
- **媒体库。** 分组、搜索、拖拽上墙、带分页与成员编辑的管理窗口；数据存
  本地 SQLite，无需账号。
- **本地文件像电影一样。** 记住停下的位置、不黑屏的 seek、循环、可调
  步长、重启后续播。
- **抓图。** 一键留存静帧；每路流在自己的文件夹里积累抓图，停播的窗口
  保留最后一幅画面。
- **录像。** 每窗独立录像，存成 fMP4 文件，每小时一个；录像跨重连存活。
  G.711 音频以 FLAC 存进同一文件；参数变化会关闭当前文件另开新文件，因此
  中断的录像总是一组完整文件。录像目录可在菜单里选，默认放在播放器旁的
  `records` 文件夹。
- **崩溃留痕，不再静默退出。** `<exe 目录>/logs` 下的每日日志记录 slog 输出
  与 FFmpeg 自身消息；goroutine panic 会把堆栈写进日志，而不是悄悄带崩窗口；
  Windows 上原生异常还会在日志旁留下 minidump。
- **布局与轮播。** 保存整墙排布随时恢复；按可配置间隔轮播分组。
- **聚焦、全屏与播放模式。** 单窗压住整墙、无边到边的影片视图、如参考
  播放器一样淡入淡出的浮动控制条。
- **独立检查窗。** 视频管理、流信息、事件日志都是与主窗口并存的独立非
  模态窗口，读信息时画面继续播放。
- **信息诚实。** 编码、分辨率、帧率、码率全部来自 FFmpeg 真实数据；流未
  提供的显示"未提供"，绝不编造。
- **双语、26 套主题、界面缩放。** 简体中文与 English，26 套主题支持弹窗实时
  预览，自定义缩放比例，布局与外观跨启动记忆。

## 未来计划

- **SRT 拉流** —— 支持 SRT caller/listener 源，重连与单窗音频行为与现有
  传输一致。
- **fMP4 封装的 HLS** —— 在现有仅 TS 分片的基础上支持 `#EXT-X-MAP`
  播放列表。
- 随墙生长继续补充；清单是方向，不是承诺。

## 使用的库

- **[MyGo](https://github.com/egoist/mygo)** —— 整套界面所用的自绘原生 UI
  框架。菜单、对话框、控件全部由应用在窗口内按当前外观绘制，下面没有
  网页，也没有原生控件套。
- **FFmpeg，经 [go-astiav](https://github.com/asticode/go-astiav)** —— 负责
  解封装、解码与重采样的 cgo 绑定，也是唯一的 cgo 依赖；其余皆为纯 Go。
- **[gortsplib](https://github.com/bluenviron/gortsplib) 与
  [gortmplib](https://github.com/bluenviron/gortmplib)** —— mediamtx 所用的
  RTSP / RTMP 协议栈，解包后重封装为 FLV 交给 FFmpeg。
- **[pion/webrtc](https://github.com/pion/webrtc)** —— WebRTC/WHEP 信令与
  ICE/DTLS/SRTP 接收，RTP 解包后同样重封装为 FLV。
- **[mediacommon](https://github.com/bluenviron/mediacommon)** —— 录像器所用的
  fMP4 复用器，用于写出分片 MP4 文件。
- **[glebarez/sqlite](https://github.com/glebarez/sqlite) + GORM** —— 纯 Go
  的 SQLite 驱动，媒体库与偏好设置落库，不需要额外的 C 工具链。

## 构建与运行

项目需要 Go 1.27 或更新版本以及 cgo（`CGO_ENABLED=0` 编不过）。FFmpeg
必须是 **shared** 9.0 或更新构建：go-astiav v0.43 使用 `libavcodec` 63。
第三方组件保留各自许可。

Linux 包的运行要求：64 位 Linux 且 glibc ≥ 2.35，即 Ubuntu 22.04 LTS、
Debian 12、Linux Mint 21 及以上。播放器只解码不编码，构建 FFmpeg 时不再
链接 x264；此前的包在 Ubuntu 22.04 上报 `version 'GLIBC_2.38' not found`，
原因正是发行版的 `libx264.so.164` 需要 glibc 2.38。现在随包库最高只到
glibc 2.35。

Wayland（Ubuntu 22.04 及以后版本的默认会话）窗口本身没有图标，Dock 与
任务栏按窗口的 application id 找到同名桌面条目来取图标。Cundi 会在开窗前
把一份用户级条目连同图标写入
`~/.local/share/applications/<可执行文件名>.desktop`，无需安装步骤；若该
条目由软件包或用户提供，则不改动。

应用读取 `<exe 目录>/configs/cundi.yaml`，首次运行自动生成；`-conf <路径>`
可指向已存在的配置文件。重连间隔、超时、解码上限与首启外观都在其中。

运行时文件都在 exe 同目录：每日日志在 `logs/`，抓图在 `snapshots/`，录像在
`records/`（或在菜单里选的目录）。录像按流分文件夹、每小时一个文件；长期
运行的墙需要人工清理这些目录。

## 项目结构

| 路径                | 职责                                                |
| ----------------- | ------------------------------------------------- |
| `cmd/cundi`       | 入口、配置解析、窗口外壳                                      |
| `internal/gui`    | 状态与原生视图：画面墙、播放列表、菜单、对话框、独立窗口                      |
| `pkg/player` | FFmpeg 解封装/解码、音画时钟、流信息、录像包接收器                       |
| `pkg/gbsip`  | GB28181 SIP INVITE / ACK / BYE 与 RTP 收流                     |
| `pkg/pull`   | HTTP-FLV / WS-FLV / HLS / RTMP / RTSP / WHEP 拉流，重封装为 FLV |
| `pkg/record` | fMP4 录像：每小时一个文件、FLAC 音频、参数变化切文件                  |
| `internal/data`   | SQLite 媒体库、分组、布局、偏好                               |
| `pkg/crash`       | 每日日志、panic 捕获、crash.log 与 Windows minidump        |
| `pkg/capture`     | pcap / pcapng / rtpdump 播放，PS 与裸 RTP H.264/H.265 重建 |
| `pkg/audio`       | Windows waveOut 与 Linux PulseAudio 输出，无 cgo       |
| `pkg/conf`        | 配置文件与默认值                                          |

## 测试

```sh
go test ./...                     # 全部测试，含真实 FFmpeg 解码用例
go test -race ./internal/gui/     # 画面墙并发，竞态检测下运行
go test ./pkg/record/        # fMP4/FLAC 写入器；用 FFmpeg 解码录出的 G.711 文件
```

GUI 测试无头运行：用模拟时钟与真实 sqlite 驱动同一套视图代码，测试可以
导入片段、播放、seek、抓图，而不需要窗口。录像测试写出真实 fMP4 文件再用
FFmpeg 解码回读，帧头或采样数一旦出错就会让测试失败，而不是把播不了的
录像交付出去。

## 许可

CundiPlayer 源码采用 [MIT 协议](LICENSE)。第三方组件不受该协议约束，FFmpeg
与 x264 保留各自许可；若分发使用 GPL FFmpeg 构建的二进制，请遵守
FFmpeg/GPL 条款，包括保持对应源码可得。本仓库不提供 FFmpeg 编译脚本。

## 联系方式

- 作者：**xukongzangpusa**
- 邮箱：**<459685578@qq.com>**
- 微信：**xukongzangpusa141319**

欢迎反馈问题、交流想法，或晒出你自己的画面墙。
