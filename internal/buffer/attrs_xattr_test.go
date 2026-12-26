//go:build darwin || linux

package buffer

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestSaveKeepsExtendedAttributes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	write(t, path, "a\n", 0o644)
	want := map[string]string{"user.goedit.tag": "blue", "user.goedit.empty": ""}
	for name, val := range want {
		if err := unix.Setxattr(path, name, []byte(val), 0); err != nil {
			t.Skip("this filesystem has no extended attributes: ", err)
		}
	}
	b := load(t, path)
	b.Insert(Pos{}, "b")
	if err := b.Save(false); err != nil {
		t.Fatal(err)
	}
	for name, val := range want {
		got := make([]byte, 100)
		n, err := unix.Getxattr(path, name, got)
		if err != nil || string(got[:max(0, n)]) != val {
			t.Errorf("%s is %q (%v), want %q", name, got[:max(0, n)], err, val)
		}
	}
}

func TestCopyAttrsFromClosedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "to")
	write(t, path, "a", 0o644)
	before, _ := unix.Listxattr(path, nil)
	to, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = to.Close() }()
	from, err := os.CreateTemp(t.TempDir(), "from")
	if err != nil {
		t.Fatal(err)
	}
	_ = from.Close()
	copyAttrs(from, to)
	if after, _ := unix.Listxattr(path, nil); after != before || contents(t, path) != "a" {
		t.Errorf("the target was changed: %d bytes of attribute names, was %d", after, before)
	}
}
