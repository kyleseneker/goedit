package editor

import (
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

func BenchmarkSubstituteEveryLine(b *testing.B) {
	content := strings.Repeat("line of a large file, with some text\n", 1_000_000)
	for b.Loop() {
		e := New(DefaultSettings(), nil)
		e.reset(buffer.FromString(content))
		e.Execute("%s/large/big/")
	}
}
