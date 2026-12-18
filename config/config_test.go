package config

import "testing"

func TestNormalizeBasePath(t *testing.T) {
	cases := map[string]string{
		"":        "",
		"/":       "",
		"  ":      "",
		"games":   "/games",
		"/games":  "/games",
		"/games/": "/games",
		" /a/b/ ": "/a/b",
	}
	for in, want := range cases {
		if got := normalizeBasePath(in); got != want {
			t.Errorf("normalizeBasePath(%q) = %q, want %q", in, got, want)
		}
	}
}
