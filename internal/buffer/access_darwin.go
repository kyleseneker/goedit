package buffer

import (
	"bytes"
	"encoding/binary"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	deleteOK = 1 << 12 // _DELETE_OK in <sys/unistd.h>

	//lint:ignore SA1019 the library has nothing else that does this
	getAttributes, setAttributes = unix.SYS_FGETATTRLIST, unix.SYS_FSETATTRLIST
)

// keepAccess gives a file the access list of another, which says more about who
// may do what than permissions can, and its creation date. It returns false if the
// file can't have that list. Whatever list it had, such as from its folder, goes.
func keepAccess(from, to *os.File) bool {
	if born, err := attribute(from, unix.ATTR_CMN_CRTIME); err == nil {
		_ = setAttribute(to, unix.ATTR_CMN_CRTIME, born)
	}
	want, err := attribute(from, unix.ATTR_CMN_EXTENDED_SECURITY)
	if err != nil {
		return true // this disk has no such lists
	}
	// If the file mustn't be deleted, nothing can take its place. New ones in the
	// folder may have got the same rule, which would leave the other one there.
	if unix.Access(from.Name(), deleteOK) == unix.EACCES {
		_ = setAttribute(to, unix.ATTR_CMN_EXTENDED_SECURITY, noList())
		return false
	}
	if has, err := attribute(to, unix.ATTR_CMN_EXTENDED_SECURITY); err == nil && bytes.Equal(has, want) {
		return true
	}
	if binary.NativeEndian.Uint32(want[4:]) == 0 {
		want = noList()
	}
	return setAttribute(to, unix.ATTR_CMN_EXTENDED_SECURITY, want) == nil
}

// noList returns the attribute that takes the list away from a file. It is a
// kauth_filesec from <sys/kauth.h>, after where that begins and how long it is.
func noList() []byte {
	const magic, none = 0x012cc16d, 0xffffffff
	list := make([]byte, 8+44)
	for at, n := range map[int]uint32{0: 8, 4: 44, 8: magic, 8 + 36: none} {
		binary.NativeEndian.PutUint32(list[at:], n)
	}
	return list
}

// attribute returns one that a file has, in the form that setAttribute takes.
func attribute(f *os.File, which uint32) ([]byte, error) {
	buf := make([]byte, 8<<10) // twice as much as the longest list
	if err := attributes(getAttributes, f, which, buf); err != nil {
		return nil, err
	}
	return buf[4:binary.NativeEndian.Uint32(buf)], nil // it begins with the length of it all
}

func setAttribute(f *os.File, which uint32, value []byte) error {
	return attributes(setAttributes, f, which, value)
}

func attributes(call uintptr, f *os.File, which uint32, buf []byte) error {
	list := unix.Attrlist{Bitmapcount: unix.ATTR_BIT_MAP_COUNT, Commonattr: which}
	_, _, err := unix.Syscall6(call, f.Fd(), uintptr(unsafe.Pointer(&list)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0)
	if err != 0 {
		return err
	}
	return nil
}
