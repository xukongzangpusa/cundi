// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package buildinfo

import "testing"

// TestDefault checks the un-injected value: `go test` passes no ldflags, so the
// binary under test must still be recognisable as a development build.
func TestDefault(t *testing.T) {
	if Version != "dev" {
		t.Fatalf("un-injected Version = %q, want %q", Version, "dev")
	}
	if Commit != "" {
		t.Fatalf("un-injected Commit = %q, want empty", Commit)
	}
	if got := String(); got != "dev" {
		t.Fatalf("String() = %q, want %q", got, "dev")
	}
}

// TestString covers the three shapes a build can carry: a tagged release, a dev
// build whose describe output already names the commit, and a tagged build with
// the commit injected separately.
func TestString(t *testing.T) {
	oldVersion, oldCommit := Version, Commit
	defer func() { Version, Commit = oldVersion, oldCommit }()

	cases := []struct {
		version string
		commit  string
		want    string
	}{
		{"0.6.0", "3051ccc", "0.6.0 (3051ccc)"},
		{"0.6.0-3-g3051ccc", "3051ccc", "0.6.0-3-g3051ccc"},
		{"0.6.0-3-g3051ccc-dirty", "3051ccc", "0.6.0-3-g3051ccc-dirty"},
		{"0.6.0", "", "0.6.0"},
		{"dev", "", "dev"},
	}
	for _, c := range cases {
		Version, Commit = c.version, c.commit
		if got := String(); got != c.want {
			t.Errorf("Version=%q Commit=%q: String() = %q, want %q", c.version, c.commit, got, c.want)
		}
	}
}
