package editor

import "testing"

func TestPassageKinds(t *testing.T) {
	tests := []struct {
		language, line string
		want           passageKind
	}{
		{"text", "", noText},
		{"text", "a b", ordinaryText},
		{"text", "- a", listText},
		{"text", "-", listText},
		{"text", "-a", ordinaryText},
		{"text", "• a", listText},
		{"text", "12) a", listText},
		{"text", "2026. a", ordinaryText},
		{"text", "1.5 a", ordinaryText},
		{"text", "@a b", ordinaryText},
		{"text", "```go", fenceText},
		{"text", "~~~", fenceText},
		{"text", "## a", ownText},
		{"text", "#a", ordinaryText},
		{"text", "| a | b |", ownText},
		{"text", "---", ownText},
		{"text", "* * *", ownText},
		{"text", "====", ownText},
		{"text", "[a]: b", ownText},
		{"text", "[a] b", ordinaryText},
		{"text", "<details>", ownText},
		{"text", "<b>a</b> c", ordinaryText},
		{"text", "> - a", listText},
		{"text", "a: b", ordinaryText},
		{"go", "// a", ordinaryText},
		{"go", "//a", ordinaryText},
		{"go", "//", noText},
		{"go", "//////", noText},
		{"go", "// @a b", tagText},
		{"go", "// @", ordinaryText},
		{"go", "//go:build a", ownText},
		{"go", "// +build a", ownText},
		{"go", "//nolint", ownText},
		{"go", "// nolint is a word", ordinaryText},
		{"rust", "/// - a", listText},
		{"rust", "//! a", ordinaryText},
		{"javascript", "// @ts-ignore", ownText},
		{"shell", "#!/bin/sh", ownText},
		{"python", "#: a", ordinaryText},
	}
	for _, tt := range tests {
		e := inLanguage(t, tt.language, "|"+tt.line)
		p, ok := e.View().passageAt(0)
		if got := p.kind(); got != tt.want || !ok {
			t.Errorf("%s: %q is %d (%v), want %d", tt.language, tt.line, got, ok, tt.want)
		}
	}
}
