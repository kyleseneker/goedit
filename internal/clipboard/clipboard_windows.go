package clipboard

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The tools that come with Windows take text to be in an old character set, and
// lose what isn't in there. One of them adds a line break too.

var (
	user32          = windows.NewLazySystemDLL("user32.dll")
	openClipboard   = user32.NewProc("OpenClipboard")
	closeClipboard  = user32.NewProc("CloseClipboard")
	emptyClipboard  = user32.NewProc("EmptyClipboard")
	formatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	getData         = user32.NewProc("GetClipboardData")
	setData         = user32.NewProc("SetClipboardData")

	kernel32     = windows.NewLazySystemDLL("kernel32.dll")
	globalAlloc  = kernel32.NewProc("GlobalAlloc")
	globalFree   = kernel32.NewProc("GlobalFree")
	globalSize   = kernel32.NewProc("GlobalSize")
	globalLock   = kernel32.NewProc("GlobalLock")
	globalUnlock = kernel32.NewProc("GlobalUnlock")
	moveMemory   = kernel32.NewProc("RtlMoveMemory")
)

const (
	unicodeText = 13 // CF_UNICODETEXT: UTF-16 with a zero at the end
	moveable    = 2  // GMEM_MOVEABLE, which the clipboard asks for
)

// Clipboard is the system clipboard.
type Clipboard struct{ limit time.Duration }

// patience is how long anything may take. The text can come from the program that
// it was copied in, which may hang. All of goedit waits.
const patience = 5 * time.Second

// New returns the clipboard, which is always there.
func New() *Clipboard { return &Clipboard{patience} }

// Read returns the clipboard's text, or "" if it holds something else.
func (c *Clipboard) Read() (string, error) {
	var text []uint16
	err := c.opened(func() error {
		if ok, _, _ := formatAvailable.Call(unicodeText); ok == 0 {
			return nil
		}
		block, _, err := getData.Call(unicodeText)
		if block == 0 {
			return err
		}
		size, _, _ := globalSize.Call(block)
		if text = make([]uint16, size/2); len(text) == 0 {
			return nil
		}
		from, _, err := globalLock.Call(block)
		if from == 0 {
			return err
		}
		_, _, _ = moveMemory.Call(uintptr(unsafe.Pointer(&text[0])), from, uintptr(len(text)*2))
		_, _, _ = globalUnlock.Call(block)
		return nil
	})
	if err != nil {
		return "", err
	}
	if end := slices.Index(text, 0); end >= 0 {
		text = text[:end]
	}
	return string(utf16.Decode(text)), nil
}

// Write replaces the clipboard's text.
func (c *Clipboard) Write(s string) error {
	if strings.Contains(s, "\x00") {
		return errors.New("the text would be cut off at its zero byte")
	}
	text := append(utf16.Encode([]rune(s)), 0)
	size := uintptr(len(text) * 2)
	return c.opened(func() error {
		block, _, err := globalAlloc.Call(moveable, size)
		if block == 0 {
			return err
		}
		to, _, err := globalLock.Call(block)
		if to != 0 {
			_, _, _ = moveMemory.Call(to, uintptr(unsafe.Pointer(&text[0])), size)
			_, _, _ = globalUnlock.Call(block)
			var ok uintptr
			if ok, _, err = emptyClipboard.Call(); ok != 0 {
				if ok, _, err = setData.Call(unicodeText, block); ok != 0 {
					return nil // the memory belongs to Windows from now on
				}
			}
		}
		_, _, _ = globalFree.Call(block)
		return err
	})
}

// opened does something with the clipboard, which keeps out other programs, or at
// least those with a window. If that takes too long, it goes on by itself, as there
// is no way to stop it.
func (c *Clipboard) opened(do func() error) error {
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread() // which is what it is open for
		defer runtime.UnlockOSThread()
		if err := c.open(); err != nil {
			done <- err
			return
		}
		err := do()
		_, _, _ = closeClipboard.Call()
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(c.limit):
		return errors.New("the program that has the text took too long")
	}
}

// open waits for other programs that are using the clipboard. Those that keep a
// history of it do so for a moment after each change.
func (c *Clipboard) open() error {
	for start := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		ok, _, err := openClipboard.Call(0)
		if ok != 0 {
			return nil
		}
		if time.Since(start) > c.limit/5 {
			return fmt.Errorf("another program is using it: %w", err)
		}
	}
}
