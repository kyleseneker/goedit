package editor

import (
	"strings"
	"testing"
)

func TestHints(t *testing.T) {
	tests := []struct {
		keys string
		want bool
	}{
		{"", false}, {" ", true}, {"2 ", true}, {" <Esc>", false}, {"g", false}, {" z", false},
	}
	for _, tt := range tests {
		e := open(t, "abc")
		typeKeys(e, tt.keys)
		if got := e.Hints(); (len(got) == len(menu)) != tt.want || !tt.want && got != nil {
			t.Errorf("after %q there are %d hints", tt.keys, len(got))
		}
	}
}

func TestHintsForMappings(t *testing.T) {
	const config = "nmap <Space>w :w<CR>\nnmap <Space>f x\nvmap <Space>v y\nnmap <Space>gs dd\nimap <Space>i x\nnmap g<Space> x"
	tests := []struct {
		keys, want string // the first few
		n          int
	}{
		{" ", "w: :w<Enter>, f: x, gs: dd", len(menu) + 2},
		{"3 ", "w: :w<Enter>, f: x, gs: dd", len(menu) + 2},
		{"v ", "v: y, f: find a file, o: open a recent file", len(menu) + 1},
		{" g", "", 0},
		{"i ", "", 0},
	}
	for _, tt := range tests {
		e := mapped(t, "abc", config)
		typeKeys(e, tt.keys)
		got := e.Hints()
		var first []string
		for _, h := range got[:min(3, len(got))] {
			first = append(first, h.Key+": "+h.Text)
		}
		if s := strings.Join(first, ", "); s != tt.want || len(got) != tt.n {
			t.Errorf("after %q there are %d hints from %q, want %d from %q", tt.keys, len(got), s, tt.n, tt.want)
		}
	}
}
