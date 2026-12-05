// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package textutil

import "testing"

func TestClean(t *testing.T) {
	cases := map[string]string{
		"plain":                   "plain",
		"café ✓ 漢字 🙂":             "café ✓ 漢字 🙂",
		"fix \x1b]0;PWNED\x07bug": "fix ?]0;PWNED?bug",
		"tab\there\r\nnext":       "tab?here??next",
		"del\x7f":                 "del?",
		"c1 \u009b31m":            "c1 ?31m",
		"bad utf8 \x9b\xff":       "bad utf8 ??",
		"":                        "",
	}
	for in, want := range cases {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPad(t *testing.T) {
	for _, c := range []struct {
		in   string
		w    int
		want string
	}{
		{"abc", 5, "abc  "},
		{"abcdef", 4, "abc…"},
		{"漢字", 5, "漢字 "},
		{"a\x1bb", 4, "a?b "},
	} {
		if got := Pad(c.in, c.w); got != c.want {
			t.Errorf("Pad(%q, %d) = %q, want %q", c.in, c.w, got, c.want)
		}
	}
}
