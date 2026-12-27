package buffer

import (
	"errors"
	"io/fs"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// canReplace reports whether there are no other hard links to a file, which swap
// would break.
func canReplace(path string, _ fs.FileInfo, _ *os.File) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var info windows.ByHandleFileInformation
	err = windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info)
	return err == nil && info.NumberOfLinks == 1
}

var replaceFile = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReplaceFileW")

// swap puts a file in the place of another. Renaming it would do that too, but
// this way it takes on who may do what with the other, when that was created, and
// any streams it has besides its contents.
func swap(from, to string) error {
	replacement, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	replaced, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	done, _, err := replaceFile.Call(uintptr(unsafe.Pointer(replaced)), uintptr(unsafe.Pointer(replacement)), 0, 0, 0, 0)
	if done != 0 {
		return nil
	}
	// It needs a file to replace, and may fail after that is gone.
	if _, gone := os.Lstat(to); errors.Is(gone, fs.ErrNotExist) {
		return os.Rename(from, to)
	}
	return err
}
