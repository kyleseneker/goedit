package editor

import (
	"fmt"
	"runtime/debug"
)

// The editor's state belongs to one goroutine, the one that handles keys. Slow
// work happens on others, and comes back as tasks for that one to carry out.

// Tasks delivers functions that must be passed to Do, on the goroutine that
// handles keys.
func (e *Editor) Tasks() <-chan func() { return e.tasks }

// Do carries out a task.
func (e *Editor) Do(task func()) {
	task()
	e.arrange()
	e.syncServers()
}

// background runs work on another goroutine, where it mustn't touch the
// editor. What it returns runs as a task once it is done.
func (e *Editor) background(work func() (done func())) {
	e.jobs++
	go func() {
		var done func()
		defer func() {
			if r := recover(); r != nil {
				// Crash where unsaved work can still be rescued.
				trace := debug.Stack()
				done = func() { panic(fmt.Sprintf("%v\n\n%s", r, trace)) }
			}
			e.tasks <- func() { e.jobs--; done() }
		}()
		done = work()
	}()
}
