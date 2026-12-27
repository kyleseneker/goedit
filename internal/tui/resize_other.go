//go:build !unix

package tui

import "os"

// sizeSignals returns nothing to wait for: there are no such signals here.
func sizeSignals() (<-chan os.Signal, func()) { return nil, func() {} }
