//go:build !unix

package shell

import "testing"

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
		if got, ok := Quote(tt.name, tt.before); got != tt.want || !ok {
			t.Errorf("%s after %q became %s, want %s", tt.name, tt.before, got, tt.want)
		}
	}
}
