//go:build unix && !darwin && !linux

package buffer

func copyAttrs(string, string) {}
