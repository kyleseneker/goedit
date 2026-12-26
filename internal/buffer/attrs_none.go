//go:build unix && !darwin && !linux

package buffer

import "os"

func copyAttrs(*os.File, *os.File) {}
