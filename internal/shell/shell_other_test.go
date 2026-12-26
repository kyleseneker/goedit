//go:build !unix

package shell

import (
	"os"
	"path/filepath"
	"testing"
)

func TestQuote(t *testing.T) {
	tests := []struct{ name, before, want string }{
		{"a.txt", "", "a.txt"},
		{"src/a.txt", "", `src\a.txt`},
		{"C:/a b", "type ", `"C:\a b"`},
		{"a&b", `type "`, "a&b"},
		{"a&b", `type "x" `, `"a&b"`},
		{"a,b=c", "", `"a,b=c"`},
		{"-n", "", `.\-n`},
	}
	for _, tt := range tests {
		if got := Quote(tt.name, tt.before); got != tt.want {
			t.Errorf("%s after %q became %s, want %s", tt.name, tt.before, got, tt.want)
		}
	}
}

// A program in the current folder only runs for those who ask for that one.
func TestOnlyFromPath(t *testing.T) {
	t.Setenv("NoDefaultCurrentDirectoryInExePath", "") // which puts it back afterwards
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sort.bat"), []byte("@echo not the real one\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	OnlyFromPath()
	tests := []struct{ line, want string }{
		{"sort", "a\r\nb\r\n"},
		{Here + "sort", "not the real one\r\n"},
	}
	for _, tt := range tests {
		if got, err := Filter(t.Context(), tt.line, "b\na\n"); err != nil || got != tt.want {
			t.Errorf("%s gave %q (%v), want %q", tt.line, got, err, tt.want)
		}
	}
}
