package editor

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		keys   string
		visual bool
		want   command
		state  parsed
	}{
		{keys: "x", want: command{name: "x"}},
		{keys: "3x", want: command{count: 3, name: "x"}},
		{keys: `"a3x`, want: command{reg: "a", count: 3, name: "x"}},
		{keys: "0", want: command{name: "0"}},
		{keys: "10j", want: command{count: 10, name: "j"}},
		{keys: "dw", want: command{op: "d", name: "w"}},
		{keys: "2d3w", want: command{op: "d", count: 6, name: "w"}},
		{keys: "dd", want: command{op: "d", name: wholeLines}},
		{keys: "guu", want: command{op: "gu", name: wholeLines}},
		{keys: "gugu", want: command{op: "gu", name: wholeLines}},
		{keys: "g??", want: command{op: "g?", name: wholeLines}},
		{keys: "g?g?", want: command{op: "g?", name: wholeLines}},
		{keys: "dvj", want: command{op: "d", force: "v", name: "j"}},
		{keys: "2d3V4w", want: command{op: "d", force: "V", count: 24, name: "w"}},
		{keys: "d<C-v>j", want: command{op: "d", force: "<C-v>", name: "j"}},
		{keys: "d<C-q>iw", want: command{op: "d", force: "<C-v>", name: "i", arg: "w"}},
		{keys: "dvVj", want: command{op: "d", force: "V", name: "j"}},
		{keys: "dv", state: incomplete},
		{keys: "diw", want: command{op: "d", name: "i", arg: "w"}},
		{keys: "fx", want: command{name: "f", arg: "x"}},
		{keys: "dfx", want: command{op: "d", name: "f", arg: "x"}},
		{keys: "r<Enter>", want: command{name: "r", arg: "\n"}},
		{keys: "r<Tab>", want: command{name: "r", arg: "\t"}},
		{keys: "d/", want: command{op: "d", name: "/"}},
		{keys: "gg", want: command{name: "gg"}},
		{keys: "d", visual: true, want: command{op: "d"}},
		{keys: "iw", visual: true, want: command{name: "i", arg: "w"}},
		{keys: "99999999999999999999x", want: command{count: maxCount, name: "x"}},
		{keys: "99999d99999w", want: command{op: "d", count: maxCount, name: "w"}},
		{keys: "500000G", want: command{count: 500_000, name: "G"}},
		{keys: "500000dd", want: command{op: "d", count: 500_000, name: wholeLines}},
		{keys: "99999999999999999999G", want: command{count: maxLine, name: "G"}},
		{keys: "999999999d999999999j", want: command{op: "d", count: maxLine, name: "j"}},

		{keys: "3<S-Right>", want: command{count: 3, name: "w"}},
		{keys: "d<C-Left>", want: command{op: "d", name: "B"}},

		{keys: "", state: incomplete},
		{keys: "3", state: incomplete},
		{keys: `"`, state: incomplete},
		{keys: `"a`, state: incomplete},
		{keys: "g", state: incomplete},
		{keys: "d", state: incomplete},
		{keys: "d2", state: incomplete},
		{keys: "dg", state: incomplete},
		{keys: "di", state: incomplete},
		{keys: "f", state: incomplete},

		{keys: "Q", state: invalid},
		{keys: "gK", state: invalid},
		{keys: "dx", state: invalid},
		{keys: "d<Up>x", want: command{op: "d", name: "<Up>"}},
		{keys: "r<Left>", state: invalid},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			got, state := parse(ParseKeys(tt.keys), tt.visual)
			if state != tt.state {
				t.Fatalf("state %v, want %v", state, tt.state)
			}
			if state == complete && got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
