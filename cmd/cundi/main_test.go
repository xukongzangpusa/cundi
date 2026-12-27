package main

import (
	"strings"
	"testing"
)

func TestIgnorableFFmpegLog(t *testing.T) {
	cases := []struct {
		msg  string
		want bool
	}{
		{"missing picture in access unit with size 9", true},
		{"missing picture in access unit with size 12", true},
		{"no frame!", true},
		{"error while decoding MB 3 5", false},
		{"Invalid data found when processing input", false},
		{"no frame! dropping packet", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := ignorableFFmpegLog(tc.msg); got != tc.want {
			t.Errorf("ignorableFFmpegLog(%q) = %v, want %v", tc.msg, got, tc.want)
		}
	}
}

// TestVersionRequested covers the spellings flag accepts and the two arguments
// that merely look like a version request: a -conf value and a positional
// after "--".
func TestVersionRequested(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{"-version"}, true},
		{[]string{"--version"}, true},
		{[]string{"-version=true"}, true},
		{[]string{"-version=false"}, false},
		{[]string{"-version=FALSE"}, false},
		{[]string{"-version=1"}, true},
		{[]string{"-version=0"}, false},
		{[]string{"-version=maybe"}, false},
		{[]string{"-version", "-conf", "configs/cundi.yaml"}, true},
		{[]string{"-conf", "configs/cundi.yaml", "-version"}, true},
		{[]string{"-conf=configs/cundi.yaml", "-version"}, true},
		{[]string{"--conf=configs/cundi.yaml", "--version"}, true},
		{[]string{"-conf", "-version"}, false},
		{[]string{"-conf=-version"}, false},
		{[]string{"---version"}, false},
		{[]string{"--", "-version"}, false},
		{[]string{"-debug"}, false},
		{nil, false},
	}
	for _, tc := range cases {
		if got := versionRequested(tc.args); got != tc.want {
			t.Errorf("versionRequested(%q) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

// TestRelaunchEnvReplacesMarkers checks the relaunched child gets exactly one
// CUNDI_CHILD and one GOTRACEBACK: inherited values are dropped instead of
// being appended alongside, which on some platforms leaves the old value in
// front of the new one.
func TestRelaunchEnvReplacesMarkers(t *testing.T) {
	in := []string{"PATH=/bin", "CUNDI_CHILD=0", "GOTRACEBACK=all", "HOME=/home/x"}
	got := relaunchEnv(in)
	want := map[string]int{}
	for _, kv := range got {
		name, _, _ := strings.Cut(kv, "=")
		want[name]++
	}
	if want["CUNDI_CHILD"] != 1 || want["GOTRACEBACK"] != 1 {
		t.Fatalf("env = %q, want one CUNDI_CHILD and one GOTRACEBACK", got)
	}
	if want["PATH"] != 1 || want["HOME"] != 1 || len(got) != 4 {
		t.Fatalf("env = %q, want PATH and HOME preserved", got)
	}
	joined := strings.Join(got, "\n")
	if !strings.Contains(joined, "CUNDI_CHILD=1") || !strings.Contains(joined, "GOTRACEBACK=crash") {
		t.Fatalf("env = %q, want the child markers set", got)
	}
}
