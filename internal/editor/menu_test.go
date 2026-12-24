package editor

import "testing"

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
