package main

import "testing"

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
		{[]string{"-version", "-conf", "configs/cundi.yaml"}, true},
		{[]string{"-conf", "configs/cundi.yaml", "-version"}, true},
		{[]string{"-conf", "-version"}, false},
		{[]string{"-conf=-version"}, false},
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
