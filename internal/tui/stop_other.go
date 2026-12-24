//go:build !unix

package tui

// stopProcess does nothing: there is no job control here.
func stopProcess() {}
