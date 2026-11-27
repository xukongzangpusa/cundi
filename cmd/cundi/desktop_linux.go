//go:build linux

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/xukongzangpusa/cundi/internal/gui"
)

// desktopEntryMarker identifies the entry this program writes. A file without
// it was installed by a package or written by hand and is left alone.
const desktopEntryMarker = "X-Cundi-Generated=true"

// registerDesktopEntry keeps a per-user desktop entry beside the executable's
// name. SetIcon alone only paints the X11 window icon; Wayland has no such
// property, so the shell groups a window by its app id — the executable's name —
// and takes the dock/taskbar icon from the matching <app id>.desktop file.
// Without one, a portable copy shows the generic icon. The file is rewritten
// only when its content changes, and the icon path is absolute, so the entry
// follows the executable wherever it moves.
func registerDesktopEntry() (entryPath string, changed bool, err error) {
	exe, err := executablePath()
	if err != nil {
		return "", false, fmt.Errorf("locate executable: %w", err)
	}
	if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = resolved
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return "", false, fmt.Errorf("make executable path absolute: %w", err)
	}
	name := filepath.Base(exe)

	dataHome := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(dataHome) {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", false, fmt.Errorf("find home directory: %w", herr)
		}
		dataHome = filepath.Join(home, ".local", "share")
	}
	entryPath = filepath.Join(dataHome, "applications", name+".desktop")
	if old, rerr := os.ReadFile(entryPath); rerr == nil && !strings.Contains(string(old), desktopEntryMarker) {
		return entryPath, false, nil
	}

	iconPath := filepath.Join(dataHome, "cundi", name+".png")
	iconChanged, err := writeFileIfChanged(iconPath, gui.AppIcon(), 0o644)
	if err != nil {
		return "", false, fmt.Errorf("write desktop icon: %w", err)
	}
	entryChanged, err := writeFileIfChanged(entryPath, []byte(desktopEntry(exe, name, iconPath)), 0o644)
	if err != nil {
		return "", false, fmt.Errorf("write desktop entry: %w", err)
	}
	return entryPath, iconChanged || entryChanged, nil
}

func desktopEntry(exe, name, iconPath string) string {
	var b strings.Builder
	b.WriteString("[Desktop Entry]\n")
	b.WriteString("Type=Application\n")
	b.WriteString("Name=Cundi 播放器\n")
	b.WriteString("Name[en]=Cundi Player\n")
	b.WriteString("Comment=多画面视频墙播放器\n")
	b.WriteString("Comment[en]=Multi-view video-wall player\n")
	b.WriteString("Exec=" + desktopExecArg(exe) + "\n")
	b.WriteString("Icon=" + iconPath + "\n")
	b.WriteString("Terminal=false\n")
	b.WriteString("Categories=AudioVideo;Player;\n")
	// Hidden from the application grid: this is a portable copy, registered so
	// the running window gets its icon and name, not an installed program.
	b.WriteString("NoDisplay=true\n")
	// The value MyGo leaves in g_get_prgname, which GTK3 reports as the app id.
	b.WriteString("StartupWMClass=" + name + "\n")
	b.WriteString(desktopEntryMarker + "\n")
	return b.String()
}

// desktopExecArg quotes a path for the Exec key. The desktop entry
// specification reserves \, `, $ and " inside a quoted argument, and a literal
// % must be doubled because a single one starts a field code.
func desktopExecArg(path string) string {
	r := strings.NewReplacer(`\`, `\\`, "`", "\\`", `$`, `\$`, `"`, `\"`, `%`, `%%`)
	return `"` + r.Replace(path) + `"`
}

// writeFileIfChanged replaces path atomically and only when the bytes differ,
// so a start with nothing to update leaves the file's mtime alone.
func writeFileIfChanged(path string, data []byte, mode os.FileMode) (bool, error) {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return false, err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return false, err
	}
	return true, nil
}
