package editor

import (
	"strings"
	"testing"
)

func TestSidewaysScrolling(t *testing.T) {
	long := strings.Repeat("0123456789", 10)
	tests := []struct {
		name, text, keys string
		left             int
	}{
		{"fits", "short", "$", 0},
		{"last visible column", long, "39l", 0},
		{"first hidden column", long, "40l", 20},
		{"far right", long, "$", 79},
		{"back a little", long, "$h", 79},
		{"back to the start", long, "$0", 0},
		{"wide character at the edge", strings.Repeat("a", 39) + "世", "$", 19},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, tt.text)
			typeKeys(e, tt.keys)
			if got := e.View().Left; got != tt.left {
				t.Errorf("Left = %d, want %d", got, tt.left)
			}
		})
	}
}

func TestJumpListIsLimited(t *testing.T) {
	e := open(t, numbered(200))
	for i := range 150 {
		typeKeys(e, itoa(i+2)+"G")
	}
	if got := len(e.View().jumps); got != 100 {
		t.Errorf("kept %d jumps, want 100", got)
	}
}
