package clipboard

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// actual returns the clipboard of this computer. There is no stand-in for it, so
// that is only for computers where nobody has copied anything.
func actual(t *testing.T) *Clipboard {
	t.Helper()
	if os.Getenv("CI") == "" {
		t.Skip("this would replace what you last copied, so it only runs in CI")
	}
	return New()
}

func TestReadAndWrite(t *testing.T) {
	c := actual(t)
	for _, s := range []string{
		"plain", "héllo\n", "世界 👋", "two\nlines", "\r\n\ttabs\r\n", "", strings.Repeat("é", 1<<20),
	} {
		if err := c.Write(s); err != nil {
			t.Fatalf("%.20q: %v", s, err)
		}
		if got, err := c.Read(); got != s || err != nil {
			t.Errorf("%.20q came back as %.20q, %v", s, got, err)
		}
	}
}

// What can't be held whole leaves the clipboard as it was.
func TestWriteZeroByte(t *testing.T) {
	c := actual(t)
	if err := c.Write("before"); err != nil {
		t.Fatal(err)
	}
	if err := c.Write("a\x00b"); err == nil {
		t.Error("it was taken")
	}
	if got, err := c.Read(); got != "before" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
}

func powershell(t *testing.T, command string) string {
	t.Helper()
	out, err := exec.Command("powershell.exe", "-NoProfile", "-Command", command).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return strings.TrimSpace(string(out))
}

// Other programs have to see the same text. They say it in numbers, because of
// the character sets on the way.
func TestOtherPrograms(t *testing.T) {
	c := actual(t)
	const text = "é世👋\nx"
	numbers := strings.Trim(strings.Join(strings.Fields(fmt.Sprint(utf16.Encode([]rune(text)))), ","), "[]")
	if err := c.Write(text); err != nil {
		t.Fatal(err)
	}
	if got := powershell(t, "((Get-Clipboard -Raw).ToCharArray() | ForEach-Object { [int]$_ }) -join ','"); got != numbers {
		t.Errorf("PowerShell got %s, want %s", got, numbers)
	}
	powershell(t, "Set-Clipboard -Value (-join [char[]]("+numbers+"))")
	if got, err := c.Read(); got != text || err != nil {
		t.Errorf("got %q from PowerShell, %v", got, err)
	}
}

// A picture has no text.
func TestReadNoText(t *testing.T) {
	c := actual(t)
	powershell(t, "Add-Type -AssemblyName System.Windows.Forms, System.Drawing; "+
		"[System.Windows.Forms.Clipboard]::SetImage((New-Object System.Drawing.Bitmap 1, 1))")
	if got, err := c.Read(); got != "" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
}

// hold keeps the clipboard open for a while, as a program with a window. Without
// one, Windows doesn't keep others without one out.
func hold(busy time.Duration, begun chan<- bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, err := windows.UTF16PtrFromString("STATIC")
	if err != nil {
		return err
	}
	const unseen = ^uintptr(2) // HWND_MESSAGE, which is -3
	window, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, unseen, 0, 0, 0)
	if window == 0 {
		return err
	}
	defer func() { _, _, _ = user32.NewProc("DestroyWindow").Call(window) }()
	for range 100 { // as something may be looking at what the last test did
		var ok uintptr
		if ok, _, err = openClipboard.Call(window); ok != 0 {
			defer func() { _, _, _ = closeClipboard.Call() }()
			begun <- true
			time.Sleep(busy)
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return err
}

// Another program that uses the clipboard is waited for, but not for ever.
func TestBusy(t *testing.T) {
	c := actual(t)
	tests := []struct {
		name string
		busy time.Duration
		ok   bool
	}{
		{"for a moment", patience / 25, true},
		{"for long", patience * 2 / 5, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			begun, done := make(chan bool), make(chan error)
			go func() { done <- hold(tt.busy, begun) }()
			select {
			case <-begun:
			case err := <-done:
				t.Fatal(err)
			}
			if err := c.Write("x"); (err == nil) != tt.ok {
				t.Errorf("got error %v", err)
			}
			if err := <-done; err != nil {
				t.Error(err)
			}
		})
	}
}

// The text may have to come from a program that hangs.
func TestTooLong(t *testing.T) {
	c := actual(t)
	carryOn := make(chan bool)
	hasty := &Clipboard{100 * time.Millisecond}
	err := hasty.opened(func() error { <-carryOn; return nil })
	if err == nil || !strings.Contains(err.Error(), "took too long") {
		t.Errorf("got error %v", err)
	}
	close(carryOn)
	if err := c.Write("x"); err != nil {
		t.Errorf("afterwards: %v", err)
	}
}
