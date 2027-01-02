package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

// BenchmarkTyping presses a key, and works out what the screen needs, in files
// that are out of the ordinary.
func BenchmarkTyping(b *testing.B) {
	var numbered strings.Builder
	for i := range 500_000 {
		fmt.Fprintf(&numbered, "line %d of a large file, with some text\n", i)
	}
	tests := []struct{ name, text, keys string }{
		{"in a long file that Git has", numbered.String(), "250000Go"},
		{"in a long word", strings.Repeat("世界", 1000), "A"},
		{"in a long line", strings.Repeat("some text ", 100_000), "A"},
	}
	for _, tt := range tests {
		b.Run(tt.name, func(b *testing.B) {
			e := New(DefaultSettings(), nil)
			e.reset(buffer.FromString(tt.text))
			e.Resize(80, 24)
			f := e.View().File
			f.git = tracked{asked: true, has: true, before: buffer.FromString(tt.text).Lines()}
			for _, k := range ParseKeys(tt.keys) {
				e.HandleKey(k)
			}
			x, back := ParseKeys("x")[0], ParseKeys("<BS>")[0]
			b.ReportAllocs()
			for b.Loop() {
				e.HandleKey(x)
				e.Sign(f, 0)
				e.HandleKey(back)
				e.Sign(f, 0)
			}
		})
	}
}

func BenchmarkJoin(b *testing.B) {
	content := strings.Repeat("line of a large file, with some text\n", 100_000)
	for b.Loop() {
		e := New(DefaultSettings(), nil)
		e.reset(buffer.FromString(content))
		for _, k := range ParseKeys("VGJ") {
			e.HandleKey(k)
		}
	}
}

func BenchmarkSubstituteEveryLine(b *testing.B) {
	content := strings.Repeat("line of a large file, with some text\n", 1_000_000)
	for b.Loop() {
		e := New(DefaultSettings(), nil)
		e.reset(buffer.FromString(content))
		e.Execute("%s/large/big/")
	}
}

// BenchmarkDeleteEveryOther deletes very many lines one by one after listing them, and
// takes that back. How long each takes mustn't depend on how many there are.
func BenchmarkDeleteEveryOther(b *testing.B) {
	content := strings.Repeat("keep this line\ndrop this line\n", 100_000)
	for b.Loop() {
		e := New(DefaultSettings(), nil)
		e.reset(buffer.FromString(content))
		e.Execute("set ft=go")
		e.View().colors.Line(e.View().Len() - 1)
		for _, k := range ParseKeys(":g/drop/<Enter><Esc>:g/drop/d A<Enter>u") {
			e.HandleKey(k)
		}
	}
}

// BenchmarkMoveEveryOther is the same for moving them to either end.
func BenchmarkMoveEveryOther(b *testing.B) {
	content := strings.Repeat("keep this line\nmove this line\n", 100_000)
	for b.Loop() {
		e := New(DefaultSettings(), nil)
		e.reset(buffer.FromString(content))
		for _, k := range ParseKeys(":g/move/<Enter><Esc>:g/move/m0<Enter>u:g/move/m$<Enter>u") {
			e.HandleKey(k)
		}
	}
}

func BenchmarkReindentEveryOther(b *testing.B) {
	content := strings.Repeat("func f() {\n\tif a {\n\t\tb()\n\t}\n}\n", 10_000)
	for b.Loop() {
		e := New(DefaultSettings(), nil)
		e.reset(buffer.FromString(content))
		e.Execute("set ft=go")
		e.Execute("g/b/norm ==")
	}
}

func BenchmarkSearch(b *testing.B) {
	e := New(DefaultSettings(), nil)
	e.reset(buffer.FromString(strings.Repeat("line of a large file, with some text\n", 1_000_000) + "needle"))
	for b.Loop() {
		for _, k := range ParseKeys("gg/needle<Enter>") {
			e.HandleKey(k)
		}
	}
}
