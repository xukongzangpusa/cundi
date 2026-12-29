// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

// Package conf holds the player's runtime configuration. It follows five steps:
// Defaults, Load, Normalize, Validate, WriteDefault. Built-in defaults are only
// extended, never overridden into an illegal value: Validate rejects a knob that
// falls outside the range the player can honour.
package conf

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// PlayerFile is the player's whole configuration: native playback, appearance
// defaults and the local database.
type PlayerFile struct {
	Player   PlayerConfig   `yaml:"player"`
	UI       PlayerUI       `yaml:"ui"`
	Database DatabaseConfig `yaml:"database"`
}

// PlayerConfig governs native playback. Protocols are not configurable: the
// player detects the transport from the address the operator types, and the
// playable ones are HTTP(S)-FLV, WS(S)-FLV, HLS, RTMP(S), RTSP(S), WebRTC(WHEP)
// and local files.
type PlayerConfig struct {
	MaxStreams int `yaml:"max_streams"`
	// Timeout bounds opening one stream and every single read on it. A live URL
	// that never answers must not hold a grid cell forever, but joining an HEVC
	// source mid-GOP means waiting for its next keyframe, which a long interval
	// can push to ten seconds or more, so the default leaves room for it.
	Timeout Duration `yaml:"timeout"`
	// HardwareDecode decodes the picture on the GPU (D3D11VA, then DXVA2)
	// instead of the CPU. It is on by default; the switch exists for a driver
	// that misbehaves, and a stream the device refuses still falls back to the
	// CPU on its own.
	HardwareDecode bool `yaml:"hardware_decode"`
	// Reconnect keeps a live cell playing through a dropped connection, a
	// playlist that stops advancing or a decode that gave up. ReconnectMin is the
	// first wait and doubles per attempt up to ReconnectMax, so a source that is
	// restarting is picked up quickly without one that is gone being hammered.
	// A live cell retries every failure (including a 4xx or a bad stream) until
	// the operator stops it or the attempt is cancelled; see gui.retryable.
	Reconnect    bool     `yaml:"reconnect"`
	ReconnectMin Duration `yaml:"reconnect_min"`
	ReconnectMax Duration `yaml:"reconnect_max"`
	// RTSPTransport selects the RTP transport for RTSP(S) streams: "tcp"
	// (interleaved on the control connection, default) or "udp". An explicit
	// "?transport=udp" / "?transport=tcp" on an address still wins for that
	// stream. rtsps:// is always TCP because TLS cannot carry plain UDP RTP.
	RTSPTransport string `yaml:"rtsp_transport"`
}

// PlayerUI is the first-run appearance and layout the player starts from. Once
// the library exists these values seed AppSetting; after that the database is the
// source of truth and this section only states what a fresh profile looks like.
type PlayerUI struct {
	Theme     string `yaml:"theme"` // system / cinema / cinema-light or any built-in named theme id
	TreeRight bool   `yaml:"tree_right"`
	ListMode  string `yaml:"list_mode"` // panes | tree
	PageSize  int    `yaml:"page_size"`
	// PatrolInterval is how long the wall waits before switching to the next
	// group while rotating. It is a preference, not a protocol switch, so the
	// configured value is clamped by Validate instead of silently rewritten.
	PatrolInterval Duration `yaml:"patrol_interval"`
}

// DatabaseConfig is the local sqlite store. Only sqlite is implemented: a
// desktop player must not require a server, and the pure-Go driver keeps the
// binary free of a second CGO dependency.
type DatabaseConfig struct {
	Driver string `yaml:"driver"` // sqlite
	// DSN is the sqlite file path. Empty means DefaultDSN.
	DSN string `yaml:"dsn"`
	// MaxOpenConns and MaxIdleConns size the pool. Zero means the sqlite default
	// of one connection; a larger pool is safe because Open forces BEGIN
	// IMMEDIATE, WAL and a busy timeout, so writers queue instead of failing.
	MaxOpenConns int `yaml:"max_open_conns"`
	MaxIdleConns int `yaml:"max_idle_conns"`
	// AutoVacuum turns on sqlite incremental auto-vacuum. nil means on; set it
	// to false to leave an existing file's mode untouched.
	AutoVacuum *bool `yaml:"auto_vacuum"`
}

// AutoVacuumEnabled resolves the tri-state flag; unset means on.
func (c DatabaseConfig) AutoVacuumEnabled() bool {
	return c.AutoVacuum == nil || *c.AutoVacuum
}

// MaxOpenConnections resolves the configured pool size. Zero keeps sqlite's
// single-connection default.
func (c DatabaseConfig) MaxOpenConnections() int {
	if c.MaxOpenConns > 0 {
		return c.MaxOpenConns
	}
	return 1
}

// MaxIdleConnections resolves the configured idle pool size. Zero keeps the whole
// pool idle, which is what a single-user desktop wants.
func (c DatabaseConfig) MaxIdleConnections() int {
	if c.MaxIdleConns > 0 {
		return c.MaxIdleConns
	}
	return c.MaxOpenConnections()
}

// Duration is a time.Duration that yaml decodes from strings like "30s".
type Duration time.Duration

func (d Duration) D() time.Duration { return time.Duration(d) }

func (d *Duration) UnmarshalYAML(value *yaml.Node) error {
	var s string
	if err := value.Decode(&s); err != nil {
		return fmt.Errorf("duration must be a string such as \"30s\": %w", err)
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("parse duration %q: %w", s, err)
	}
	*d = Duration(v)
	return nil
}

func (d Duration) MarshalYAML() (any, error) { return d.D().String(), nil }

const (
	// maxStreamsBound only caps an explicit player.max_streams; 0 means the wall
	// does not limit concurrent decodes at all.
	maxStreamsBound = 256
	// maxReconnectDelay caps how long a live cell may wait between attempts, so a
	// misconfiguration cannot turn reconnecting into "never again".
	maxReconnectDelay = 5 * time.Minute
	// minPatrolInterval keeps the rotation from switching faster than a viewer
	// can read a cell's title; maxPatrolInterval keeps it from looking stuck.
	minPatrolInterval = 5 * time.Second
	maxPatrolInterval = 600 * time.Second
	minPageSize       = 5
	maxPageSize       = 100
)

// DefaultPlayer returns the configuration a first run starts from.
func DefaultPlayer() PlayerFile {
	return PlayerFile{
		Player: PlayerConfig{
			MaxStreams:     0,
			Timeout:        Duration(20 * time.Second),
			HardwareDecode: true,
			Reconnect:      true,
			ReconnectMin:   Duration(time.Second),
			ReconnectMax:   Duration(30 * time.Second),
			RTSPTransport:  "tcp",
		},
		UI: PlayerUI{
			Theme:          "cinema",
			TreeRight:      true,
			ListMode:       "panes",
			PageSize:       15,
			PatrolInterval: Duration(30 * time.Second),
		},
		Database: DatabaseConfig{Driver: "sqlite"},
	}
}

// DefaultDSN is where the library lives when the configuration names no file:
// player.db beside the executable, so a copied or moved install directory
// carries the library with it. A directory the process cannot write to (a
// program-files install, a read-only share) falls back to LegacyDSN instead of
// failing at the first save.
func DefaultDSN() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return LegacyDSN()
	}
	dir := filepath.Dir(exe)
	if !writableDir(dir) {
		return LegacyDSN()
	}
	return filepath.Join(dir, "player.db"), nil
}

// LegacyDSN is the location the library used before it moved beside the
// executable: <user config dir>/cundi/player.db. It is the fallback target and
// the one-time migration source.
func LegacyDSN() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user config dir: %w", err)
	}
	return filepath.Join(dir, "cundi", "player.db"), nil
}

// MigrateLegacyDSN copies an existing legacy database to dsn when dsn does not
// exist yet, so upgrading keeps the operator's library after the default moved
// beside the executable. A missing legacy file or an existing dsn is a no-op.
func MigrateLegacyDSN(dsn string) error {
	legacy, err := LegacyDSN()
	if err != nil || samePath(legacy, dsn) {
		return nil
	}
	if _, err := os.Stat(legacy); err != nil {
		return nil
	}
	if _, err := os.Stat(dsn); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dsn), 0o755); err != nil {
		return err
	}
	// WAL and SHM carry committed pages of a file closed uncleanly, so they
	// travel with the database rather than after it.
	for _, suffix := range []string{"", "-wal", "-shm"} {
		data, err := os.ReadFile(legacy + suffix)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		if err := os.WriteFile(dsn+suffix, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// writableDir reports whether a file can be created in dir. A portable install
// may sit on a read-only medium, and the fallback must be chosen up front
// rather than on the first save.
func writableDir(dir string) bool {
	f, err := os.CreateTemp(dir, ".cundi-probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

func samePath(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(absA, absB)
	}
	return absA == absB
}

// Normalize fills unset fields with defaults and canonicalizes the string enums.
func NormalizePlayer(p PlayerFile) PlayerFile {
	d := DefaultPlayer()
	if p.Player.Timeout == 0 {
		p.Player.Timeout = d.Player.Timeout
	}
	if p.Player.ReconnectMin == 0 {
		p.Player.ReconnectMin = d.Player.ReconnectMin
	}
	if p.Player.ReconnectMax == 0 {
		p.Player.ReconnectMax = d.Player.ReconnectMax
	}
	if p.Player.RTSPTransport == "" {
		p.Player.RTSPTransport = d.Player.RTSPTransport
	}
	if p.UI.Theme == "" {
		p.UI.Theme = d.UI.Theme
	}
	if p.UI.ListMode == "" {
		p.UI.ListMode = d.UI.ListMode
	}
	if p.UI.PageSize == 0 {
		p.UI.PageSize = d.UI.PageSize
	}
	if p.UI.PatrolInterval == 0 {
		p.UI.PatrolInterval = d.UI.PatrolInterval
	}
	if p.Database.Driver == "" {
		p.Database.Driver = d.Database.Driver
	}
	p.Player.RTSPTransport = strings.ToLower(strings.TrimSpace(p.Player.RTSPTransport))
	p.UI.Theme = strings.ToLower(strings.TrimSpace(p.UI.Theme))
	// The retired light/dark pair and 黑色 keep the look they named.
	switch p.UI.Theme {
	case "light":
		p.UI.Theme = "cinema-light"
	case "dark", "black":
		p.UI.Theme = "cinema"
	}
	p.UI.ListMode = strings.ToLower(strings.TrimSpace(p.UI.ListMode))
	p.Database.Driver = strings.ToLower(strings.TrimSpace(p.Database.Driver))
	p.Database.DSN = strings.TrimSpace(p.Database.DSN)
	return p
}

// supportedPlayerThemes mirrors the built-in palette ids accepted by the GUI.
// Keeping the check here lets a hand-written YAML seed any picker theme without
// teaching pkg/conf about the GUI package.
var supportedPlayerThemes = map[string]struct{}{
	"system": {}, "cinema": {}, "cinema-light": {},
	"red": {}, "yellow": {}, "cyan": {}, "lacquer": {}, "paper": {},
	"one-dark": {}, "dracula": {}, "nord": {}, "tokyo-night": {}, "catppuccin-mocha": {},
	"monokai": {}, "gruvbox-dark": {}, "ink-night": {},
	"github-light": {}, "one-light": {}, "solarized-light": {}, "catppuccin-latte": {},
	"gruvbox-light": {}, "rose-pine-dawn": {}, "ayu-light": {}, "everforest-light": {},
	"celadon": {}, "ink-wash": {},
}

// Validate rejects a configuration the player cannot honour.
func (p PlayerFile) Validate() error {
	if p.Player.MaxStreams < 0 || p.Player.MaxStreams > maxStreamsBound {
		return fmt.Errorf("player.max_streams %d: want 0 (unlimited) to %d", p.Player.MaxStreams, maxStreamsBound)
	}
	if p.Player.Timeout <= 0 {
		return fmt.Errorf("player.timeout must be positive")
	}
	if p.Player.ReconnectMin <= 0 {
		return fmt.Errorf("player.reconnect_min must be positive (e.g. \"1s\")")
	}
	if p.Player.ReconnectMax < p.Player.ReconnectMin {
		return fmt.Errorf("player.reconnect_max %s: want at least reconnect_min %s",
			p.Player.ReconnectMax.D(), p.Player.ReconnectMin.D())
	}
	if p.Player.ReconnectMax.D() > maxReconnectDelay {
		return fmt.Errorf("player.reconnect_max %s: want at most %s", p.Player.ReconnectMax.D(), maxReconnectDelay)
	}
	switch p.Player.RTSPTransport {
	case "tcp", "udp":
	default:
		return fmt.Errorf("player.rtsp_transport %q: want tcp or udp", p.Player.RTSPTransport)
	}
	if _, ok := supportedPlayerThemes[p.UI.Theme]; !ok {
		return fmt.Errorf("ui.theme %q: unknown built-in theme", p.UI.Theme)
	}
	switch p.UI.ListMode {
	case "panes", "tree":
	default:
		return fmt.Errorf("ui.list_mode %q: want panes or tree", p.UI.ListMode)
	}
	if p.UI.PageSize < minPageSize || p.UI.PageSize > maxPageSize {
		return fmt.Errorf("ui.page_size %d: want %d to %d", p.UI.PageSize, minPageSize, maxPageSize)
	}
	if d := p.UI.PatrolInterval.D(); d < minPatrolInterval || d > maxPatrolInterval {
		return fmt.Errorf("ui.patrol_interval %s: want %s to %s", d, minPatrolInterval, maxPatrolInterval)
	}
	if p.Database.Driver != "sqlite" {
		return fmt.Errorf("database.driver %q: only sqlite is implemented", p.Database.Driver)
	}
	if p.Database.MaxOpenConns < 0 || p.Database.MaxIdleConns < 0 {
		return fmt.Errorf("database pool sizes must not be negative")
	}
	if p.Database.MaxIdleConns > 0 && p.Database.MaxOpenConns > 0 && p.Database.MaxIdleConns > p.Database.MaxOpenConns {
		return fmt.Errorf("database.max_idle_conns %d: want at most max_open_conns %d",
			p.Database.MaxIdleConns, p.Database.MaxOpenConns)
	}
	return nil
}

// LoadPlayer reads a player configuration on top of its defaults, so omitted keys
// keep their default and an explicit value wins.
func LoadPlayer(path string) (PlayerFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return PlayerFile{}, fmt.Errorf("read config %s: %w", path, err)
	}
	p := DefaultPlayer()
	if err := yaml.Unmarshal(data, &p); err != nil {
		return PlayerFile{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	p = NormalizePlayer(p)
	if err := p.Validate(); err != nil {
		return PlayerFile{}, fmt.Errorf("config %s: %w", path, err)
	}
	return p, nil
}

// WritePlayerDefault creates the player's configuration at path. It never
// overwrites an existing file and creates the parent directory. The bytes land
// through a temp file and a rename, so a power loss mid-write cannot leave a
// half-written config that fails to parse on every later start.
func WritePlayerDefault(path string) error {
	data, err := yaml.Marshal(DefaultPlayer())
	if err != nil {
		return fmt.Errorf("encode default player config: %w", err)
	}
	dir := filepath.Dir(path)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create config dir %s: %w", dir, err)
		}
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("create config %s: %w", path, os.ErrExist)
	}
	tmp, err := os.CreateTemp(dir, ".cundi-*.yaml")
	if err != nil {
		return fmt.Errorf("create temp config in %s: %w", dir, err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write config %s: %w", path, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync config %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close config %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("install config %s: %w", path, err)
	}
	return nil
}
