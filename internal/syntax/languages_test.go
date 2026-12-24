package syntax

import "testing"

func TestDetect(t *testing.T) {
	tests := []struct{ path, first, want string }{
		{"main.go", "", "go"},
		{"/a/b/MAIN.GO", "", "go"},
		{"go.mod", "", "go"},
		{"Makefile", "", "make"},
		{"rules.mk", "", "make"},
		{".git/COMMIT_EDITMSG", "", "commit"},
		{".zshrc", "", "shell"},
		{"script", "#!/bin/sh -e", "shell"},
		{"script", "#!/usr/bin/env python3.12", "python"},
		{"script", "#!/usr/bin/perl", ""},
		{"notes.txt", "", "text"},
		{"notes", "", ""},
		{"", "", ""},
	}
	for _, tt := range tests {
		got := ""
		if l := Detect(tt.path, tt.first); l != nil {
			got = l.Name
		}
		if got != tt.want {
			t.Errorf("Detect(%q, %q) = %q, want %q", tt.path, tt.first, got, tt.want)
		}
	}
}

// A misspelled name in these tables would silently turn highlighting off.
func TestTablesNameRealLanguages(t *testing.T) {
	for table, m := range map[string]map[string]string{"endings": endings, "names": names, "interpreters": interpreters} {
		for key, name := range m {
			if Named(name) == nil {
				t.Errorf("%s[%q] names %q, which doesn't exist", table, key, name)
			}
		}
	}
}

func TestComment(t *testing.T) {
	tests := []struct{ language, open, end string }{
		{"go", "//", ""}, {"python", "#", ""}, {"css", "/*", "*/"}, {"html", "<!--", "-->"}, {"markdown", "<!--", "-->"},
		{"commit", "#", ""}, {"diff", "", ""}, {"text", "", ""},
	}
	for _, tt := range tests {
		if open, end := Named(tt.language).Comment(); open != tt.open || end != tt.end {
			t.Errorf("%s: got %q and %q", tt.language, open, end)
		}
	}
}
