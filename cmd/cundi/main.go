// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

// Command cundi is a standalone multi-view monitoring wall player. Every cell
// pulls HTTP(S)-FLV, WS(S)-FLV, HLS, RTMP(S) or RTSP(S), or opens a local file,
// decodes locally with FFmpeg and, when audio output is on, plays through the
// local device. It never logs in and never talks to a cluster: the address is
// typed per cell, and the only file it reads is <exe dir>/configs/cundi.yaml.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/asticode/go-astiav"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/buildinfo"
	"github.com/xukongzangpusa/cundi/pkg/conf"
	"github.com/xukongzangpusa/cundi/pkg/crash"
	"github.com/xukongzangpusa/cundi/internal/data"
	"github.com/xukongzangpusa/cundi/internal/gui"
)

var (
	// executablePath is os.Executable, indirected so tests can simulate a
	// symlinked, relative or unavailable executable path.
	executablePath = os.Executable
	// defaultConfigName sits beside the executable, not beside the working
	// directory: a shortcut or a terminal opened elsewhere must still find the
	// same configuration.
	defaultConfigName = filepath.Join("configs", "cundi.yaml")
)

// defaultConfigPath returns <dir of the real executable>/configs/cundi.yaml.
func defaultConfigPath() (string, error) {
	exe, err := executablePath()
	if err != nil {
		return "", fmt.Errorf("locate executable: %w", err)
	}
	// os.Executable can return a symlink or a relative path (started through
	// PATH). Resolve both so the file lands beside the real binary.
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return "", fmt.Errorf("make executable path absolute: %w", err)
	}
	return filepath.Join(filepath.Dir(exe), defaultConfigName), nil
}

// resolveConfigPath picks the file to load. An explicit -conf is taken literally
// (relative to the caller's working directory) but made absolute.
func resolveConfigPath(value string, explicit bool) (string, error) {
	if !explicit {
		return defaultConfigPath()
	}
	abs, err := filepath.Abs(value)
	if err != nil {
		return "", fmt.Errorf("resolve -conf %s: %w", value, err)
	}
	return abs, nil
}

func main() {
	// Answer -version before anything else: it prints the identity the build
	// script injected from the git tag, and the relaunch below would hand
	// stdout to the log file where the answer would be lost.
	if versionRequested(os.Args[1:]) {
		fmt.Println("Cundi 播放器 " + buildinfo.String())
		return
	}
	// The evidence comes first. A GUI process has no console: without the
	// log file every slog line, every panic and every native crash would
	// vanish with the process, and "it just closed" is all that is left.
	defer crash.RecoverExit("main")
	// Only the explicit "1" marks the relaunched child. Testing two different
	// ways ("nonempty" here, "equals 1" below) would send an inherited value
	// like "0" down a path that neither relaunches nor suppresses duplicate logs.
	child := os.Getenv("CUNDI_CHILD") == "1"
	f := openCrashLog()
	if !child && !crash.StderrLive() && f != nil {
		// Started from Explorer there is no console at all: fd 2 goes nowhere,
		// so the runtime's dying words — the fault report with every
		// goroutine's stack — would be lost. Relaunching with the log file as
		// the child's stderr is the one way to catch them; the child sees a
		// live fd 2 and runs on without relaunching again.
		relaunchWithStderr(f)
	}
	var out io.Writer = os.Stdout
	// The child already has fd 1 and fd 2 at the daily log; a MultiWriter
	// here would write every line twice.
	if !child && f != nil {
		out = io.MultiWriter(os.Stdout, f)
	}
	log := slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)
	crash.SetLogger(log)
	hookFFmpegLog(log)
	// run returns instead of exiting so the deferred database close and
	// maintenance stop still execute on a failure path.
	if err := run(log); err != nil {
		log.Error("player exited", "err", err)
		os.Exit(1)
	}
}

// versionRequested reports a version query among the arguments. It is answered
// before flag.Parse so the query needs neither a config file nor a window, and
// it accepts every spelling flag would: -version, --version, -version=true.
// A -conf value is skipped: a path that happens to read "-version" is a path.
func versionRequested(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "-conf", "--conf":
			i++ // the next argument is its value, not a flag
			continue
		case "--":
			return false // everything after is positional
		}
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		// One or two dashes, the same spellings flag accepts; a third dash is
		// not a flag and must not be treated as one.
		trimmed := strings.TrimPrefix(arg, "-")
		if strings.HasPrefix(trimmed, "-") {
			trimmed = strings.TrimPrefix(trimmed, "-")
		} else if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "-") {
			continue
		}
		name, value, hasValue := strings.Cut(trimmed, "=")
		if name != "version" {
			continue
		}
		// -version=false (and the other false spellings flag accepts) is a
		// deliberate no: let the normal path run. An unparseable value is left
		// for flag.Parse to report instead of printing the version.
		if hasValue {
			if on, err := strconv.ParseBool(value); err != nil || !on {
				continue
			}
		}
		return true
	}
	return false
}

// openCrashLog starts the daily log beside the executable. A failure to make
// the directory is no reason not to run: nil here means console output only.
func openCrashLog() *os.File {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	f, err := crash.Setup(filepath.Dir(exe))
	if err != nil {
		return nil
	}
	return f
}

// relaunchWithStderr starts this very executable again with the log file as
// its stdout and stderr, and leaves this process to exit quietly. The window
// has not been created yet, so nothing shows for the switch.
func relaunchWithStderr(f *os.File) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdout = f
	// Go runtime fatal errors (concurrent map writes, SIGSEGV, etc.) are
	// written straight to fd 2, bypassing slog and recover(). Point the
	// child's stderr at crash.log so those dying words land in the crash
	// file; routine slog output still goes to the daily log via stdout.
	if cf := crash.CrashLog(); cf != nil {
		cmd.Stderr = cf
	} else {
		cmd.Stderr = f
	}
	cmd.Env = relaunchEnv(os.Environ())
	if err := cmd.Start(); err != nil {
		return // relaunching is best effort; run this copy instead
	}
	os.Exit(0)
}

// relaunchEnv returns the child's environment with the relaunch markers
// replaced rather than duplicated: an inherited CUNDI_CHILD or GOTRACEBACK
// must not sit alongside the value the child needs.
func relaunchEnv(env []string) []string {
	out := make([]string, 0, len(env)+2)
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if envKeyIs(name, "CUNDI_CHILD") || envKeyIs(name, "GOTRACEBACK") {
			continue
		}
		out = append(out, kv)
	}
	// Crash tracebacks: the runtime ends a fatal fault in a real crash
	// signal, the exit code says which fault it was, and the report on
	// stderr — now crash.log — carries the whole stack.
	return append(out, "CUNDI_CHILD=1", "GOTRACEBACK=crash")
}

// envKeyIs compares environment variable names the way the platform does:
// case-insensitively on Windows, exactly on Unix.
func envKeyIs(name, want string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(name, want)
	}
	return name == want
}

// hookFFmpegLog routes av_log into the daily log. The decoder's own error
// text is often the last line before a native crash, and without a hook it
// goes to stderr, which a GUI process drops. ERROR is the floor: below it
// the traffic drowns the signal.
func hookFFmpegLog(log *slog.Logger) {
	astiav.SetLogLevel(astiav.LogLevelError)
	astiav.SetLogCallback(func(_ astiav.Classer, _ astiav.LogLevel, _, msg string) {
		if msg = strings.TrimSpace(msg); msg == "" {
			return
		}
		// Some nodes (EasyGBS) send a standalone SEI once per GOP. The H.264
		// parser logs these two lines while demuxing — before the player can
		// drop the pictureless packet — and repeats them for every GOP even
		// though no picture is lost. The player drops such packets, so the
		// lines carry no actionable information; every other FFmpeg message
		// still reaches the log.
		// 某些节点（如 EasyGBS）每个 GOP 单独发一个 SEI。H.264 parser 在解复用
		// 阶段（播放器还没来得及丢包）就打印这两行，每个 GOP 重复一次，而画面
		// 并未丢失。播放器已经丢弃这类包，这两行无 actionable 信息；其余 FFmpeg
		// 消息照常入日志。
		if ignorableFFmpegLog(msg) {
			return
		}
		log.Warn("ffmpeg", "msg", msg)
	})
}

// ignorableFFmpegLog reports the demuxer messages that describe a standalone
// SEI/AUD the player already drops. Kept separate from the callback so the
// rule can be tested without installing a process-wide av_log hook.
func ignorableFFmpegLog(msg string) bool {
	return strings.HasPrefix(msg, "missing picture in access unit with size ") || msg == "no frame!"
}

func run(log *slog.Logger) error {
	// Register before anything else so the shell has read the entry by the time
	// the window appears: its app id is matched against the entry to pick the
	// icon and name.
	if entry, changed, err := registerDesktopEntry(); err != nil {
		log.Warn("register desktop entry", "err", err)
	} else if changed {
		log.Info("desktop entry registered", "path", entry)
	}

	confFlag := flag.String("conf", "", "yaml configuration file (default: <exe dir>/configs/cundi.yaml)")
	// main answers -version before the window exists; registering it here lets
	// flag.Parse accept the spellings that fall through (-version=false) and
	// lets -h list the option.
	_ = flag.Bool("version", false, "print the build version and exit")
	flag.Parse()

	// A missing default config is a first run, so create one. An explicit -conf
	// must exist: generating at a mistyped path would hide the mistake.
	confExplicit := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "conf" {
			confExplicit = true
		}
	})
	confPath, err := resolveConfigPath(*confFlag, confExplicit)
	if err != nil {
		return fmt.Errorf("resolve config path: %w", err)
	}
	log.Info("config", "path", confPath)
	if !confExplicit {
		if _, err := os.Stat(confPath); errors.Is(err, os.ErrNotExist) {
			if err := conf.WritePlayerDefault(confPath); err != nil {
				return fmt.Errorf("create default config %s: %w", confPath, err)
			}
			log.Info("default config created", "path", confPath)
		} else if err != nil {
			return fmt.Errorf("stat config %s: %w", confPath, err)
		}
	}

	cfg, err := conf.LoadPlayer(confPath)
	if err != nil {
		// An explicit -conf must be honoured exactly, but a broken default
		// config (a torn write, a hand edit gone wrong) must not keep the
		// player from starting: keep the file aside and run on defaults.
		if confExplicit {
			return fmt.Errorf("load config: %w", err)
		}
		log.Warn("config unreadable, falling back to defaults", "path", confPath, "err", err)
		backup := confPath + ".bad-" + time.Now().Format("20060102-150405")
		if rerr := os.Rename(confPath, backup); rerr != nil {
			log.Warn("keep broken config aside", "path", confPath, "err", rerr)
		} else {
			log.Info("broken config kept for inspection", "path", backup)
			if werr := conf.WritePlayerDefault(confPath); werr != nil {
				log.Warn("rewrite default config", "err", werr)
			}
		}
		cfg = conf.DefaultPlayer()
	}

	// The library is the player's only persistence: open it (creating the file on
	// a first run), extend the schema, then start from a known set of groups.
	db, err := data.Open(cfg.Database, log)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Warn("close database", "err", err)
		}
	}()
	if err := db.Migrate(); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}
	if err := data.NewGroupDAO(db).EnsureSystem(context.Background()); err != nil {
		return fmt.Errorf("prepare system groups: %w", err)
	}
	// A media library that is rescanned often leaves free pages behind; the
	// janitor gives them back while the player is idle.
	maintCtx, stopMaintenance := context.WithCancel(context.Background())
	defer stopMaintenance()
	db.StartMaintenance(maintCtx, 6*time.Hour, log)

	app := gui.New(cfg, log, gui.Store{
		Sources:  data.NewSourceDAO(db),
		Groups:   data.NewGroupDAO(db),
		Settings: data.NewSettingDAO(db),
		Layouts:  data.NewLayoutDAO(db),
	})

	mygo.App.WhenReady(func() {
		// Reopen at the size the operator left. The stored size is the page the
		// view lays out in, so the zoom is applied here: the same view comes back
		// whatever the interface scale is. Without a stored size the window opens
		// at the build's default.
		width, height := app.WindowSize()
		stored := width > 0 && height > 0
		// A stored size that no longer fits the screen (a display changed, or an
		// older build wrote different units) is not a size to come back to.
		if stored {
			if d := mygo.Screen.PrimaryDisplay(); d.WorkArea.Width > 0 &&
				(width > d.WorkArea.Width || height > d.WorkArea.Height) {
				stored = false
			}
		}
		if !stored {
			width, height = gui.DefaultWindowSize()
		}
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:          "Cundi 播放器",
			Width:          width,
			Height:         height,
			UseContentSize: stored,
			// A player window may shrink to a strip, as PotPlayer and VLC do,
			// 播放模式 included: the frame only keeps a floor that still leaves a
			// window to grab.
			MinWidth:  320,
			MinHeight: 200,
			// The view draws the title bar and the menu bar, so both repaint with
			// the appearance; the window's own controls are drawn too, in the top
			// right corner, so the native ones stay hidden.
			TitleBarStyle:     mygo.TitleBarHidden,
			TitleBarHeight:    32,
			HideWindowButtons: true,
			BackgroundColor:   app.WindowBackground(),
			Content:           ui.View(app.View),
		})
		app.SetWindow(win)
		if err := win.SetIcon(gui.AppIcon()); err != nil {
			log.Warn("set window icon", "err", err)
		}
		win.OnClose(func(*mygo.CloseEvent) { app.Stop() })
	})
	if err := mygo.App.Run(); err != nil {
		return fmt.Errorf("run player: %w", err)
	}
	return nil
}
