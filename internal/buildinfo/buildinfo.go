// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

// Package buildinfo carries the release identity. The version has one source:
// the git tag. build.ps1 and build.sh ask `git describe` and pass the answer
// through -ldflags -X, so a binary built from a tag reports that tag, while
// `go run` and `go test` report "dev".
//
// The values are vars rather than consts because the linker can only rewrite a
// string var. Nothing in the program assigns them.
package buildinfo

import "strings"

var (
	// Version is what the build script injected: the tag ("0.6.0"), the tag
	// plus the commits ahead of it ("0.6.0-3-g3051ccc"), that with a "-dirty"
	// suffix for an edited tree, or "dev" when git had no tag to report.
	Version = "dev"

	// Commit is the short hash the binary was built from, when git knew it.
	Commit = ""
)

// String is the identity -version and the about box print: the version, plus
// the commit only when the version does not already name it. `git describe`
// output ends in the commit, so a dev build shows it once.
func String() string {
	if Commit == "" || strings.Contains(Version, Commit) {
		return Version
	}
	return Version + " (" + Commit + ")"
}
