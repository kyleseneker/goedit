package editor

import "testing"

func TestJumpListIsLimited(t *testing.T) {
	e := open(t, numbered(200))
	for i := range 150 {
		typeKeys(e, itoa(i+2)+"G")
	}
	if got := len(e.View().jumps); got != 100 {
		t.Errorf("kept %d jumps, want 100", got)
	}
}
