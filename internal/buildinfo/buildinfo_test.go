// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package buildinfo

import (
	"regexp"
	"testing"
)

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// TestDefault checks the un-injected value: `go test` passes no ldflags, so the
// binary under test must still be recognisable as a development build and carry
// a usable build date from its executable file.
func TestDefault(t *testing.T) {
	if Version != "dev" {
		t.Fatalf("un-injected Version = %q, want %q", Version, "dev")
	}
	if Commit != "" {
		t.Fatalf("un-injected Commit = %q, want empty", Commit)
	}
	if BuildDate != "" {
		t.Fatalf("un-injected BuildDate = %q, want empty", BuildDate)
	}
	if got := CompiledDate(); !datePattern.MatchString(got) {
		t.Fatalf("fallback CompiledDate() = %q, want YYYY-MM-DD", got)
	}
	if got := String(); got != "dev · "+CompiledDate() {
		t.Fatalf("un-injected String() = %q", got)
	}
}

// TestString covers tagged and dev shapes, with and without a linker-injected
// date, so a dev build always prints a date.
func TestString(t *testing.T) {
	oldVersion, oldCommit, oldDate := Version, Commit, BuildDate
	defer func() { Version, Commit, BuildDate = oldVersion, oldCommit, oldDate }()

	cases := []struct {
		version, commit, date string
		want                  string
	}{
		{"0.6.0", "3051ccc", "2026-12-25", "0.6.0 (3051ccc) · 2026-12-25"},
		{"0.6.0-3-g3051ccc", "3051ccc", "2026-12-25", "0.6.0-3-g3051ccc · 2026-12-25"},
		{"0.6.0-3-g3051ccc-dirty", "3051ccc", "2026-12-25", "0.6.0-3-g3051ccc-dirty · 2026-12-25"},
		{"0.6.0", "", "2026-12-25", "0.6.0 · 2026-12-25"},
		{"dev", "3051ccc", "2026-12-25", "dev (3051ccc) · 2026-12-25"},
		{"dev", "", "", ""},
	}
	for _, c := range cases {
		Version, Commit, BuildDate = c.version, c.commit, c.date
		if got := String(); (c.want != "" && got != c.want) || (c.want == "" && got != "dev · "+CompiledDate()) {
			t.Errorf("Version=%q Commit=%q BuildDate=%q: String() = %q, want %q", c.version, c.commit, c.date, got, c.want)
		}
	}
}
