// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

// Package buildinfo carries the release identity. build.ps1 and build.sh inject
// `git describe`, the short commit and the build date through -ldflags -X. A
// plain `go build` or `go run` without linker flags still gets a build date from
// the executable's modification time, so dev builds are dated too.
//
// The values are vars rather than consts because the linker can only rewrite a
// string var. Nothing in the program assigns them.
package buildinfo

import (
	"os"
	"strings"
	"time"
)

var (
	// Version is what the build script injected: the tag ("0.6.0"), the tag
	// plus the commits ahead of it ("0.6.0-3-g3051ccc"), that with a "-dirty"
	// suffix for an edited tree, or "dev" when git had no tag to report.
	Version = "dev"

	// Commit is the short hash the binary was built from, when git knew it.
	Commit = ""

	// BuildDate is the local build date in YYYY-MM-DD form, injected by the
	// packaging scripts. Empty means a plain go build / go run binary.
	BuildDate = ""
)

// CompiledDate returns the injected build date, or falls back to the executable
// file's modification date for plain go builds. The final time.Now fallback only
// covers environments where the executable cannot be stat'ed.
func CompiledDate() string {
	if d := strings.TrimSpace(BuildDate); d != "" {
		return d
	}
	if exe, err := os.Executable(); err == nil {
		if st, err := os.Stat(exe); err == nil {
			return st.ModTime().Local().Format("2006-01-02")
		}
	}
	return time.Now().Format("2006-01-02")
}

// String is the identity -version and the about box print: the version, the
// commit when the version does not already name it, and the build date.
func String() string {
	base := Version
	if Commit != "" && !strings.Contains(Version, Commit) {
		base += " (" + Commit + ")"
	}
	return base + " · " + CompiledDate()
}
