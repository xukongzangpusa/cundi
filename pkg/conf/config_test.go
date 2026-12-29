// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package conf

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestPlayerDefaultsValidate proves the player's own defaults are playable
// without any operator input.
func TestPlayerDefaultsValidate(t *testing.T) {
	if err := DefaultPlayer().Validate(); err != nil {
		t.Fatalf("DefaultPlayer() does not validate: %v", err)
	}
}

// TestLoadPlayerFillsDefaults keeps the file limited to what it uses: an omitted
// key keeps its default instead of becoming zero.
func TestLoadPlayerFillsDefaults(t *testing.T) {
	dir := t.TempDir()
	minimal := filepath.Join(dir, "minimal.yaml")
	write(t, minimal, "ui:\n  theme: Dark\n")
	got, err := LoadPlayer(minimal)
	if err != nil {
		t.Fatalf("LoadPlayer() = %v", err)
	}
	want := DefaultPlayer()
	if got.UI.Theme != "cinema" {
		t.Errorf("Theme = %q, want cinema (the retired dark keeps the dark look)", got.UI.Theme)
	}
	if !got.UI.TreeRight {
		t.Error("TreeRight = false, want the default true (play list on the right)")
	}
	if got.UI.PageSize != want.UI.PageSize {
		t.Errorf("PageSize = %d, want %d", got.UI.PageSize, want.UI.PageSize)
	}
	if got.UI.PatrolInterval != want.UI.PatrolInterval {
		t.Errorf("PatrolInterval = %s, want %s", got.UI.PatrolInterval.D(), want.UI.PatrolInterval.D())
	}
	if got.Player.Timeout != want.Player.Timeout {
		t.Errorf("Timeout = %s, want %s", got.Player.Timeout.D(), want.Player.Timeout.D())
	}
	if !got.Player.HardwareDecode {
		t.Error("HardwareDecode = false, want the default true")
	}
	if got.Player.RTSPTransport != "tcp" {
		t.Errorf("RTSPTransport = %q, want tcp", got.Player.RTSPTransport)
	}
	if got.Database.Driver != "sqlite" {
		t.Errorf("Driver = %q, want sqlite", got.Database.Driver)
	}
}

// TestLoadPlayerRejects violates one knob at a time: a config can only extend
// the built-in defaults, never push a value the player cannot honour.
func TestLoadPlayerRejects(t *testing.T) {
	cases := map[string]string{
		"theme":           "ui:\n  theme: neon\n",
		"list mode":       "ui:\n  list_mode: grid\n",
		"page size small": "ui:\n  page_size: 4\n",
		"page size big":   "ui:\n  page_size: 101\n",
		"patrol fast":     "ui:\n  patrol_interval: 1s\n",
		"patrol slow":     "ui:\n  patrol_interval: 1h\n",
		"driver":          "database:\n  driver: postgres\n",
		"timeout":         "player:\n  timeout: -1s\n",
		"reconnect order": "player:\n  reconnect_min: 10s\n  reconnect_max: 5s\n",
		"reconnect cap":   "player:\n  reconnect_min: 1s\n  reconnect_max: 10m\n",
		"max streams":     "player:\n  max_streams: 300\n",
		"rtsp transport":  "player:\n  rtsp_transport: http\n",
		"idle over open":  "database:\n  max_open_conns: 2\n  max_idle_conns: 3\n",
	}
	for name, body := range cases {
		dir := t.TempDir()
		path := filepath.Join(dir, "bad.yaml")
		write(t, path, body)
		if _, err := LoadPlayer(path); err == nil {
			t.Errorf("%s: LoadPlayer() = nil, want an error", name)
		}
	}
}

// TestLoadPlayerAcceptsColourLooks keeps all built-in appearances loadable from
// YAML, including named themes chosen in the picker and used as a config seed.
func TestLoadPlayerAcceptsColourLooks(t *testing.T) {
	for _, theme := range []string{
		"system", "cinema", "cinema-light", "red", "yellow", "cyan", "lacquer", "paper",
		"one-dark", "dracula", "nord", "tokyo-night", "catppuccin-mocha", "monokai", "gruvbox-dark", "ink-night",
		"github-light", "one-light", "solarized-light", "catppuccin-latte", "gruvbox-light", "rose-pine-dawn",
		"ayu-light", "everforest-light", "celadon", "ink-wash",
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "colour.yaml")
		write(t, path, "ui:\n  theme: "+theme+"\n")
		got, err := LoadPlayer(path)
		if err != nil {
			t.Fatalf("%s: LoadPlayer() = %v", theme, err)
		}
		if got.UI.Theme != theme {
			t.Errorf("%s: Theme = %q", theme, got.UI.Theme)
		}
	}
}

// TestLoadPlayerRTSPTransport keeps the RTSP transport switch loadable from YAML
// and canonicalized before it reaches the puller.
func TestLoadPlayerRTSPTransport(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "tcp"},
		{"player:\n  rtsp_transport: tcp\n", "tcp"},
		{"player:\n  rtsp_transport: UDP\n", "udp"},
		{"player:\n  rtsp_transport: ' Tcp '\n", "tcp"},
	}
	for _, tc := range cases {
		path := filepath.Join(t.TempDir(), "transport.yaml")
		write(t, path, tc.in)
		got, err := LoadPlayer(path)
		if err != nil {
			t.Fatalf("LoadPlayer(%q) = %v", tc.in, err)
		}
		if got.Player.RTSPTransport != tc.want {
			t.Errorf("LoadPlayer(%q) RTSPTransport = %q, want %q", tc.in, got.Player.RTSPTransport, tc.want)
		}
	}
}

// TestPlayerExampleConfigMatchesDefaults keeps the tracked template the build
// scripts copy in step with DefaultPlayer: a fresh output directory must start
// from exactly what a first run would generate.
func TestPlayerExampleConfigMatchesDefaults(t *testing.T) {
	path := filepath.Join("..", "..", "configs", "cundi.example.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read template: %v", err)
	}
	var got PlayerFile
	if err := yaml.Unmarshal(data, &got); err != nil {
		t.Fatalf("parse template: %v", err)
	}
	gotYAML, err := yaml.Marshal(NormalizePlayer(got))
	if err != nil {
		t.Fatal(err)
	}
	wantYAML, err := yaml.Marshal(DefaultPlayer())
	if err != nil {
		t.Fatal(err)
	}
	if string(gotYAML) != string(wantYAML) {
		t.Errorf("template %s drifted from DefaultPlayer():\n--- template ---\n%s\n--- defaults ---\n%s",
			path, gotYAML, wantYAML)
	}
}

// TestDefaultDSNIsBesideExecutable keeps the library portable: the database
// travels with the executable instead of the working directory or the per-user
// config tree.
func TestDefaultDSNIsBesideExecutable(t *testing.T) {
	dsn, err := DefaultDSN()
	if err != nil {
		t.Fatalf("DefaultDSN() = %v", err)
	}
	if !filepath.IsAbs(dsn) {
		t.Errorf("DefaultDSN() = %q, want an absolute path", dsn)
	}
	if filepath.Base(dsn) != "player.db" {
		t.Errorf("DefaultDSN() = %q, want the file to be player.db", dsn)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable() = %v", err)
	}
	if want := filepath.Join(filepath.Dir(exe), "player.db"); dsn != want {
		t.Errorf("DefaultDSN() = %q, want %q", dsn, want)
	}
}

// TestMigrateLegacyDSNCopiesOnce moves a pre-portable library to the new
// location, and must never overwrite one that already lives there.
func TestMigrateLegacyDSNCopiesOnce(t *testing.T) {
	legacyRoot := t.TempDir()
	t.Setenv("APPDATA", legacyRoot)
	t.Setenv("XDG_CONFIG_HOME", legacyRoot)
	legacy, err := LegacyDSN()
	if err != nil {
		t.Fatalf("LegacyDSN() = %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	dsn := filepath.Join(t.TempDir(), "nested", "player.db")
	if err := MigrateLegacyDSN(dsn); err != nil {
		t.Fatalf("MigrateLegacyDSN() = %v", err)
	}
	if got, err := os.ReadFile(dsn); err != nil || string(got) != "old" {
		t.Fatalf("migrated file = %q, %v; want old", got, err)
	}

	if err := os.WriteFile(dsn, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyDSN(dsn); err != nil {
		t.Fatalf("MigrateLegacyDSN() second run = %v", err)
	}
	if got, err := os.ReadFile(dsn); err != nil || string(got) != "new" {
		t.Fatalf("second run overwrote the target: %q, %v", got, err)
	}
}

// TestWritePlayerDefaultNeverOverwrites proves a first run cannot clobber an
// existing file at the same path.
func TestWritePlayerDefaultNeverOverwrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "cundi.yaml")
	if err := WritePlayerDefault(path); err != nil {
		t.Fatalf("WritePlayerDefault() = %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := WritePlayerDefault(path); err == nil {
		t.Error("WritePlayerDefault() overwrote an existing file")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("the existing config changed after a refused write")
	}
	if _, err := LoadPlayer(path); err != nil {
		t.Fatalf("generated config does not load: %v", err)
	}
}

// TestDatabasePoolDefaults pins the single-user sqlite defaults.
func TestDatabasePoolDefaults(t *testing.T) {
	cfg := DefaultPlayer().Database
	if got := cfg.MaxOpenConnections(); got != 1 {
		t.Errorf("MaxOpenConnections() = %d, want 1", got)
	}
	if got := cfg.MaxIdleConnections(); got != 1 {
		t.Errorf("MaxIdleConnections() = %d, want 1", got)
	}
	if !cfg.AutoVacuumEnabled() {
		t.Error("AutoVacuumEnabled() = false, want the unset default on")
	}
	cfg.MaxOpenConns, cfg.MaxIdleConns = 4, 2
	if got := cfg.MaxOpenConnections(); got != 4 {
		t.Errorf("MaxOpenConnections() = %d, want 4", got)
	}
	if got := cfg.MaxIdleConnections(); got != 2 {
		t.Errorf("MaxIdleConnections() = %d, want 2", got)
	}
	if d := DefaultPlayer().UI.PatrolInterval.D(); d != 30*time.Second {
		t.Errorf("PatrolInterval = %s, want 30s", d)
	}
}
