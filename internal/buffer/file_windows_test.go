package buffer

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

func TestSaveKeepsAccess(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	write(t, path, "a\n", 0o644)
	write(t, path+":tag", "blue", 0o644) // a stream of its own
	// Only the user, whatever the folder says.
	if out, err := exec.Command("icacls", path, "/inheritance:r", "/grant:r", os.Getenv("USERNAME")+":F").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	about := func() (rules string, born syscall.Filetime) {
		sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return sd.String(), fi.Sys().(*syscall.Win32FileAttributeData).CreationTime
	}
	rules, born := about()
	b := load(t, path)
	b.Insert(Pos{}, "b")
	if err := b.Save(false); err != nil {
		t.Fatal(err)
	}
	if now, then := about(); now != rules || then != born {
		t.Errorf("the rules are %s and it was created %v, want %s and %v", now, then, rules, born)
	}
	if got, tag := contents(t, path), contents(t, path+":tag"); got != "ba\n" || tag != "blue" {
		t.Errorf("it holds %q and %q", got, tag)
	}
	onlyFiles(t, dir, 1)
}

func TestSaveKeepsHardLinks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	write(t, path, "a\n", 0o644)
	if err := os.Link(path, path+"2"); err != nil {
		t.Fatal(err)
	}
	b := load(t, path)
	b.Insert(Pos{}, "b")
	if err := b.Save(false); err != nil {
		t.Fatal(err)
	}
	if got := contents(t, path+"2"); got != "ba\n" {
		t.Errorf("the other name leads to %q", got)
	}
}

func TestSwap(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "from"), filepath.Join(dir, "to")
	write(t, from, "new", 0o644)
	if err := swap(from, to); err != nil || contents(t, to) != "new" { // which isn't there yet
		t.Errorf("got %v", err)
	}
	for _, paths := range [][2]string{{from, to}, {"a\x00", to}, {to, "a\x00"}} {
		if err := swap(paths[0], paths[1]); err == nil {
			t.Errorf("%q can't have taken the place of %q", paths[0], paths[1])
		}
	}
	if canReplace(from, nil, nil) {
		t.Error("there is no such file")
	}
}
