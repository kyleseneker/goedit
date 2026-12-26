package editor

import (
	"encoding/json"
	"slices"

	"github.com/kyleseneker/goedit/internal/lsp"
	"github.com/kyleseneker/goedit/internal/text"
)

// signature is what a server says about the call being typed.
type signature struct {
	file *File
	lsp.Signature
}

// Signature returns the function whose arguments are being typed, such as
// "add(a int, b int)", and where in that the current one is. It is empty if
// there is none.
func (e *Editor) Signature() (s string, from, to int) {
	g := e.signature
	if g == nil || e.mode != Insert || e.prompt != nil || g.file != e.View().File {
		return "", 0, 0
	}
	return g.Label, g.From, g.To
}

// followCall keeps up with the cursor, after a key that may have typed
// something. A "(" or whatever else the server says is where a call begins,
// and from then on it is up to the server where that ends.
func (e *Editor) followCall(typed bool) {
	v := e.View()
	s := v.doc.server
	if e.mode != Insert || !e.Suggest || !s.ready() || !s.Can("signatureHelpProvider") {
		e.signature = nil
		return
	}
	last := v.line()[text.Prev(v.line(), v.Cursor.Col):v.Cursor.Col]
	if e.signature != nil || typed && slices.Contains(s.Calls, last) {
		e.askCall(v, s)
	}
}

// askCall asks about the call at the cursor. By the time of the answer more may
// have been typed, and then it asks again.
func (e *Editor) askCall(v *View, s *server) {
	if e.askingCall {
		return
	}
	e.askingCall = true
	f, at, steady := v.File, v.Cursor, v.steady()
	e.sync(f)
	params := s.place(v)
	params["textDocument"] = f.id()
	e.call(s, patience, "textDocument/signatureHelp", params, func(answer json.RawMessage, err error) {
		e.askingCall = false
		var g lsp.Signature
		if err == nil {
			g, err = lsp.ParseSignature(answer)
		}
		switch {
		case err != nil || e.mode != Insert || e.View() != v || v.File != f || f.doc.server != s:
			e.signature = nil
		case v.Cursor != at || !steady():
			e.askCall(v, s)
		case g.Label == "":
			e.signature = nil
		default:
			e.signature = &signature{f, g}
		}
	})
}
