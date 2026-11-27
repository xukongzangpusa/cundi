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
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/conf"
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
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)
	// run returns instead of exiting so the deferred database close and
	// maintenance stop still execute on a failure path.
	if err := run(log); err != nil {
		log.Error("player exited", "err", err)
		os.Exit(1)
	}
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
