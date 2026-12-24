package editor

import (
	"strings"
	"testing"
)

func TestBackground(t *testing.T) {
	e := open(t, "")
	var order []string
	e.background(func() func() { return func() { order = append(order, "done") } })
	if len(order) > 0 {
		t.Error("finished before it was asked to")
	}
	settle(e)
	if len(order) != 1 || e.jobs != 0 {
		t.Errorf("ran %v, with %d jobs left", order, e.jobs)
	}
}

// A crash in the background has to surface where work can be rescued.
func TestBackgroundCrash(t *testing.T) {
	e := open(t, "")
	e.background(func() func() { panic("kaboom") })
	defer func() {
		if r, _ := recover().(string); !strings.Contains(r, "kaboom") {
			t.Errorf("recovered %q", r)
		}
	}()
	settle(e)
	t.Error("the crash was lost")
}
